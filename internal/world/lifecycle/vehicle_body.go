package lifecycle

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// SpawnVehicle は raw の vehicles の行 id の乗り物を、位置 at に停めて生成する。車体は行の body の枠で組む。
// オーバーワールドの帯へ明示束縛する
func SpawnVehicle(world w.World, id rawschema.VehicleId, at plane.Coord[consts.Tile]) (ecs.Entity, error) {
	row, err := raw.GetVehicle(world.Resources.RawMaster, id)
	if err != nil {
		return gc.InvalidEntity, err
	}
	spec, err := raw.NewVehicleSpec(world.Resources.RawMaster, id)
	if err != nil {
		return gc.InvalidEntity, err
	}
	spec.GridElement = &gc.GridElement{Coord: at}
	spec.LocationOnField = &gc.LocationOnField{}
	spec.StageBound = &gc.StageBound{Key: gc.NewOverworldStage()}
	// 枠を置き始めてから失敗すると、乗り物を持たない枠が地上に残る。置く前にすべての枠を引けるか確かめる
	for _, t := range row.Body {
		if _, err := raw.NewItemSpec(world.Resources.RawMaster, t.Frame); err != nil {
			return gc.InvalidEntity, err
		}
	}
	for _, t := range row.Body {
		if err := spawnFacility(world, t.Frame, at.Add(plane.Coord[consts.Tile]{X: consts.Tile(t.Dx), Y: consts.Tile(t.Dy)})); err != nil {
			return gc.InvalidEntity, err
		}
	}
	return world.Components.AddEntity(world.ECS, &spec), nil
}

// spawnFacility は設備 id を、coord のマスに置いた状態で生成する。乗り物と同じくオーバーワールドの帯へ明示束縛する
func spawnFacility(world w.World, id rawschema.ItemId, coord plane.Coord[consts.Tile]) error {
	item, err := spawnItemBase(world, id)
	if err != nil {
		return err
	}
	ensureRemoved(world.Components.Item, item)
	EnsureMarker(world, world.Components.Prop, item, &gc.Prop{})
	MoveToField(world, item, nil)
	world.Components.GridElement.Add(item, &gc.GridElement{Coord: coord})
	world.Components.StageBound.Add(item, &gc.StageBound{Key: gc.NewOverworldStage()})
	query.InvalidateSpatialIndex(world)
	return nil
}

// StartDriving は乗り物の運転を始める。Deployed を外す
func StartDriving(world w.World, vehicle ecs.Entity) {
	ensureRemoved(world.Components.Deployed, vehicle)
}

// StopDriving は乗り物の運転をやめて停める。プレイヤーは車体の上にいたままで、どこへも移さない
func StopDriving(world w.World, vehicle ecs.Entity) {
	EnsureMarker(world, world.Components.Deployed, vehicle, &gc.Deployed{})
}

// ShiftVehicle は乗り物と車体の設備と枠を d だけ動かす。容器の中身は容器に属しているので一緒に運ばれる。
// 車体のマスにただ置いたアイテムとキャラクターは動かさない。設備は通れて移動コストも無いので、空間索引は変わらない
func ShiftVehicle(world w.World, vehicle ecs.Entity, d plane.Coord[consts.Tile]) {
	facilities := query.BodyFacilities(world, vehicle)
	g := world.Components.GridElement.Get(vehicle)
	g.Coord = g.Add(d)
	for _, f := range facilities {
		fg := world.Components.GridElement.Get(f)
		fg.Coord = fg.Add(d)
	}
}

// TurnVehicle は乗り物を query.DrivePivot の周りに向き to へ回す。車体の枠と設備と乗り物の位置を回した位置へ移し、前の向きを変える。
// 乗り物の位置は枠のマスなので、回したあとも枠のマスにある。車体のマスにただ置いたアイテムとキャラクターは動かさない
func TurnVehicle(world w.World, vehicle ecs.Entity, to plane.Coord[consts.Tile]) {
	pivot := query.DrivePivot(world, vehicle)
	from := query.VehicleFacing(world, vehicle)
	facilities := query.BodyFacilities(world, vehicle)
	for _, f := range facilities {
		fg := world.Components.GridElement.Get(f)
		fg.Coord = query.RotateAround(fg.Coord, pivot, from, to)
	}
	g := world.Components.GridElement.Get(vehicle)
	g.Coord = query.RotateAround(g.Coord, pivot, from, to)
	world.Components.Vehicle.Get(vehicle).Facing = to
}
