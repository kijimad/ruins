package lifecycle

import (
	"errors"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// StripEmptyStorage は中身の無い収納から収納の相互作用を外し、ただの置物にする。生成の時だけ呼ぶ。プレイヤーの収納に
// 呼ぶと、空のときに開けなくなる。他の相互作用は残し、残りが無ければ Interactable ごと外す
func StripEmptyStorage(world w.World, e ecs.Entity) {
	if !world.Components.Interactable.Has(e) || query.HasStorageItems(world, e) {
		return
	}
	ia := world.Components.Interactable.Get(e)
	rest := slices.DeleteFunc(slices.Clone(ia.Interactions), func(k gc.InteractionKind) bool { return k == gc.InteractionStorage })
	if len(rest) == 0 {
		world.Components.Interactable.Remove(e)
		return
	}
	ia.Interactions = rest
}

// ErrNotDoor は扉でないエンティティを開閉しようとしたときに返す
var ErrNotDoor = errors.New("entity is not a door")

// OpenDoor は扉を開く
func OpenDoor(world w.World, doorEntity ecs.Entity) error {
	if !world.Components.Door.Has(doorEntity) {
		return ErrNotDoor
	}

	doorComp := world.Components.Door.Get(doorEntity)
	return updateDoorState(world, doorEntity, doorComp.Orientation, true)
}

// CloseDoor は扉を閉じる
func CloseDoor(world w.World, doorEntity ecs.Entity) error {
	if !world.Components.Door.Has(doorEntity) {
		return ErrNotDoor
	}

	doorComp := world.Components.Door.Get(doorEntity)
	return updateDoorState(world, doorEntity, doorComp.Orientation, false)
}

// updateDoorState は扉の向きと開閉状態に応じて、状態を更新する
func updateDoorState(world w.World, doorEntity ecs.Entity, orientation gc.DoorOrientation, isOpen bool) error {
	doorComp := world.Components.Door.Get(doorEntity)
	doorComp.Orientation = orientation
	doorComp.IsOpen = isOpen

	// スプライトキーと高さを更新する。
	// 開いた扉は平らな低い物として扱い、高さを下げる。高さが無いのでドロップシャドウを落とさず、
	// 背の高い物の後ろに沈む。閉じた扉は高さのある障壁に戻す。
	if world.Components.SpriteRender.Has(doorEntity) {
		spriteRender := world.Components.SpriteRender.Get(doorEntity)

		if door, ok := doorRaw(world, doorEntity); ok {
			spriteRender.SpriteKey = doorSpriteKey(door, orientation, isOpen)
		}
		if isOpen {
			spriteRender.Depth = rawschema.SpriteDepthRug
		} else {
			spriteRender.Depth = rawschema.SpriteDepthTaller
		}
	}

	// 扉の行に書いた移動コストは開閉で失われる
	if err := gc.Upsert(world.ECS, world.Components.Passage, doorEntity, &gc.Passage{Passable: isOpen}); err != nil {
		return err
	}
	if err := gc.Upsert(world.ECS, world.Components.Visibility, doorEntity, &gc.Visibility{SeeThrough: isOpen}); err != nil {
		return err
	}

	query.InvalidateSpatialIndex(world)
	return nil
}

// SpawnProp は置物を生成する
func SpawnProp(world w.World, propName string, x consts.Tile, y consts.Tile) (ecs.Entity, error) {
	entitySpec, err := raw.NewPropSpec(world.Resources.RawMaster, propName)
	if err != nil {
		return gc.InvalidEntity, err
	}

	entitySpec.GridElement = &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: x, Y: y}}
	entitySpec.LocationOnField = &gc.LocationOnField{}
	if entitySpec.EnemySpawner != nil {
		scheduleEnemySpawner(entitySpec.EnemySpawner, query.GetGameTime(world).TotalTurns)
	}

	e := world.Components.AddEntity(world.ECS, &entitySpec)
	query.InvalidateSpatialIndex(world)
	return e, nil
}

// SpawnDecor は地面の飾りを生成する。置物を数える処理に入らないよう LocationOnField を付けない
func SpawnDecor(world w.World, id string, x consts.Tile, y consts.Tile) (ecs.Entity, error) {
	entitySpec, err := raw.NewDecorSpec(world.Resources.RawMaster, id)
	if err != nil {
		return gc.InvalidEntity, err
	}
	entitySpec.GridElement = &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: x, Y: y}}
	return world.Components.AddEntity(world.ECS, &entitySpec), nil
}

