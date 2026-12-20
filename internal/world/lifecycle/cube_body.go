package lifecycle

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// SpawnCube は raw の cubes の行 id のキューブを、操縦盤のマス seat に停めて生成する。車体は最初の形 query.DefaultBodyShape の枠で組み、
// 操縦盤を前の列の右端に置く。オーバーワールドの帯へ明示束縛する
func SpawnCube(world w.World, id rawschema.CubeId, seat plane.Coord[consts.Tile]) (ecs.Entity, error) {
	row, err := raw.GetCube(world.Resources.RawMaster, id)
	if err != nil {
		return gc.InvalidEntity, err
	}
	entitySpec := gc.EntitySpec{
		Name:            &gc.Name{Name: i18n.Msgid(row.Name)},
		RawID:           &gc.RawID{ID: string(row.Id)},
		Description:     &gc.Description{Description: i18n.Msgid(row.Description)},
		GridElement:     &gc.GridElement{Coord: seat},
		Cube:            &gc.Cube{},
		Deployed:        &gc.Deployed{},
		EnergyStore:     &gc.EnergyStore{Kind: rawschema.EnergyKindHeat, Amount: gc.EnergyAmount(consts.CubeFuelCapacityBase)},
		LocationOnField: &gc.LocationOnField{},
		StageBound:      &gc.StageBound{Key: gc.NewOverworldStage()},
		StorageCapacity: &gc.StorageCapacity{Max: consts.Milligram(consts.CubeWeightCapacityKg * consts.MilligramPerKg)},
	}
	// 操縦盤を最初に作る。途中で失敗しても、操縦盤の無い枠だけが残ることはない
	if _, err := spawnFacility(world, row.Controls, seat); err != nil {
		return gc.InvalidEntity, err
	}
	for _, o := range query.DefaultBodyShape() {
		if _, err := spawnFacility(world, row.Frame, seat.Add(o)); err != nil {
			return gc.InvalidEntity, err
		}
	}
	return world.Components.AddEntity(world.ECS, &entitySpec), nil
}

// spawnFacility は設備 id を、coord のマスに置いた状態で生成する。キューブと同じくオーバーワールドの帯へ明示束縛する
func spawnFacility(world w.World, id rawschema.ItemId, coord plane.Coord[consts.Tile]) (ecs.Entity, error) {
	item, err := spawnItemBase(world, id)
	if err != nil {
		return gc.InvalidEntity, err
	}
	ensureRemoved(world.Components.Item, item)
	EnsureMarker(world, world.Components.Prop, item, &gc.Prop{})
	MoveToField(world, item, nil)
	world.Components.GridElement.Add(item, &gc.GridElement{Coord: coord})
	world.Components.StageBound.Add(item, &gc.StageBound{Key: gc.NewOverworldStage()})
	query.InvalidateSpatialIndex(world)
	return item, nil
}

// LoadStartingFacilities はキューブの行 id が持つ最初の設備を車体に置き、容器へ中身を入れる。ゲームを始めるときにだけ呼ぶ
func LoadStartingFacilities(world w.World, id rawschema.CubeId, cube ecs.Entity) error {
	row, err := raw.GetCube(world.Resources.RawMaster, id)
	if err != nil {
		return err
	}
	seat := world.Components.GridElement.Get(cube).Coord
	for _, f := range row.StartingFacilities {
		facility, err := spawnFacility(world, f.Id, seat.Add(plane.Coord[consts.Tile]{X: consts.Tile(f.X), Y: consts.Tile(f.Y)}))
		if err != nil {
			return err
		}
		for _, c := range f.Contents {
			item, err := spawnItemBase(world, c)
			if err != nil {
				return err
			}
			if err := MoveToStorage(world, item, facility); err != nil {
				return err
			}
		}
	}
	return nil
}

// StartDriving はキューブの運転を始める。Deployed を外す
func StartDriving(world w.World, cube ecs.Entity) {
	ensureRemoved(world.Components.Deployed, cube)
}

// StopDriving はキューブの運転をやめて停める。プレイヤーは操縦盤の上にいたままで、どこへも移さない
func StopDriving(world w.World, cube ecs.Entity) {
	EnsureMarker(world, world.Components.Deployed, cube, &gc.Deployed{})
}

// ShiftCube はキューブと車体の設備と枠を d だけ動かす。容器の中身は容器に属しているので一緒に運ばれる。
// 車体のマスにただ置いたアイテムとキャラクターは動かさない。設備は通れて移動コストも無いので、空間索引は変わらない
func ShiftCube(world w.World, cube ecs.Entity, d plane.Coord[consts.Tile]) {
	facilities := query.BodyFacilities(world, cube)
	g := world.Components.GridElement.Get(cube)
	g.Coord = g.Add(d)
	for _, f := range facilities {
		fg := world.Components.GridElement.Get(f)
		fg.Coord = fg.Add(d)
	}
}

// TurnCube はキューブを操縦盤の周りに向き to へ回す。車体の枠と設備を回した位置へ移し、前の向きを変える。
// キューブの位置は操縦盤のマスなので動かない。車体のマスにただ置いたアイテムとキャラクターは動かさない
func TurnCube(world w.World, cube ecs.Entity, to plane.Coord[consts.Tile]) {
	pivot := world.Components.GridElement.Get(cube).Coord
	from := query.CubeFacing(world, cube)
	facilities := query.BodyFacilities(world, cube)
	for _, f := range facilities {
		fg := world.Components.GridElement.Get(f)
		fg.Coord = query.RotateAround(fg.Coord, pivot, from, to)
	}
	world.Components.Cube.Get(cube).Facing = to
}
