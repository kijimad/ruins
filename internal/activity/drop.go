package activity

import (
	"errors"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/gamelog"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// DropBehavior はBehaviorの実装
type DropBehavior struct{}

// Info はBehaviorの実装
func (db *DropBehavior) Info() Info {
	return Info{
		Name:            "Drop",
		Description:     "Place an item at your feet",
		Interruptible:   false,
		Resumable:       false,
		ActionPointCost: consts.MinorActionCost,
		TotalRequiredAP: 0,
	}
}

// Name はBehaviorの実装
func (db *DropBehavior) Name() gc.BehaviorName {
	return gc.BehaviorDrop
}

// NewDropActivity は対象アイテムの束から count 個を落とす先を指定してドロップアクティビティを組む。
// 束を丸ごと落とすときは束の数を渡す
func NewDropActivity(target ecs.Entity, destination gc.GridElement, count int) *gc.Activity {
	comp := NewActivity(gc.BehaviorDrop, 0)
	comp.Params = &gc.PlaceParams{Target: target, Destination: destination, Count: count}
	return comp
}

// Validate はアイテムドロップアクティビティの検証を行う
func (db *DropBehavior) Validate(comp *gc.Activity, _ ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.PlaceParams)
	if !ok {
		return ErrParamsTypeMismatch
	}

	if p.Count < 1 {
		return ErrPlaceCountInvalid
	}

	target := p.Target

	// Targetがバックパック内にあることを確認する
	if !world.Components.LocationInBackpack.Has(target) {
		return errors.New("item is not in the backpack")
	}

	// 配置先タイル座標を取得できるか確認する
	if _, err := requireDestination(comp); err != nil {
		return err
	}

	return nil
}

// Start はアイテムドロップ開始時の処理を実行する
func (db *DropBehavior) Start(comp *gc.Activity, actor ecs.Entity, _ w.World) error {
	if p, ok := comp.Params.(*gc.PlaceParams); ok {
		log.Debug("item drop started", "actor", actor, "target", p.Target)
	}
	return nil
}

// DoTurn はアイテムドロップアクティビティの1ターン分の処理を実行する
func (db *DropBehavior) DoTurn(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	if err := db.performDrop(comp, actor, world); err != nil {
		return err
	}

	Complete(comp)
	return nil
}

// Finish はアイテムドロップ完了時の処理を実行する
func (db *DropBehavior) Finish(_ *gc.Activity, actor ecs.Entity, _ w.World) error {
	log.Debug("item drop activity finished", "actor", actor)
	return nil
}

// Canceled はアイテムドロップキャンセル時の処理を実行する
func (db *DropBehavior) Canceled(comp *gc.Activity, actor ecs.Entity, _ w.World) error {
	log.Debug("item drop canceled", "actor", actor, "reason", comp.CancelReason)
	return nil
}

// performDrop は実際のアイテムドロップ処理を実行する
func (db *DropBehavior) performDrop(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.PlaceParams)
	if !ok {
		return ErrParamsTypeMismatch
	}
	targetTile, err := requireDestination(comp)
	if err != nil {
		return err
	}

	target := p.Target
	// 名前は移動前に確定する。移動後は実体の位置が変わり、名前を引く範囲がずれる
	name := query.GetEntityName(target, world)
	moved := lifecycle.MoveUnitsToField(world, target, p.Count, targetTile, actor)
	formattedName := query.FormatNameCount(name, moved)

	gamelog.New(query.GetGameLog(world)).
		Markup(query.T(world, "Dropped %s.", gamelog.Tag("item", formattedName))).
		Log()

	return nil
}
