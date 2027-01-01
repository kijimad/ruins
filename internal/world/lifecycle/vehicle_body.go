package lifecycle

import (
	"math/rand/v2"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// SpawnVehicle は raw の vehicles の行 id の乗り物を、位置 at に停めて生成する。車体のマスには行の body の parts を付ける。
// 今のステージへ明示束縛する。stage.SwapTo の未訪問の分岐の生成の中では CurrentStage がまだ前のステージなので、そこからは呼ばない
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
	spec.StageBound = &gc.StageBound{Key: query.GetDungeon(world).CurrentStage}
	for _, t := range row.Body {
		for _, part := range raw.PtrSlice(t.Parts) {
			if err := spawnFacility(world, part, at.Add(plane.Coord[consts.Tile]{X: consts.Tile(t.Dx), Y: consts.Tile(t.Dy)})); err != nil {
				return gc.InvalidEntity, err
			}
		}
	}
	return world.Components.AddEntity(world.ECS, &spec), nil
}

// PlaceWreck は行 id の乗り物を、from から探して車体が within の中に収まり空く所へ、走れない残骸として置く。within が nil なら絞らない。
// 空く所が無ければ ok は偽。置いた部品を今のステージの絞り込みで引くので、今のステージの生成の中から呼ぶ
func PlaceWreck(world w.World, id rawschema.VehicleId, from plane.Coord[consts.Tile], within query.TileSet, rng *rand.Rand) (ecs.Entity, bool, error) {
	row, err := raw.GetVehicle(world.Resources.RawMaster, id)
	if err != nil {
		return gc.InvalidEntity, false, err
	}
	at, found := query.FindBodySpaceWithin(world, gc.InvalidEntity, from, raw.VehicleBodyShape(row), query.BodySpawnReach, within)
	if !found {
		return gc.InvalidEntity, false, nil
	}
	vehicle, err := SpawnVehicle(world, id, at)
	if err != nil {
		return gc.InvalidEntity, false, err
	}
	parts := query.BodyFacilities(world, vehicle)
	query.SortParts(world, parts)
	var kept []ecs.Entity
	var drop []ecs.Entity
	for _, p := range parts {
		if rng.Float64() < wreckLossChance {
			drop = append(drop, p)
			continue
		}
		kept = append(kept, p)
	}
	Destroy(world, drop)
	// 部品が尽きれば重さに見合う値は無いので、このループは終わる
	for len(kept) > 0 && query.Drivable(world, vehicle) {
		i := rng.IntN(len(kept))
		Destroy(world, []ecs.Entity{kept[i]})
		kept = append(kept[:i], kept[i+1:]...)
	}
	for _, p := range kept {
		if world.Components.Charge.Has(p) {
			c := world.Components.Charge.Get(p)
			c.Current = 1 + rng.IntN(c.Max)
		}
	}
	query.InvalidateSpatialIndex(world)
	return vehicle, true, nil
}

// wreckLossChance は残骸で部品が欠ける見込み
const wreckLossChance = 0.25

// spawnFacility は設備 id を、coord のマスに置いた状態で生成する。乗り物と同じく今のステージへ明示束縛する
func spawnFacility(world w.World, id rawschema.ItemId, coord plane.Coord[consts.Tile]) error {
	item, err := spawnItemBase(world, id)
	if err != nil {
		return err
	}
	ensureRemoved(world.Components.Item, item)
	EnsureMarker(world, world.Components.Prop, item, &gc.Prop{})
	MoveToField(world, item, nil)
	world.Components.GridElement.Add(item, &gc.GridElement{Coord: coord})
	world.Components.StageBound.Add(item, &gc.StageBound{Key: query.GetDungeon(world).CurrentStage})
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

// ShiftVehicle は乗り物と車体の部品を d だけ動かす。容器の中身は容器に属しているので一緒に運ばれる。
// 車体のマスにただ置いたアイテムとキャラクターは動かさない。部品は通れて移動コストも無いので、空間索引は変わらない
func ShiftVehicle(world w.World, vehicle ecs.Entity, d plane.Coord[consts.Tile]) {
	facilities := query.BodyFacilities(world, vehicle)
	g := world.Components.GridElement.Get(vehicle)
	g.Coord = g.Add(d)
	for _, f := range facilities {
		fg := world.Components.GridElement.Get(f)
		fg.Coord = fg.Add(d)
	}
}

// TurnVehicle は乗り物を query.DrivePivot の周りに向き to へ回す。車体の部品と乗り物の位置を回した位置へ移し、前の向きを変える。
// 車体のマスは位置と前の向きから導くので、部品と一緒に回る。車体のマスにただ置いたアイテムとキャラクターは動かさない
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
