package lifecycle

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

var (
	// errInvalidLootCount は収納の置物の行の件数の表記が不正なときに返す
	errInvalidLootCount = errors.New("invalid lootCount notation")
	// errDrawLoot は戦利品表からの抽選に失敗したときに返す
	errDrawLoot = errors.New("failed to draw item")
)

// FillStorage は収納 storage に、置物の行 prop の件数のダイスに倍率 multiplier を掛けた回数だけ、戦利品表 tableID から危険度 danger で引いて入れる。
// prop は収納を持つ行に限る。件数を持たない行は1回引く。何も入らなければ開けない置物にする
func FillStorage(world w.World, storage ecs.Entity, prop rawschema.Prop, tableID rawschema.ItemTableId, danger consts.Danger, multiplier float64, rng *rand.Rand) error {
	table, err := raw.GetItemTable(world.Resources.RawMaster, tableID)
	if err != nil {
		return fmt.Errorf("failed to get ItemTable '%s': %w", tableID, err)
	}
	dice := random.Dice{Base: 1, Sides: 1}
	if prop.Storage.LootCount != nil {
		d, err := random.ParseDice(*prop.Storage.LootCount)
		if err != nil {
			return fmt.Errorf("%w for container %q: %w", errInvalidLootCount, prop.Name, err)
		}
		dice = d
	}
	for range random.Scale(rng, dice.Roll(rng), multiplier) {
		draws, err := raw.DrawFromItemTable(world.Resources.RawMaster, table, rng, int(danger))
		if err != nil {
			return fmt.Errorf("%w: %w", errDrawLoot, err)
		}
		for _, d := range draws {
			if err := SpawnStorageLoot(world, d.ID, d.Count, storage, rng); err != nil {
				return fmt.Errorf("failed to spawn item '%s': %w", d.ID, err)
			}
		}
	}
	StripEmptyStorage(world, storage)
	return nil
}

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
func SpawnProp(world w.World, propID rawschema.PropId, x consts.Tile, y consts.Tile) (ecs.Entity, error) {
	entitySpec, err := raw.NewPropSpec(world.Resources.RawMaster, propID)
	if err != nil {
		return gc.InvalidEntity, err
	}

	entitySpec.GridElement = &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: x, Y: y}}
	entitySpec.LocationOnField = &gc.LocationOnField{}
	if entitySpec.EnemySpawner != nil {
		scheduleEnemySpawner(entitySpec.EnemySpawner, query.GetGameTime(world).TotalTurns)
	}

	e := world.Components.AddEntity(world.ECS, &entitySpec)
	query.InvalidateSpatialIndex(world)
	return e, nil
}

// SpawnDecor は地面の飾りを生成する。置物を数える処理に入らないよう LocationOnField を付けない
func SpawnDecor(world w.World, id rawschema.DecorId, x consts.Tile, y consts.Tile) (ecs.Entity, error) {
	entitySpec, err := raw.NewDecorSpec(world.Resources.RawMaster, id)
	if err != nil {
		return gc.InvalidEntity, err
	}
	entitySpec.GridElement = &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: x, Y: y}}
	return world.Components.AddEntity(world.ECS, &entitySpec), nil
}

// SpawnDungeonEntrance は遺跡の入口の欄を持つ置物の行 id から遺跡入口を生成する。触れて Enter で definitionName の遺跡へ入る。
// 入口はオーバーワールドの地物なので StageBound{overworld} を直接持たせ、遺跡進入時に帯と共に退避されるようにする
func SpawnDungeonEntrance(world w.World, id rawschema.PropId, x consts.Tile, y consts.Tile, definitionName string) (ecs.Entity, error) {
	entitySpec, err := raw.NewPropSpec(world.Resources.RawMaster, id)
	if err != nil {
		return gc.InvalidEntity, err
	}
	entitySpec.GridElement = &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: x, Y: y}}
	entitySpec.LocationOnField = &gc.LocationOnField{}
	entitySpec.DungeonEntrance = &gc.DungeonEntrance{DefinitionName: definitionName}
	entitySpec.StageBound = &gc.StageBound{Key: gc.NewOverworldStage()}

	e := world.Components.AddEntity(world.ECS, &entitySpec)
	query.InvalidateSpatialIndex(world)
	return e, nil
}

// SpawnDoor は扉の欄を持つ置物の行 id から扉を生成し、向きに合わせて閉じた姿にする
func SpawnDoor(world w.World, id rawschema.PropId, pos plane.Coord[consts.Tile], orientation gc.DoorOrientation) (ecs.Entity, error) {
	prop, err := raw.GetProp(world.Resources.RawMaster, id)
	if err != nil {
		return gc.InvalidEntity, err
	}
	if prop.Door == nil {
		return gc.InvalidEntity, fmt.Errorf("%w: %s", ErrNotDoor, id)
	}
	entitySpec, err := raw.NewPropSpec(world.Resources.RawMaster, id)
	if err != nil {
		return gc.InvalidEntity, err
	}
	entitySpec.GridElement = &gc.GridElement{Coord: pos}
	entitySpec.LocationOnField = &gc.LocationOnField{}
	entitySpec.Door.Orientation = orientation
	entitySpec.SpriteRender.SpriteKey = doorSpriteKey(*prop.Door, orientation, false)

	e := world.Components.AddEntity(world.ECS, &entitySpec)
	query.InvalidateSpatialIndex(world)
	return e, nil
}

// doorRaw は扉の prop の行から扉の見た目の定義を引く。raw の行を持たない扉は ok=false
func doorRaw(world w.World, door ecs.Entity) (rawschema.DoorRaw, bool) {
	if !world.Components.PropSource.Has(door) {
		return rawschema.DoorRaw{}, false
	}
	prop, err := raw.GetProp(world.Resources.RawMaster, world.Components.PropSource.Get(door).ID)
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
