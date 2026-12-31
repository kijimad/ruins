package lifecycle

import (
	"errors"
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

// SpawnVehicle は raw の vehicles の行 id の乗り物を、位置 at に停めて生成する。車体は行の body の枠で組む。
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
		if err := spawnFacility(world, t.Frame, at.Add(plane.Coord[consts.Tile]{X: consts.Tile(t.Dx), Y: consts.Tile(t.Dy)})); err != nil {
			return gc.InvalidEntity, err
		}
	}
	return world.Components.AddEntity(world.ECS, &spec), nil
}

// ReplaceWreck は残骸の置物 wreck を、置物のマスから探して車体が within の中に収まり空く所へ、残骸の乗り物として置き換える。
// within が nil なら区画で絞らない。枠の耐久は rng で0から上限までばらつかせ、少なくとも1つを0にする。
// 車体が空く所が無ければ残骸を消すだけにし、ok は偽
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
	frames := query.BodyFrames(world, vehicle)
	// 枠の行は耐久を必ず持つ。CUE の deployable.frame の条件で守る
	for _, f := range frames {
		c := world.Components.Charge.Get(f)
		c.Current = rng.IntN(c.Max + 1)
	}
	world.Components.Charge.Get(frames[rng.IntN(len(frames))]).Current = 0
	return vehicle, true, nil
}

// SwapFrame は車体の枠 old を、owner のバックパックにある同じ種類の枠 spare と取り替える。外すことと付けることを1回で行うので、
// 車体は切れない。old は Item に戻してバックパックへ、spare は Prop にして old のあったマスへ置く。耐久はそれぞれの実体が持ったまま移る
func SwapFrame(world w.World, old, spare, owner ecs.Entity) error {
	if !world.Components.VehicleFrame.Has(old) || !world.Components.VehicleFrame.Has(spare) {
		return ErrNotFrame
	}
	if !world.Components.Prop.Has(old) || !world.Components.LocationInBackpack.Has(spare) {
		return ErrNotFrame
	}
	if world.Components.ItemSource.Get(old).ID != world.Components.ItemSource.Get(spare).ID {
		return ErrFrameKindMismatch
	}
	coord := world.Components.GridElement.Get(old).Coord
	ensureRemoved(world.Components.Prop, old)
	EnsureMarker(world, world.Components.Item, old, &gc.Item{})
	if err := MoveToBackpack(world, old, owner); err != nil {
		return err
	}
	ensureRemoved(world.Components.Item, spare)
	EnsureMarker(world, world.Components.Prop, spare, &gc.Prop{})
	MoveMembersToField(world, []ecs.Entity{spare}, coord, owner)
	query.InvalidateSpatialIndex(world)
	return nil
}

// 枠を取り替えられない理由
var (
	// ErrNotFrame は取り替える物が、車体に置いた枠と持ち物の枠でないことを表す
	ErrNotFrame = errors.New("not a vehicle frame")
	// ErrFrameKindMismatch は取り替える2つの枠の種類が違うことを表す
	ErrFrameKindMismatch = errors.New("frames are of different kinds")
)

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
