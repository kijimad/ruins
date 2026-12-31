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

// ReplaceWreck は残骸の置物 wreck を、置物のマスから探して車体が within の中に収まり空く所へ、残骸の乗り物として置き換える。
// within が nil なら区画で絞らない。運転に要る働きを持つ部品を rng で少なくとも1つ欠かし、ほかの部品も wreckLossChance で欠かす。
// 残る部品の耐久は1から上限までばらつかせる。耐久の尽きた部品は消えるので、壊れた部品は欠けた部品として表れる。
// 車体が空く所が無ければ残骸を消すだけにし、ok は偽。置いた部品を今のステージの絞り込みで引くので、SpawnVehicle と同じく
// 今のステージの生成の中から呼ぶ
func ReplaceWreck(world w.World, wreck ecs.Entity, within query.TileSet, rng *rand.Rand) (ecs.Entity, bool, error) {
	id := world.Components.Wreck.Get(wreck).Vehicle
	row, err := raw.GetVehicle(world.Resources.RawMaster, id)
	if err != nil {
		return gc.InvalidEntity, false, err
	}
	from := world.Components.GridElement.Get(wreck).Coord
	at, found := query.FindBodySpaceWithin(world, wreck, from, raw.VehicleBodyShape(row), query.BodySpawnReach, within)
	vehicle := gc.InvalidEntity
	if found {
		if vehicle, err = SpawnVehicle(world, id, at); err != nil {
			return gc.InvalidEntity, false, err
		}
	}
	Destroy(world, []ecs.Entity{wreck})
	query.InvalidateSpatialIndex(world)
	if !found {
		return gc.InvalidEntity, false, nil
	}
	parts := query.BodyFacilities(world, vehicle)
	query.SortParts(world, parts)
	required := map[rawschema.PartRoleId]bool{}
	for _, d := range raw.PtrSlice(row.Drive) {
		required[d.Role] = true
	}
	var needed []int
	for i, p := range parts {
		for _, r := range world.Components.Deployable.Get(p).Provides {
			if required[r] {
				needed = append(needed, i)
				break
			}
		}
	}
	lost := map[int]bool{}
	if len(needed) > 0 {
		lost[needed[rng.IntN(len(needed))]] = true
	}
	var drop []ecs.Entity
	for i, p := range parts {
		if lost[i] || rng.Float64() < wreckLossChance {
			drop = append(drop, p)
			continue
		}
		if world.Components.Charge.Has(p) {
			c := world.Components.Charge.Get(p)
			c.Current = 1 + rng.IntN(c.Max)
		}
	}
	Destroy(world, drop)
	query.InvalidateSpatialIndex(world)
	return vehicle, true, nil
}

// wreckLossChance は残骸で、運転に要るかによらず部品が欠ける見込み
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
