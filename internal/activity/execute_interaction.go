package activity

import (
	"errors"
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/gamelog"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/gameaction"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// igniteChargeCost は着火で火種の残量が減る量。火を点ける手間を残量で払う
const igniteChargeCost = 30

var (
	// errDoorInteractionNoDoor は扉の相互作用の対象がDoorを持たないときに返す
	errDoorInteractionNoDoor = errors.New("DoorInteraction but no Door component")
	// errTalkInteractionNoDialog は会話の相互作用の対象がDialogを持たないときに返す
	errTalkInteractionNoDialog = errors.New("TalkInteraction but no Dialog component")
	// errNoDungeonDestination は遺跡の入口が行き先の遺跡を持たないときに返す
	errNoDungeonDestination = errors.New("dungeon entrance has no destination dungeon definition")
	// errNoFireStarter は火をつける火種を持たないときに返す
	errNoFireStarter = errors.New("no fire starter to ignite with")
	// errHearthNotUnlit は火を入れる対象が火の入っていない炉でないときに返す
	errHearthNotUnlit = errors.New("target is not an unlit hearth")
	// errIgniteNoPosition は着火の対象が位置を持たないときに返す
	errIgniteNoPosition = errors.New("ignite target has no position")
	// errNoFuelToIgnite は着火の対象のマスに燃える物が無いときに返す
	errNoFuelToIgnite = errors.New("no fuel to ignite at tile")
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

	// 運転している間は操縦盤のほかの設備を使わない。隣に停めた別のキューブの操縦盤も、そこから設備を変えられるので使わせない
	if driven, driving := query.DrivenCube(world); driving && world.Components.Deployable.Has(target) && world.Components.Prop.Has(target) && !isSeatOf(world, target, driven) {
		msg := query.T(world, "You cannot use facilities while driving.")
		gamelog.New(query.GetGameLog(world)).Markup(msg).Log()
		return &ActionResult{Success: false, State: gc.ActivityStateCanceled, Message: msg}, nil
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
		cube, ok := query.FacilityCube(world, target)
		if !ok {
			return nil, fmt.Errorf("controls is not on a cube body")
		}
		return executePortal(world, gc.OpenCubeMenuEvent(cube), "cube menu state change request error", "opened cube menu")
	case gc.InteractionIgnite:
		return executeIgnite(actor, target, world)
	case gc.InteractionFeedFuel:
		return executeFeedFuel(target, world)
	}
	// default を置かず exhaustive に全種別を強制する。未知入力は raw/save 由来でありうるので
	// panic せず error で loud に落とす
	return nil, fmt.Errorf("unknown interaction type: %s", interaction)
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

// executeIgnite は隣接タイルの燃焼物に火をつける。target はそのタイルにある燃料の代表。
// タイルへ炎だけを立て、タイル上の燃焼物をすべて残ターン数へ畳み込んで燃やし始める。
// 石組などの構造物は伴わず、地面で燃える火そのものを生む。
// 足元でなく隣接タイルに火が立つのは、足元だと自分が燃えるため。使った火種が残量を持てば減らす。
// target が炉なら、炉へくべる燃料を選ぶメニューを開く。火は最初にくべた燃料で LightHearth が入れる
func executeIgnite(actor, target ecs.Entity, world w.World) (*ActionResult, error) {
	starter, ok := query.FireStarterOf(world, actor)
	if !ok {
		return nil, errNoFireStarter
	}
	if world.Components.Hearth.Has(target) {
		return executeFeedFuel(target, world)
	}
	if !world.Components.GridElement.Has(target) {
		return nil, errIgniteNoPosition
	}
	coord := world.Components.GridElement.Get(target).Coord

	fire, err := lifecycle.SpawnProp(world, "fire", coord.X, coord.Y)
	if err != nil {
		return nil, fmt.Errorf("spawn fire: %w", err)
	}

	// 着火する。Burning を付けてから、タイル上の燃焼物をすべて残ターン数へ畳み込む
	world.Components.Burning.Add(fire, &gc.Burning{})
	burned := 0
	for _, f := range fieldFuelOnTile(world, coord) {
		lifecycle.AddFuel(world, fire, f)
		burned++
	}
	if burned == 0 {
		// くべる燃料が無かった。火にならないので後始末する。
		// 呼び出し側が燃料のあるタイルだけを対象にするので通常は起きない
		world.Components.Burning.Remove(fire)
		world.ECS.RemoveEntity(fire)
		query.InvalidateSpatialIndex(world)
		return nil, errNoFuelToIgnite
	}

	// 火は光源を持つ。灯りを即反映するため視界の再計算を要求する
	query.GetVisionState(world).RequestUpdate()
	if world.Components.Charge.Has(starter) {
		gameaction.ConsumeCharge(world, starter, igniteChargeCost)
	}

	return &ActionResult{Success: true, ActivityName: gc.BehaviorIgnite, Message: "lit a fire"}, nil
}

// LightHearth は火の入っていない炉 hearth へ fuel をくべて火を入れる。actor の火種を使い、残量を持てば減らす
func LightHearth(world w.World, actor, hearth, fuel ecs.Entity) error {
	if !query.IsUnlitHearth(world, hearth) {
		return errHearthNotUnlit
	}
	starter, ok := query.FireStarterOf(world, actor)
	if !ok {
		return errNoFireStarter
	}
	world.Components.Burning.Add(hearth, &gc.Burning{})
	lifecycle.AddFuel(world, hearth, fuel)
	query.GetVisionState(world).RequestUpdate()
	if world.Components.Charge.Has(starter) {
		gameaction.ConsumeCharge(world, starter, igniteChargeCost)
	}
	return nil
}

// fieldFuelOnTile は指定タイルの地面にある燃焼物を集めて返す。
// 走査中の構造変更を避けるため、先に集めてから呼び出し側が処理する。火自身は燃料でないので混ざらない
func fieldFuelOnTile(world w.World, coord consts.Coord[consts.Tile]) []ecs.Entity {
	var fuels []ecs.Entity
	// 地面の燃焼物は座標で絞るので GridElement も条件に入れる。フィルタで保証されるので Get は安全
	q := query.ActiveFilter3[gc.Material, gc.LocationOnField, gc.GridElement](world).Query()
	for q.Next() {
		e := q.Entity()
		if !query.IsCombustible(world, e) {
			continue
		}
		if world.Components.GridElement.Get(e).Coord == coord {
			fuels = append(fuels, e)
		}
	}
	return fuels
}

// executeFeedFuel は隣接の火への給油メニューを開く。target は燃料をくべる火。
// 実際のくべる操作はメニューが担い、選んだ燃料を残ターン数へ畳み込む
func executeFeedFuel(fire ecs.Entity, world w.World) (*ActionResult, error) {
	if err := lifecycle.RequestStateChange(world, gc.OpenFeedFuelEvent(fire)); err != nil {
		return nil, fmt.Errorf("feed fuel menu state change request error: %w", err)
	}
	return &ActionResult{Success: true, ActivityName: gc.BehaviorFeedFuel, Message: "opened fuel feeding"}, nil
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

// isSeatOf は facility が cube の操縦盤かを返す
func isSeatOf(world w.World, facility, cube ecs.Entity) bool {
	seat, ok := query.CubeControlsOf(world, cube)
	return ok && seat == facility
}
