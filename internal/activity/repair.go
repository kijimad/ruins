package activity

import (
	"errors"
	"strings"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/gamelog"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/gameaction"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

var (
	// errRepairNotRepairable は直す対象が直し方を持たないときに返す
	errRepairNotRepairable = errors.New("target is not repairable")
	// errRepairOutOfReach は直す対象が隣にも足元にも無いときに返す
	errRepairOutOfReach = errors.New("target is not within reach")
)

// RepairBehavior は隣にある壊れた置物を、要る物を揃えて一度に直す行動
type RepairBehavior struct{}

// Info はBehaviorの実装
func (rb *RepairBehavior) Info() Info {
	return Info{
		Name:            "Repair",
		Description:     "Repair a broken thing",
		Interruptible:   false,
		Resumable:       false,
		ActionPointCost: consts.StandardActionCost,
		TotalRequiredAP: 0,
	}
}

// Name はBehaviorの実装
func (rb *RepairBehavior) Name() gc.BehaviorName {
	return gc.BehaviorRepair
}

// NewRepairActivity は直す物を指定して修理のアクティビティを組む
func NewRepairActivity(target ecs.Entity) *gc.Activity {
	comp := NewActivity(gc.BehaviorRepair, 0)
	comp.Params = &gc.ConsumeParams{Target: target}
	return comp
}

// Validate は target が直せる物で手の届く所にあり、要る物が揃っていることを確かめる。揃っていなければ、足りない物を
// 並べた UserError を返す
func (rb *RepairBehavior) Validate(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.ConsumeParams)
	if !ok {
		return ErrParamsTypeMismatch
	}
	check, ok := gameaction.RepairCheck(world, actor, p.Target)
	if !ok {
		return errRepairNotRepairable
	}
	if !query.InReach(world, actor, p.Target) {
		return errRepairOutOfReach
	}
	if !check.Met() {
		var missing []string
		for _, line := range check.Lines(world) {
			if !line.Met {
				missing = append(missing, line.Label)
			}
		}
		return &UserError{Msg: query.T(world, "Not enough to repair: %s", strings.Join(missing, ", "))}
	}
	return nil
}

// Start はBehaviorの実装
func (rb *RepairBehavior) Start(_ *gc.Activity, _ ecs.Entity, _ w.World) error {
	return nil
}

// DoTurn は target を直す。停める所が無ければ、理由を知らせて直さない
func (rb *RepairBehavior) DoTurn(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.ConsumeParams)
	if !ok {
		return ErrParamsTypeMismatch
	}
	defer Complete(comp)
	name := gamelog.Tag("item", query.GetEntityName(p.Target, world))
	logger := gamelog.New(query.GetGameLog(world))
	vehicle, err := gameaction.Repair(world, actor, p.Target)
	if errors.Is(err, gameaction.ErrNoSpaceForRepair) {
		logger.Markup(query.T(world, "There is no room to repair %s.", name)).Log()
		return nil
	}
	if err != nil {
		return err
	}
	logger.Markup(query.T(world, "You repaired it into %s.", gamelog.Tag("item", query.GetEntityName(vehicle, world)))).Log()
	return nil
}

// Finish はBehaviorの実装
func (rb *RepairBehavior) Finish(_ *gc.Activity, _ ecs.Entity, _ w.World) error {
	return nil
}

// Canceled はBehaviorの実装
func (rb *RepairBehavior) Canceled(_ *gc.Activity, _ ecs.Entity, _ w.World) error {
	return nil
}