// SpawnDungeonEntrance は raw の dungeon_entrance prop から遺跡入口を生成する。触れて Enter で definitionName の遺跡へ入る。
// 入口はオーバーワールドの地物なので StageBound{overworld} を直接持たせ、遺跡進入時に帯と共に退避されるようにする
func SpawnDungeonEntrance(world w.World, x consts.Tile, y consts.Tile, definitionName string) (ecs.Entity, error) {
	entitySpec, err := raw.NewPropSpec(world.Resources.RawMaster, "dungeon_entrance")
	if err != nil {
		return gc.InvalidEntity, err
	}
	entitySpec.GridElement = &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: x, Y: y}}
	entitySpec.LocationOnField = &gc.LocationOnField{}
	entitySpec.Interactable = &gc.Interactable{Interactions: []gc.InteractionKind{gc.InteractionDungeonEnter}}
	entitySpec.DungeonEntrance = &gc.DungeonEntrance{DefinitionName: definitionName}
	entitySpec.StageBound = &gc.StageBound{Key: gc.NewOverworldStage()}

	e := world.Components.AddEntity(world.ECS, &entitySpec)
	query.InvalidateSpatialIndex(world)
	return e, nil
}

// SpawnDoor は raw の door prop から扉を生成し、向きに合わせて閉じた姿にする
func SpawnDoor(world w.World, pos consts.Coord[consts.Tile], orientation gc.DoorOrientation) (ecs.Entity, error) {
	entitySpec, err := raw.NewPropSpec(world.Resources.RawMaster, "door")
	if err != nil {
		return gc.InvalidEntity, err
	}
	entitySpec.GridElement = &gc.GridElement{Coord: pos}
	entitySpec.LocationOnField = &gc.LocationOnField{}
	entitySpec.Door.Orientation = orientation
	prop, err := raw.GetProp(world.Resources.RawMaster, "door")
	if err != nil {
		return gc.InvalidEntity, err
	}
	entitySpec.SpriteRender.SpriteKey = doorSpriteKey(*prop.Door, orientation, false)

	e := world.Components.AddEntity(world.ECS, &entitySpec)
	query.InvalidateSpatialIndex(world)
	return e, nil
}

// doorRaw は扉の prop の行から扉の見た目の定義を引く。raw の行を持たない扉は ok=false
func doorRaw(world w.World, door ecs.Entity) (rawschema.DoorRaw, bool) {
	if !world.Components.RawID.Has(door) {
		return rawschema.DoorRaw{}, false
	}
	prop, err := raw.GetProp(world.Resources.RawMaster, world.Components.RawID.Get(door).ID)
	if err != nil || prop.Door == nil {
		return rawschema.DoorRaw{}, false
	}
	return *prop.Door, true
}

// doorSpriteKey は扉の向きと開閉に応じたスプライトキーを返す
func doorSpriteKey(door rawschema.DoorRaw, orientation gc.DoorOrientation, isOpen bool) string {
	switch {
	case orientation == gc.DoorOrientationHorizontal && isOpen:
		return door.HorizontalOpen
	case isOpen:
		return door.VerticalOpen
	case orientation == gc.DoorOrientationHorizontal:
		return door.HorizontalClosed
	default:
		return door.VerticalClosed
	}
}

// SpawnCube は raw の cube prop からプレイヤーに随伴する移動拠点キューブをオーバーワールドに生成し、帯へ明示束縛する。
// 味方の陣営に属し、敵から狙われる。戦闘の方針は rawschema.Passive なので、敵がいても殴られても移動方針だけで動く。
// 自分の拠点を殴れないよう、操作は随伴の操作だけにする
func SpawnCube(world w.World, pos consts.Coord[consts.Tile]) (ecs.Entity, error) {
	entitySpec, err := raw.NewPropSpec(world.Resources.RawMaster, "cube")
	if err != nil {
		return gc.InvalidEntity, err
	}
	entitySpec.GridElement = &gc.GridElement{Coord: pos}
	entitySpec.Cube = &gc.Cube{}
	entitySpec.FactionAlly = &gc.FactionAlly{}
	entitySpec.Charge = &gc.Charge{Max: int(consts.CubeFuelCapacityBase), Current: int(consts.CubeFuelCapacityBase)}
	entitySpec.SoloAI = &gc.SoloAI{
		CombatDefault: rawschema.Passive,
		CombatCurrent: rawschema.Passive,
		Movement:      rawschema.Follow,
		SubState:      gc.AIStateWaiting,
	}
	entitySpec.TurnBased = &gc.TurnBased{}
	entitySpec.LocationOnField = &gc.LocationOnField{}
	entitySpec.StageBound = &gc.StageBound{Key: gc.NewOverworldStage()}
	entitySpec.WeightCapacity = &gc.WeightCapacity{Max: consts.Milligram(consts.CubeWeightCapacityKg * consts.MilligramPerKg)}
	entitySpec.Interactable = &gc.Interactable{Interactions: []gc.InteractionKind{gc.InteractionOpenCubeMenu, gc.InteractionSwap}}
	cube := world.Components.AddEntity(world.ECS, &entitySpec)
	query.InvalidateSpatialIndex(world)
	maxAP := query.CalculateMaxActionPoints(world, cube)
	world.Components.TurnBased.Get(cube).AP = gc.IntPool{Current: maxAP, Max: maxAP}
	return cube, nil
}
