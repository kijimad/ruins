package activity

import (
	"errors"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/geometry"
	"github.com/kijimaD/ruins/internal/i18n"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

var (
	// errToggleNoSwitch は点け消しの対象がスイッチを持たないときに返す
	errToggleNoSwitch = errors.New("target has no switch")
	// errToggleOutOfReach は点け消しの対象を持っておらず、隣にも足元にも無いときに返す
	errToggleOutOfReach = errors.New("target is neither carried nor within reach")
)

// ToggleBehavior は持っている物か、隣か足元に置いてある物のスイッチを点け消しする行動
type ToggleBehavior struct{}

// Info はBehaviorの実装
func (tb *ToggleBehavior) Info() Info {
	return Info{
		Name:            "Toggle",
		Description:     "Switch something on or off",
		Interruptible:   false,
		Resumable:       false,
		ActionPointCost: consts.MinorActionCost,
		TotalRequiredAP: 0,
	}
}

// Name はBehaviorの実装
func (tb *ToggleBehavior) Name() gc.BehaviorName {
	return gc.BehaviorToggle
}

// NewToggleActivity は点け消しする物を指定して点け消しのアクティビティを組む
func NewToggleActivity(target ecs.Entity) *gc.Activity {
	comp := NewActivity(gc.BehaviorToggle, 0)
	comp.Params = &gc.ConsumeParams{Target: target}
	return comp
}

// Validate は target がスイッチを持ち、actor が持っているか、隣か足元に置いてあることを確かめる
func (tb *ToggleBehavior) Validate(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.ConsumeParams)
	if !ok {
		return ErrParamsTypeMismatch
	}
	if !world.Components.Switch.Has(p.Target) {
		return errToggleNoSwitch
	}
	if !query.CarriedBy(world, p.Target, actor) && !withinReach(world, actor, p.Target) {
		return errToggleOutOfReach
	}
	return nil
}

// withinReach は target が actor の足元か隣のマスに置いてあるかを返す
func withinReach(world w.World, actor, target ecs.Entity) bool {
	if !world.Components.GridElement.Has(actor) || !world.Components.GridElement.Has(target) {
		return false
	}
	return geometry.ChebyshevDistance(world.Components.GridElement.Get(actor).Coord, world.Components.GridElement.Get(target).Coord) <= 1
}

// Start はBehaviorの実装
func (tb *ToggleBehavior) Start(comp *gc.Activity, actor ecs.Entity, _ w.World) error {
	if p, ok := comp.Params.(*gc.ConsumeParams); ok {
		log.Debug("toggle started", "actor", actor, "target", p.Target)
	}
	return nil
}

// DoTurn はスイッチを切り替える。点けるときは、引き先に残りがあり、火種の要る物なら火種を使えることを確かめ、
// 足りなければ理由を知らせて点けない
func (tb *ToggleBehavior) DoTurn(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.ConsumeParams)
	if !ok {
		return ErrParamsTypeMismatch
	}
	if !world.Components.Switch.Has(p.Target) {
		return errToggleNoSwitch
	}
	sw := world.Components.Switch.Get(p.Target)
	name := gamelog.Tag("item", query.GetEntityName(p.Target, world))
	logger := gamelog.New(query.GetGameLog(world))
	defer Complete(comp)
	if sw.On {
		lifecycle.SwitchOff(world, p.Target)
		logger.Markup(query.T(world, "You switched off %s.", name)).Log()
		return nil
	}
	if reason, ok := cannotSwitchOn(world, actor, p.Target); !ok {
		logger.Markup(query.T(world, reason, name)).Log()
		return nil
	}
	if world.Components.EnergyConsumer.Has(p.Target) && world.Components.EnergyConsumer.Get(p.Target).Ignite {
		starter, _ := query.FireStarterOf(world, actor)
		useFireStarter(world, starter)
	}
	sw.On = true
	lifecycle.SyncLight(world, p.Target)
	logger.Markup(query.T(world, "You switched on %s.", name)).Log()
	return nil
}

// cannotSwitchOn は target を点けられないときに、その理由の msgid と false を返す。点けられれば true を返す
func cannotSwitchOn(world w.World, actor, target ecs.Entity) (i18n.Msgid, bool) {
	if !world.Components.EnergyConsumer.Has(target) {
		return "", true
	}
	source, ok := query.EnergySourceOf(world, target)
	if !ok {
		return "%s is not on a cube body.", false
	}
	if world.Components.EnergyStore.Get(source).Amount <= 0 {
		return "%s has no fuel.", false
	}
	if world.Components.EnergyConsumer.Get(target).Ignite {
		if _, ok := query.FireStarterOf(world, actor); !ok {
			return "You need a fire starter to light %s.", false
		}
	}
	return "", true
}

// useFireStarter は火を点けるのに starter を使う。油をためる物は着火の量だけ引き、尽きれば消える。ほかは1つ減る
func useFireStarter(world w.World, starter ecs.Entity) {
	if !world.Components.EnergyStore.Has(starter) {
		lifecycle.RemoveItem(world, starter)
		return
	}
	lifecycle.ConsumeEnergy(world, starter, query.IgniteEnergyCost)
	if world.Components.EnergyStore.Get(starter).Amount <= 0 {
		lifecycle.SwitchOff(world, starter)
	}
}

// Finish はBehaviorの実装
func (tb *ToggleBehavior) Finish(_ *gc.Activity, _ ecs.Entity, _ w.World) error {
	return nil
}

// Canceled はBehaviorの実装
func (tb *ToggleBehavior) Canceled(_ *gc.Activity, _ ecs.Entity, _ w.World) error {
	return nil
}
