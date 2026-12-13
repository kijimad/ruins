package activity

import (
	"cmp"
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/gamelog"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// MoveBehavior はBehaviorの実装
type MoveBehavior struct{}

// Info はBehaviorの実装
func (mb *MoveBehavior) Info() Info {
	return Info{
		Name:            "Move",
		Description:     "Move to an adjacent tile",
		Interruptible:   false,
		Resumable:       false,
		ActionPointCost: consts.StandardActionCost,
		TotalRequiredAP: 0,
	}
}

// Name はBehaviorの実装
func (mb *MoveBehavior) Name() gc.BehaviorName {
	return gc.BehaviorMove
}

// NewMoveActivity は移動先を指定して移動アクティビティを組む。
func NewMoveActivity(destination gc.GridElement) *gc.Activity {
	comp := NewActivity(gc.BehaviorMove, 0)
	comp.Params = &gc.MoveParams{Destination: destination}
	return comp
}

// Validate はBehaviorの実装
func (mb *MoveBehavior) Validate(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.MoveParams)
	if !ok {
		return ErrParamsTypeMismatch
	}

	if p.Destination.X < 0 || p.Destination.Y < 0 {
		return fmt.Errorf("destination coordinate is invalid")
	}

	if !world.Components.GridElement.Has(actor) {
		return fmt.Errorf("GridElement not found on moving actor")
	}
	gridElement := world.Components.GridElement.Get(actor)
	if !query.CanMoveTo(world, p.Destination.Coord, gridElement.Coord, actor) {
		return fmt.Errorf("destination is not movable")
	}

	// 所持重量が最大の1.5倍を超えていたら動けない
	if world.Components.WeightCapacity.Has(actor) {
		cw := world.Components.WeightCapacity.Get(actor)
		overweightLimit := cw.Max * 3 / 2
		if cw.Current > overweightLimit {
			return &UserError{Msg: query.T(world, "Too heavy to move")}
		}
	}

	return nil
}

// Start はBehaviorの実装
func (mb *MoveBehavior) Start(comp *gc.Activity, actor ecs.Entity, _ w.World) error {
	if p, ok := comp.Params.(*gc.MoveParams); ok {
		log.Debug("move started", "actor", actor, "destination", p.Destination)
	}
	return nil
}

// DoTurn はBehaviorの実装
func (mb *MoveBehavior) DoTurn(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.MoveParams)
	if !ok {
		return ErrParamsTypeMismatch
	}

	// GridElementの存在確認
	if !world.Components.GridElement.Has(actor) {
		return ErrMoveTargetInvalid
	}
	gridElement := world.Components.GridElement.Get(actor)

	// 移動可能かチェック
	grid := gridElement
	to := p.Destination.Coord
	from := grid.Coord
	if !query.CanMoveTo(world, to, from, actor) {
		return ErrMoveTargetInvalid
	}

	if err := mb.performMove(comp, actor, world); err != nil {
		return err
	}
	if world.Components.Player.Has(actor) {
		logSlowPass(world, from, to)
	}

	Complete(comp)
	return nil
}

// Finish はBehaviorの実装
func (mb *MoveBehavior) Finish(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	log.Debug("move activity finished", "actor", actor)

	// プレイヤーの場合のみ移動先のタイルイベントをチェック
	if p, ok := comp.Params.(*gc.MoveParams); ok && world.Components.Player.Has(actor) {
		showTileInteractionMessage(world, &p.Destination)
	}

	return nil
}

// Canceled はBehaviorの実装
func (mb *MoveBehavior) Canceled(comp *gc.Activity, actor ecs.Entity, _ w.World) error {
	log.Debug("move canceled", "actor", actor, "reason", comp.CancelReason)
	return nil
}

func (mb *MoveBehavior) performMove(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.MoveParams)
	if !ok {
		return ErrParamsTypeMismatch
	}
	if !world.Components.GridElement.Has(actor) {
		return ErrGridElementNotFound
	}
	grid := world.Components.GridElement.Get(actor)
	old := grid.Coord
	dest := p.Destination.Coord

	grid.Coord = dest

	// 空間インデックスを増分更新する（無効化→全再構築のチャーンを避け、
	// 同一ターン内で後続のAIが移動先を正しく判定できるようにする）。
	query.UpdateCharacterPositionInIndex(world, actor, old, dest)

	log.Debug("move finished",
		"actor", actor,
		"from", old.String(),
		"to", dest.String())

	return nil
}

// minSlowPassCost はゲームログで知らせる足しの移動コストの下限。カーペットのような小さいコストまで出すと毎歩出てログが埋まる
const minSlowPassCost = 50

// logSlowPass は to のマスで払う足しの移動コストが下限以上なら、手間取る物をゲームログに出す。
// from も下限以上で、一番コストの大きい物が同じ種別なら、続けて渡っているので出さない
func logSlowPass(world w.World, from, to consts.Coord[consts.Tile]) {
	if query.PassCostAt(world, to) < minSlowPassCost {
		return
	}
	obstacle := costliestObstacle(world, to)
	if query.PassCostAt(world, from) >= minSlowPassCost && query.GetEntityID(costliestObstacle(world, from), world) == query.GetEntityID(obstacle, world) {
		return
	}
	gamelog.New(query.GetGameLog(world)).
		Markup(query.T(world, "Slowed by %s.", gamelog.Tag("item", query.GetEntityName(obstacle, world)))).
		Log()
}

// costliestObstacle は c のマスで足しの移動コストを持つ物のうち、一番コストの大きい物を返す。
// 同じコストなら id の順で選び、引くたびに同じ物を返す
func costliestObstacle(world w.World, c consts.Coord[consts.Tile]) ecs.Entity {
	var found ecs.Entity
	most := 0
	for _, e := range query.GetEntitiesAt(world, c.X, c.Y) {
		if world.Components.Dead.Has(e) || !world.Components.Passage.Has(e) {
			continue
		}
		p := world.Components.Passage.Get(e)
		if !p.Passable || p.Cost == 0 {
			continue
		}
		if p.Cost > most || (p.Cost == most && cmp.Less(query.GetEntityID(e, world), query.GetEntityID(found, world))) {
			found, most = e, p.Cost
		}
	}
	return found
}
