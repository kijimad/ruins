package activity

import (
	"fmt"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/i18n"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// searchPerTurn は収納を探すのに1ターンかかる容量
const searchPerTurn consts.Milligram = 10 * consts.MilligramPerKg

// SearchBehavior はまだ探していない収納を探し、終えると収納画面を開くアクティビティの実装
type SearchBehavior struct{}

// busy は待ちの表示に出す文言と、Progress の溜まった割合を返す
func (b *SearchBehavior) busy(comp *gc.Activity, _ ecs.Entity, _ w.World) (i18n.Msgid, float64) {
	return "Searching...", progressRatio(comp)
}

// Info はBehaviorの実装
func (b *SearchBehavior) Info() Info {
	return Info{
		Name:            "Search",
		Description:     "Search a container",
		Interruptible:   true,
		Resumable:       false,
		ActionPointCost: consts.StandardActionCost,
	}
}

// Name はBehaviorの実装
func (b *SearchBehavior) Name() gc.BehaviorName {
	return gc.BehaviorSearch
}

// NewSearchActivity は収納 target を探すアクティビティを組む。容量10kgごとに1ターンかかり、10kgに満たない端数は数えない。最低1ターン
func NewSearchActivity(target ecs.Entity, world w.World) *gc.Activity {
	turns := 1
	if world.ECS.Alive(target) && world.Components.WeightCapacity.Has(target) {
		turns = max(1, int(world.Components.WeightCapacity.Get(target).Max/searchPerTurn))
	}
	comp := NewActivity(gc.BehaviorSearch, turns)
	comp.Params = &gc.SearchParams{Target: target}
	return comp
}

// Validate は探す前の検証を行う
func (b *SearchBehavior) Validate(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.SearchParams)
	if !ok {
		return ErrParamsTypeMismatch
	}
	if !world.ECS.Alive(p.Target) || !isStorage(world, p.Target) || world.Components.Searched.Has(p.Target) {
		return &UserError{Msg: query.T(world, "there is nothing to search")}
	}
	if !query.IsAreaSafe(world, actor) {
		return &UserError{Msg: query.T(world, "cannot search because enemies are nearby")}
	}
	return nil
}

// Start は探し始めの処理を実行する
func (b *SearchBehavior) Start(comp *gc.Activity, _ ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.SearchParams)
	if !ok {
		return ErrParamsTypeMismatch
	}
	gamelog.New(query.GetGameLog(world)).
		Markup(query.T(world, "started searching %s", query.GetEntityName(p.Target, world))).
		Log()
	return nil
}

// DoTurn は探す1ターン分の処理を実行する
func (b *SearchBehavior) DoTurn(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.SearchParams)
	if !ok {
		return ErrParamsTypeMismatch
	}
	if !world.ECS.Alive(p.Target) {
		Cancel(comp, "interrupted because the container is gone")
		return nil
	}
	if !query.IsAreaSafe(world, actor) {
		Cancel(comp, "searching interrupted because enemies are nearby")
		return nil
	}
	comp.Progress.Current++
	if comp.Progress.Current >= comp.Progress.Max {
		Complete(comp)
	}
	return nil
}

// Finish は収納を探し終えた印を付け、収納画面を開く
func (b *SearchBehavior) Finish(comp *gc.Activity, _ ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.SearchParams)
	if !ok {
		return ErrParamsTypeMismatch
	}
	if !world.ECS.Alive(p.Target) {
		return nil
	}
	lifecycle.EnsureMarker(world, world.Components.Searched, p.Target, &gc.Searched{})
	if err := lifecycle.RequestStateChange(world, gc.OpenStorageEvent(p.Target)); err != nil {
		return fmt.Errorf("storage menu state change request error: %w", err)
	}
	return nil
}

// Canceled は探すのを中断したときのログを出す。対象が消えての中断もあるので、名前は対象が残るときだけ出す
func (b *SearchBehavior) Canceled(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	if !world.Components.Player.Has(actor) {
		return nil
	}
	message := query.T(world, "interrupted searching")
	if p, ok := comp.Params.(*gc.SearchParams); ok && world.ECS.Alive(p.Target) {
		message = query.T(world, "interrupted searching %s", query.GetEntityName(p.Target, world))
	}
	gamelog.New(query.GetGameLog(world)).
		Markup(message).
		Log()
	return nil
}

// isStorage は e が収納かを返す。Searched を持たないことだけでは、収納でない置物や敵まで探す対象になるため
func isStorage(world w.World, e ecs.Entity) bool {
	return world.Components.Interactable.Has(e) &&
		slices.Contains(world.Components.Interactable.Get(e).Interactions, gc.InteractionStorage)
}
