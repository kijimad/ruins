package lifecycle

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// driverSeatItem は車体に1つ載る運転席の設備
const driverSeatItem = "deployable_driver_seat"

// defaultCubeStorageItem はゲームを始めるときに車体へ載せておく容器の設備
const defaultCubeStorageItem = "deployable_storage"

// defaultCubeCargoItem はゲームを始めるときに容器へ入れておく貨物
const defaultCubeCargoItem = "garlic_bread"

// defaultCubeStorageOffset は容器を置く、車体の中心からの相対位置
var defaultCubeStorageOffset = consts.Coord[consts.Tile]{X: -1, Y: -1}

// SpawnCube は停めたキューブを center に生成し、運転席を車体の中心のマスに置く。キューブは車体の位置と燃料、
// モジュール、燃料タンクだけを持ち、マスを塞がず描かない。オーバーワールドの帯へ明示束縛する
func SpawnCube(world w.World, center consts.Coord[consts.Tile]) (ecs.Entity, error) {
	entitySpec, err := raw.NewPropSpec(world.Resources.RawMaster, "cube")
	if err != nil {
		return gc.InvalidEntity, err
	}
	// raw の行からは名前と説明だけを使う。置物の印、絵、通り方、見通しを持たせると、車体の中心のマスが特別になる
	entitySpec.Prop = nil
	entitySpec.SpriteRender = nil
	entitySpec.Passage = nil
	entitySpec.Visibility = nil
	entitySpec.GridElement = &gc.GridElement{Coord: center}
	entitySpec.Cube = &gc.Cube{}
	entitySpec.Deployed = &gc.Deployed{}
	entitySpec.Charge = &gc.Charge{Max: int(consts.CubeFuelCapacityBase), Current: int(consts.CubeFuelCapacityBase)}
	entitySpec.LocationOnField = &gc.LocationOnField{}
	entitySpec.StageBound = &gc.StageBound{Key: gc.NewOverworldStage()}
	entitySpec.WeightCapacity = &gc.WeightCapacity{Max: consts.Milligram(consts.CubeWeightCapacityKg * consts.MilligramPerKg)}
	// 運転席を先に作る。失敗したときに運転席の無い車体を残さない
	if _, err := spawnFacility(world, driverSeatItem, center); err != nil {
		return gc.InvalidEntity, err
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
	center := world.Components.GridElement.Get(cube).Coord
	storage, err := spawnFacility(world, defaultCubeStorageItem, center.Add(defaultCubeStorageOffset))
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

// StopDriving はキューブの運転をやめて停める。プレイヤーは運転席の上にいたままで、どこへも移さない
func StopDriving(world w.World, cube ecs.Entity) {
	EnsureMarker(world, world.Components.Deployed, cube, &gc.Deployed{})
}

// ShiftCube はキューブと車体の設備を d だけ動かす。容器の中身は容器に属しているので一緒に運ばれる。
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
