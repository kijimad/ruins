package activity

import (
	"errors"
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

var (
	// errDoorInteractionNoDoor は扉の相互作用の対象がDoorを持たないときに返す
	errDoorInteractionNoDoor = errors.New("DoorInteraction but no Door component")
	// errTalkInteractionNoDialog は会話の相互作用の対象がDialogを持たないときに返す
	errTalkInteractionNoDialog = errors.New("TalkInteraction but no Dialog component")
	// errNoDungeonDestination は遺跡の入口が行き先の遺跡を持たないときに返す
	errNoDungeonDestination = errors.New("dungeon entrance has no destination dungeon definition")
)

// ExecuteInteraction は相互作用の種類に応じたアクティビティを実行する。
func ExecuteInteraction(actor ecs.Entity, target ecs.Entity, interaction gc.InteractionKind, world w.World) (*ActionResult, error) {
	config := interaction.Config()

	if err := config.ActivationRange.Valid(); err != nil {
		return nil, fmt.Errorf("invalid ActivationRange: %w", err)
	}
	if err := config.ActivationWay.Valid(); err != nil {
		return nil, fmt.Errorf("invalid ActivationWay: %w", err)
	}

	switch interaction {
	case gc.InteractionPortalNext:
		// 共存方式の下り。同一 State 内 swapTo で現階を退避し、再訪で復元できる
		return executePortal(world, gc.WarpDescendEvent(), "next floor warp state change request error", "portal move")
	case gc.InteractionPortalPrev:
		return executePortal(world, gc.WarpAscendEvent(), "previous floor warp state change request error", "portal move")
	case gc.InteractionDungeonEnter:
		return executeDungeonEnter(target, world)
	case gc.InteractionDoor:
		return executeDoor(actor, target, world)
	case gc.InteractionTalk:
		return executeTalk(actor, target, world)
	case gc.InteractionItem:
		return executeItem(actor, target, world)
	case gc.InteractionStorage:
		return executeStorage(actor, target, world)
	case gc.InteractionMelee:
		return executeMelee(actor, target, world)
	case gc.InteractionOpenCubeMenu:
		return executeOpenCubeMenu(actor, target, world)
	case gc.InteractionDrive:
		return executeDrive(actor, target, world)
	case gc.InteractionToggle:
		return Execute(NewToggleActivity(target), actor, world)
	}
	// default を置かず exhaustive に全種別を強制する。未知入力は raw/save 由来でありうるので
	// panic せず error で loud に落とす
	return nil, fmt.Errorf("unknown interaction type: %s", interaction)
}

// executeOpenCubeMenu は、停めたキューブ cube の車体のマスに立つ actor のために、キューブのメニューを開く要求を出す。
// 運転している間は開かない。設備を動かすと、運転する者が操縦盤から外れるため
func executeOpenCubeMenu(actor, cube ecs.Entity, world w.World) (*ActionResult, error) {
	if !world.Components.Cube.Has(cube) {
		return nil, errTargetNotCube
	}
	if !world.Components.Deployed.Has(cube) {
		return nil, errCubeDriving
	}
	if !world.Components.GridElement.Has(actor) || !query.InCubeBody(world, cube, world.Components.GridElement.Get(actor).Coord) {
		return nil, errNotOnCubeBody
	}
	return executePortal(world, gc.OpenCubeMenuEvent(cube), "cube menu state change request error", "opened cube menu")
}

// executeDrive は actor が cube の運転を始めるかやめる。運転しているキューブでは運転する者が操縦盤の上にいて、
// 運転するのは1台だけ、という決まりを守るため、始めるのは操縦盤の上に立ち、ほかに運転しているキューブが無いときだけにする。
// やめるのは立ち位置を見ない。運転している間は運転する者が操縦盤の上にいる決まりなので、やめて崩れる決まりが無い。
// 運転の1歩は入力で動かす者を車体と一緒に動かすので、actor は入力で動かす者を前提にする
func executeDrive(actor, cube ecs.Entity, world w.World) (*ActionResult, error) {
	if !world.Components.Cube.Has(cube) {
		return nil, errTargetNotCube
	}
	if world.Components.Deployed.Has(cube) {
		if _, driven := query.DrivenCube(world); driven {
			return nil, errAnotherCubeDriven
		}
		if !world.Components.GridElement.Has(actor) || !query.OnCubeControls(world, cube, world.Components.GridElement.Get(actor).Coord) {
			return nil, errNotOnCubeControls
		}
		lifecycle.StartDriving(world, cube)
	} else {
		lifecycle.StopDriving(world, cube)
	}
	return &ActionResult{Success: true, ActivityName: gc.BehaviorDrive, Message: "toggled driving"}, nil
}

// executePortal は状態機械へ遷移リクエストを投げる。実際の SwapTo や画面遷移は状態機械が担う。
// ポータル・キューブの入退場・コントロールパネルなど、リクエストを1つ出して終わる相互作用が共通で使う。
// failMsg はリクエスト失敗時にエラーへ前置する文脈、successMsg は成功時に ActionResult へ載せる表示。
func executePortal(world w.World, event gc.StateChangeRequest, failMsg, successMsg string) (*ActionResult, error) {
	if err := lifecycle.RequestStateChange(world, event); err != nil {
		return nil, fmt.Errorf("%s: %w", failMsg, err)
	}
	return &ActionResult{Success: true, ActivityName: gc.BehaviorPortal, Message: successMsg}, nil
}

// executeDungeonEnter は遺跡入口の進入先を入口プロップの DungeonEntrance から読み、遺跡進入を要求する。
// 入口ごとに進入先が違うため、イベントに定義名を載せて運ぶ。
func executeDungeonEnter(target ecs.Entity, world w.World) (*ActionResult, error) {
	if !world.Components.DungeonEntrance.Has(target) {
		return nil, errNoDungeonDestination
	}
	defName := world.Components.DungeonEntrance.Get(target).DefinitionName
	// 地上を離れる前に運転しているキューブを停める。離れている間は手番が回らず、戻った直後に停める前に帯がずれうる
	if cube, ok := query.DrivenCube(world); ok {
		lifecycle.StopDriving(world, cube)
	}
	if err := lifecycle.RequestStateChange(world, gc.WarpDungeonEnterEvent(defName)); err != nil {
		return nil, fmt.Errorf("dungeon entry state change request error: %w", err)
	}
	return &ActionResult{Success: true, ActivityName: gc.BehaviorPortal, Message: "dungeon entry"}, nil
}

func executeDoor(actor ecs.Entity, doorEntity ecs.Entity, world w.World) (*ActionResult, error) {
	if !world.Components.Door.Has(doorEntity) {
		return nil, errDoorInteractionNoDoor
	}

	door := world.Components.Door.Get(doorEntity)

	if door.IsOpen {
		return Execute(NewCloseDoorActivity(doorEntity), actor, world)
	}
	return Execute(NewOpenDoorActivity(doorEntity), actor, world)
}

func executeTalk(actor ecs.Entity, npcEntity ecs.Entity, world w.World) (*ActionResult, error) {
	if !world.Components.Dialog.Has(npcEntity) {
		return nil, errTalkInteractionNoDialog
	}

	result, err := Execute(NewTalkActivity(npcEntity), actor, world)
	if err != nil {
		return nil, fmt.Errorf("talk action failed: %w", err)
	}

	return result, nil
}

func executeItem(actor ecs.Entity, target ecs.Entity, world w.World) (*ActionResult, error) {
	return Execute(NewPickupStackActivity(world, target, query.GetEntityCount(world, target)), actor, world)
}

// executeStorage はまだ探していない収納なら探すアクティビティを始め、探し終えた収納なら収納画面を開く
func executeStorage(actor, storageEntity ecs.Entity, world w.World) (*ActionResult, error) {
	if !world.Components.Searched.Has(storageEntity) {
		return Execute(NewSearchActivity(storageEntity, world), actor, world)
	}
	if err := lifecycle.RequestStateChange(world, gc.OpenStorageEvent(storageEntity)); err != nil {
		return nil, fmt.Errorf("storage menu state change request error: %w", err)
	}
	return &ActionResult{Success: true, ActivityName: gc.BehaviorStorage, Message: "opened storage"}, nil
}

func executeMelee(actor ecs.Entity, target ecs.Entity, world w.World) (*ActionResult, error) {
	return Execute(NewMeleeActivity(target), actor, world)
}
