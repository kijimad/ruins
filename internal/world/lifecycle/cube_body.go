package lifecycle

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// cubeControlsItem は車体に1つ載る操縦盤の設備
const cubeControlsItem = "deployable_cube_controls"

// defaultCubeStorageItem はゲームを始めるときに車体へ載せておく容器の設備
const defaultCubeStorageItem = "deployable_storage"

// defaultCubeCargoItem はゲームを始めるときに容器へ入れておく貨物
const defaultCubeCargoItem = "garlic_bread"

// frameItem は車体の枠
const frameItem = "cube_frame"

// aisleItem は最初の車体の前の列に敷く通路の床の設備
const aisleItem = "deployable_cube_aisle"

// defaultCubeStorageOffset は容器を置く、操縦盤からの相対位置。最初の車体の後ろの左
var defaultCubeStorageOffset = consts.Coord[consts.Tile]{X: -2, Y: 3}

// SpawnCube は停めたキューブを、操縦盤のマス seat に生成する。車体は最初の形 query.DefaultBodyShape の枠で組み、
// 操縦盤を前の列の右端に置く。キューブは位置と燃料、モジュール、燃料タンク、前の向きだけを持ち、マスを塞がず描かない。
// オーバーワールドの帯へ明示束縛する
func SpawnCube(world w.World, seat consts.Coord[consts.Tile]) (ecs.Entity, error) {
	entitySpec, err := raw.NewPropSpec(world.Resources.RawMaster, "cube")
	if err != nil {
		return gc.InvalidEntity, err
	}
	// raw の行からは名前と説明だけを使う。置物の印、絵、通り方、見通しを持たせると、車体の中心のマスが特別になる
	entitySpec.Prop = nil
	entitySpec.SpriteRender = nil
	entitySpec.Passage = nil
	entitySpec.Visibility = nil
	entitySpec.GridElement = &gc.GridElement{Coord: seat}
	entitySpec.Cube = &gc.Cube{}
	entitySpec.Deployed = &gc.Deployed{}
	entitySpec.Charge = &gc.Charge{Max: int(consts.CubeFuelCapacityBase), Current: int(consts.CubeFuelCapacityBase)}
	entitySpec.LocationOnField = &gc.LocationOnField{}
	entitySpec.StageBound = &gc.StageBound{Key: gc.NewOverworldStage()}
	entitySpec.WeightCapacity = &gc.WeightCapacity{Max: consts.Milligram(consts.CubeWeightCapacityKg * consts.MilligramPerKg)}
	// 操縦盤を最初に作る。途中で失敗しても、操縦盤の無い枠だけが残ることはない
	if _, err := spawnFacility(world, cubeControlsItem, seat); err != nil {
		return gc.InvalidEntity, err
	}
	for _, o := range query.DefaultBodyShape() {
		if _, err := spawnFacility(world, frameItem, seat.Add(o)); err != nil {
			return gc.InvalidEntity, err
		}
	}
	// 前の列は操縦盤と通路にする。荷台との違いは枠の上に置く物で出し、後で組み替えられるようにする
	for _, o := range query.DefaultBodyShape() {
		if o.Y != 0 || o == (consts.Coord[consts.Tile]{}) {
			continue
		}
		if _, err := spawnFacility(world, aisleItem, seat.Add(o)); err != nil {
			return gc.InvalidEntity, err
		}
	}
	return world.Components.AddEntity(world.ECS, &entitySpec), nil
}

// spawnFacility は設備 id を、coord のマスに置いた状態で生成する。キューブと同じくオーバーワールドの帯へ明示束縛する
func spawnFacility(world w.World, id string, coord consts.Coord[consts.Tile]) (ecs.Entity, error) {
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

// LoadDefaultCubeCargo はキューブの車体に容器の設備を置き、既定の貨物を入れる。ゲームを始めるときにだけ呼ぶ
func LoadDefaultCubeCargo(world w.World, cube ecs.Entity) error {
	seat := world.Components.GridElement.Get(cube).Coord
	storage, err := spawnFacility(world, defaultCubeStorageItem, seat.Add(defaultCubeStorageOffset))
	if err != nil {
		return err
	}
	item, err := spawnItemBase(world, defaultCubeCargoItem)
	if err != nil {
		return err
	}
	return MoveToStorage(world, item, storage)
}

// StartDriving はキューブの運転を始める。Deployed を外すだけで、設備は出したまま何も畳まない
func StartDriving(world w.World, cube ecs.Entity) {
	ensureRemoved(world.Components.Deployed, cube)
}

// StopDriving はキューブの運転をやめて停める。プレイヤーは操縦盤の上にいたままで、どこへも移さない
func StopDriving(world w.World, cube ecs.Entity) {
	EnsureMarker(world, world.Components.Deployed, cube, &gc.Deployed{})
}

// ShiftCube はキューブと車体の設備と枠を d だけ動かす。容器の中身は容器に属しているので一緒に運ばれる。
// 車体のマスにただ置いたアイテムとキャラクターは動かさない。設備は通れて移動コストも無いので、空間索引は変わらない
func ShiftCube(world w.World, cube ecs.Entity, d consts.Coord[consts.Tile]) {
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
func TurnCube(world w.World, cube ecs.Entity, to consts.Coord[consts.Tile]) {
	pivot := world.Components.GridElement.Get(cube).Coord
	from := query.CubeFacing(world, cube)
	facilities := query.BodyFacilities(world, cube)
	for _, f := range facilities {
		fg := world.Components.GridElement.Get(f)
		fg.Coord = query.RotateAround(fg.Coord, pivot, from, to)
	}
	world.Components.Cube.Get(cube).Facing = to
}
