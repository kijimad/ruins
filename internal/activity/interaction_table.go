package activity

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/gamelog"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// InteractionSpec は相互作用の1つの種類の決まり。どう発動し、何をし、どう見せるかをここだけに書く。
// 実行は発動範囲と発動方式を確かめてから行うので、関数の欄は公開せず ExecuteInteraction からだけ呼ぶ
type InteractionSpec struct {
	Config gc.InteractionConfig
	// execute は actor が target へこの相互作用を行う
	execute func(actor, target ecs.Entity, world w.World) (*ActionResult, error)
	// collides は歩き込んだときに発動するかを返す。nil は歩き込んでも発動しない
	collides func(world w.World, actor, target ecs.Entity) bool
	// hereMessage は足元に来たときに出す文を返す。nil は文を出さない
	hereMessage func(world w.World, target ecs.Entity) string
	// menuLabel はアクションメニューの行の文言を返す。nil か false はメニューに出さない
	menuLabel func(world w.World, target ecs.Entity, dirLabel string) (string, bool)
}

// InteractionSpecOf は種類ごとの決まりの表を引く。case の1つが表の1行で、種類を足すときはここに1行足す。
// default を置かないので、種類の漏れは exhaustive が検知する。未知の種類はゼロ値を返し、発動範囲の Valid で落ちる
func InteractionSpecOf(kind gc.InteractionKind) InteractionSpec {
	switch kind {
	case gc.InteractionPortalNext:
		return InteractionSpec{
			Config: gc.InteractionConfig{ActivationRange: gc.ActivationRangeSameTile, ActivationWay: gc.ActivationWayManual},
			execute: func(_, _ ecs.Entity, world w.World) (*ActionResult, error) {
				// 共存方式の下り。同一 State 内 swapTo で現階を退避し、再訪で復元できる
				return executePortal(world, gc.WarpDescendEvent(), "next floor warp state change request error", "portal move")
			},
			hereMessage: func(world w.World, _ ecs.Entity) string {
				return query.T(world, "There is a warp gate. Press Enter to move.")
			},
			menuLabel: func(world w.World, _ ecs.Entity, _ string) (string, bool) {
				return query.T(world, "Warp (next floor)"), true
			},
		}
	case gc.InteractionPortalPrev:
		return InteractionSpec{
			Config: gc.InteractionConfig{ActivationRange: gc.ActivationRangeSameTile, ActivationWay: gc.ActivationWayManual},
			execute: func(_, _ ecs.Entity, world w.World) (*ActionResult, error) {
				return executePortal(world, gc.WarpAscendEvent(), "previous floor warp state change request error", "portal move")
			},
			hereMessage: func(world w.World, _ ecs.Entity) string {
				return query.T(world, "There is an up staircase. Press Enter to move.")
			},
			menuLabel: func(world w.World, _ ecs.Entity, _ string) (string, bool) {
				return query.T(world, "Warp (previous floor)"), true
			},
		}
	case gc.InteractionDungeonEnter:
		return InteractionSpec{
			Config: gc.InteractionConfig{ActivationRange: gc.ActivationRangeSameTile, ActivationWay: gc.ActivationWayManual},
			execute: func(_, target ecs.Entity, world w.World) (*ActionResult, error) {
				return executeDungeonEnter(target, world)
			},
			hereMessage: func(world w.World, _ ecs.Entity) string {
				return query.T(world, "There is a ruins entrance. Press Enter to enter.")
			},
			menuLabel: func(world w.World, _ ecs.Entity, _ string) (string, bool) {
				return query.T(world, "Enter ruins"), true
			},
		}
	case gc.InteractionDoor:
		return InteractionSpec{
			Config:  gc.InteractionConfig{ActivationRange: gc.ActivationRangeAdjacent, ActivationWay: gc.ActivationWayOnCollision},
			execute: executeDoor,
			collides: func(world w.World, _, target ecs.Entity) bool {
				// 開いている扉は通り抜ける
				return world.Components.Door.Has(target) && !world.Components.Door.Get(target).IsOpen
			},
			menuLabel: func(world w.World, target ecs.Entity, dirLabel string) (string, bool) {
				if !world.Components.Door.Has(target) {
					return "", false
				}
				if world.Components.Door.Get(target).IsOpen {
					return query.T(world, "Close (%s)", dirLabel), true
				}
				return query.T(world, "Open (%s)", dirLabel), true
			},
		}
	case gc.InteractionTalk:
		return InteractionSpec{
			Config:  gc.InteractionConfig{ActivationRange: gc.ActivationRangeAdjacent, ActivationWay: gc.ActivationWayOnCollision},
			execute: executeTalk,
			collides: func(w.World, ecs.Entity, ecs.Entity) bool {
				return true
			},
			menuLabel: func(world w.World, target ecs.Entity, _ string) (string, bool) {
				if !world.Components.Name.Has(target) {
					return "", false
				}
				return query.T(world, "Talk (%s)", query.GetEntityName(target, world)), true
			},
		}
	case gc.InteractionItem:
		return InteractionSpec{
			Config:  gc.InteractionConfig{ActivationRange: gc.ActivationRangeSameTile, ActivationWay: gc.ActivationWayManual},
			execute: executeItem,
			hereMessage: func(world w.World, target ecs.Entity) string {
				return query.T(world, "%s is here.", gamelog.Tag("item", query.FormatItemName(world, target)))
			},
		}
	case gc.InteractionStorage:
		return InteractionSpec{
			Config:  gc.InteractionConfig{ActivationRange: gc.ActivationRangeAdjacent, ActivationWay: gc.ActivationWayManual},
			execute: executeStorage,
		}
	case gc.InteractionMelee:
		return InteractionSpec{
			Config:  gc.InteractionConfig{ActivationRange: gc.ActivationRangeAdjacent, ActivationWay: gc.ActivationWayOnCollision},
			execute: executeMelee,
			collides: func(world w.World, actor, target ecs.Entity) bool {
				return query.FactionRelation(world, actor, target) == query.RelationHostile
			},
		}
	// 点け消しと乗り物の3つの行は、車体や設備の上に立つので上からも使える。
	// メニューの行は states が足元と隣を走査して組むので、menuLabel を持たない
	case gc.InteractionToggle:
		return InteractionSpec{
			Config: gc.InteractionConfig{ActivationRange: gc.ActivationRangeSameOrAdjacent, ActivationWay: gc.ActivationWayManual},
			execute: func(actor, target ecs.Entity, world w.World) (*ActionResult, error) {
				return Execute(NewToggleActivity(target), actor, world)
			},
		}
	case gc.InteractionOpenVehicleMenu:
		return InteractionSpec{
			Config:  gc.InteractionConfig{ActivationRange: gc.ActivationRangeSameOrAdjacent, ActivationWay: gc.ActivationWayManual},
			execute: executeOpenVehicleMenu,
		}
	case gc.InteractionDrive:
		return InteractionSpec{
			Config:  gc.InteractionConfig{ActivationRange: gc.ActivationRangeSameOrAdjacent, ActivationWay: gc.ActivationWayManual},
			execute: executeDrive,
		}
	// 壊れた置物は通れるので、上に立っても直せる
	case gc.InteractionRepair:
		return InteractionSpec{
			Config: gc.InteractionConfig{ActivationRange: gc.ActivationRangeSameOrAdjacent, ActivationWay: gc.ActivationWayManual},
			execute: func(actor, target ecs.Entity, world w.World) (*ActionResult, error) {
				return Execute(NewRepairActivity(target), actor, world)
			},
			menuLabel: func(world w.World, target ecs.Entity, dirLabel string) (string, bool) {
				return query.T(world, "Repair %s (%s)", query.GetEntityName(target, world), dirLabel), true
			},
		}
	}
	return InteractionSpec{}
}

// MenuLabel は target へのこの相互作用を、アクションメニューに出す行の文言を返す。
// 出さない種類か、出せない状態なら false を返す
func (s InteractionSpec) MenuLabel(world w.World, target ecs.Entity, dirLabel string) (string, bool) {
	if s.menuLabel == nil {
		return "", false
	}
	return s.menuLabel(world, target, dirLabel)
}
