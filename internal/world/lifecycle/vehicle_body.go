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
// within が nil なら区画で絞らない。部品は rng で少なくとも1つを欠かし、残りの耐久を1から上限までばらつかせる。
// 耐久の尽きた部品は消えるので、壊れた部品は欠けたマスになる。車体が空く所が無ければ残骸を消すだけにし、ok は偽。
// 置いた部品を今のステージの絞り込みで引くので、SpawnVehicle と同じく今のステージの生成の中から呼ぶ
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
	missing := rng.IntN(len(frames))
	// 枠の行は耐久を必ず持つ。CUE の deployable.frame の条件で守る
	for i, f := range frames {
		if i == missing {
			continue
		}
		c := world.Components.Charge.Get(f)
		c.Current = 1 + rng.IntN(c.Max)
	}
	Destroy(world, []ecs.Entity{frames[missing]})
	query.InvalidateSpatialIndex(world)
	return vehicle, true, nil
}

// RemoveFrame は車体の部品 frame を外し、owner のバックパックへ耐久を持ったまま入れる。部品の上に設備が載っていれば外さない。
// 部品を外しても車体のマスは行の形で決まるので、車体は切れない
func RemoveFrame(world w.World, frame, owner ecs.Entity) error {
	if !query.IsPlacedFrame(world, frame) {
		return ErrNotFrame
	}
	if _, ok := query.FacilityAt(world, world.Components.GridElement.Get(frame).Coord); ok {
		return ErrFrameUnderFacility
	}
	ensureRemoved(world.Components.Prop, frame)
	EnsureMarker(world, world.Components.Item, frame, &gc.Item{})
	query.InvalidateSpatialIndex(world)
	return MoveToBackpack(world, frame, owner)
}

// InstallFrame は owner のバックパックの部品 item を、vehicle の車体の coord の空いたマスへ付ける。item が owner の持ち物で
// ないか、マスの部品の種類と item の種類が違うか、マスに部品か置物か落ちた物があれば付けない。物を残して付けると、
// 走り出したときに部品だけが運ばれ、物がその場に残る
func InstallFrame(world w.World, vehicle, item, owner ecs.Entity, coord plane.Coord[consts.Tile]) error {
	if !world.Components.VehicleFrame.Has(item) || !world.Components.LocationInBackpack.Has(item) ||
		world.Components.LocationInBackpack.Get(item).Owner != owner {
		return ErrNotFrame
	}
	slot, ok := query.SlotAt(world, vehicle, coord)
	if !ok || slot.Frame != world.Components.ItemSource.Get(item).ID {
		return ErrFrameKindMismatch
	}
	if !query.NewBodyView(world, vehicle).SlotMissing(coord) {
		return ErrSlotFilled
	}
	ensureRemoved(world.Components.Item, item)
	EnsureMarker(world, world.Components.Prop, item, &gc.Prop{})
	MoveMembersToField(world, []ecs.Entity{item}, coord, owner)
	query.InvalidateSpatialIndex(world)
	return nil
}

// 部品を付け外しできない理由
var (
	// ErrNotFrame は付け外しする物が部品でないことを表す
	ErrNotFrame = errors.New("not a vehicle frame")
	// ErrFrameKindMismatch は付ける部品の種類がマスの部品の種類と違うことを表す
	ErrFrameKindMismatch = errors.New("the part does not fit this slot")
	// ErrSlotFilled は部品か物のあるマスへ付けようとしたことを表す。プレイヤーに知らせる理由なので公開する
	ErrSlotFilled = errors.New("the slot is not empty")
	// ErrFrameUnderFacility は設備の載った部品を外そうとしたことを表す。プレイヤーに知らせる理由なので公開する
	ErrFrameUnderFacility = errors.New("a facility is on the part")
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
