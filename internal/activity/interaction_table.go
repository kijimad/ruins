package activity

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/gamelog"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// interactionSpec は相互作用の1つの種類の決まり。どう発動し、何をし、どう見せるかをここだけに書く
type interactionSpec struct {
	config gc.InteractionConfig
	// execute は actor が target へこの相互作用を行う
	execute func(actor, target ecs.Entity, world w.World) (*ActionResult, error)
	// collides は歩き込んだときに発動するかを返す。nil は歩き込んでも発動しない
	collides func(world w.World, actor, target ecs.Entity) bool
	// hereMessage は足元に来たときに出す文を返す。nil は文を出さない
	hereMessage func(world w.World, target ecs.Entity) string
	// menuLabel はアクションメニューの行の文言を返す。nil か false はメニューに出さない
	menuLabel func(world w.World, target ecs.Entity, dirLabel string) (string, bool)
}

// interactionSpecOf は種類ごとの決まりの表を引く。case の1つが表の1行で、種類を足すときはここに1行足す。
// default を置かないので、種類の漏れは exhaustive が検知する。未知の種類はゼロ値を返し、発動範囲の Valid で落ちる
func interactionSpecOf(kind gc.InteractionKind) interactionSpec {
	switch kind {
	case gc.InteractionPortalNext:
		return interactionSpec{
			config: gc.InteractionConfig{ActivationRange: gc.ActivationRangeSameTile, ActivationWay: gc.ActivationWayManual},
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
		return interactionSpec{
			config: gc.InteractionConfig{ActivationRange: gc.ActivationRangeSameTile, ActivationWay: gc.ActivationWayManual},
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
		return interactionSpec{
			config: gc.InteractionConfig{ActivationRange: gc.ActivationRangeSameTile, ActivationWay: gc.ActivationWayManual},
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
		return interactionSpec{
			config:  gc.InteractionConfig{ActivationRange: gc.ActivationRangeAdjacent, ActivationWay: gc.ActivationWayOnCollision},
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
		return interactionSpec{
			config:  gc.InteractionConfig{ActivationRange: gc.ActivationRangeAdjacent, ActivationWay: gc.ActivationWayOnCollision},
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
		return interactionSpec{
			config:  gc.InteractionConfig{ActivationRange: gc.ActivationRangeSameTile, ActivationWay: gc.ActivationWayManual},
			execute: executeItem,
			hereMessage: func(world w.World, target ecs.Entity) string {
				return query.T(world, "%s is here.", gamelog.Tag("item", query.FormatItemName(world, target)))
			},
		}
	case gc.InteractionStorage:
		return interactionSpec{
			config:  gc.InteractionConfig{ActivationRange: gc.ActivationRangeAdjacent, ActivationWay: gc.ActivationWayManual},
			execute: executeStorage,
		}
	case gc.InteractionMelee:
		return interactionSpec{
			config:  gc.InteractionConfig{ActivationRange: gc.ActivationRangeAdjacent, ActivationWay: gc.ActivationWayOnCollision},
			execute: executeMelee,
			collides: func(world w.World, actor, target ecs.Entity) bool {
				return query.FactionRelation(world, actor, target) == query.RelationHostile
			},
		}
	case gc.InteractionToggle:
		// 点け消しとキューブの3つは、車体や設備の上に立つので上からも使える。メニューの行は states が足元と隣を走査して組む
		return interactionSpec{
			config: gc.InteractionConfig{ActivationRange: gc.ActivationRangeSameOrAdjacent, ActivationWay: gc.ActivationWayManual},
			execute: func(actor, target ecs.Entity, world w.World) (*ActionResult, error) {
				return Execute(NewToggleActivity(target), actor, world)
			},
		}
	case gc.InteractionOpenCubeMenu:
		return interactionSpec{
			config:  gc.InteractionConfig{ActivationRange: gc.ActivationRangeSameOrAdjacent, ActivationWay: gc.ActivationWayManual},
			execute: executeOpenCubeMenu,
		}
	case gc.InteractionDrive:
		return interactionSpec{
			config:  gc.InteractionConfig{ActivationRange: gc.ActivationRangeSameOrAdjacent, ActivationWay: gc.ActivationWayManual},
			execute: executeDrive,
		}
	}
	return interactionSpec{}
}

// InteractionConfigOf は種類の発動範囲と発動方式を返す。未知の種類はゼロ値の無効な設定を返す。
// 未知の種類は raw や保存から来うるので、panic せず呼ぶ側の Valid で落とす
func InteractionConfigOf(kind gc.InteractionKind) gc.InteractionConfig {
	return interactionSpecOf(kind).config
}

// InteractionMenuLabel は target への種類 kind の相互作用を、アクションメニューに出す行の文言を返す。
// 出さない種類か、出せない状態なら false を返す
func InteractionMenuLabel(world w.World, kind gc.InteractionKind, target ecs.Entity, dirLabel string) (string, bool) {
	spec := interactionSpecOf(kind)
	if spec.menuLabel == nil {
		return "", false
	}
	return spec.menuLabel(world, target, dirLabel)
}
