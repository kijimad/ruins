package query

import (
	"cmp"
	"errors"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// VehicleTiles は運転できる乗り物のタイル座標を集めて返す。マクロ地図のマーカー用。
// 位置は GridElement から常に導けるので保持せず、読み取り時に集める。
func VehicleTiles(world w.World) []plane.Coord[consts.Tile] {
	var out []plane.Coord[consts.Tile]
	q := ActiveFilter2[gc.GridElement, gc.Vehicle](world).Query()
	var vehicles []ecs.Entity
	for q.Next() {
		vehicles = append(vehicles, q.Entity())
	}
	for _, v := range vehicles {
		if Drivable(world, v) {
			out = append(out, world.Components.GridElement.Get(v).Coord)
		}
	}
	return out
}

// DiscoveredChunks は探索済みタイルを含むチャンクの集合を絶対チャンク座標で返す。タイル単位の
// フォグ ExploredTiles をチャンク粒度へ畳み込み、マクロ地図のフォグにする。StageField が無ければ nil。
// 全画面の地形俯瞰図と HUD の右上地図が同じフォグを共有する。
func DiscoveredChunks(world w.World, sb *gc.SeamlessBand) map[plane.Coord[consts.Chunk]]bool {
	field := GetCurrentStageField(world)
	if field == nil {
		return nil
	}
	out := make(map[plane.Coord[consts.Chunk]]bool)
	// ChunkW は帯が有効なら正なのでゼロ除算しない。X は有界なので絶対チャンク列はタイルを幅で割るだけ。
	// Y は AbsChunkRow が帯ローカルの非負タイル行を絶対チャンク行へ移す。単一出どころを共有する
	for tile := range field.ExploredTiles {
		col := consts.Chunk(int(tile.X) / int(sb.ChunkW))
		out[plane.Coord[consts.Chunk]{X: col, Y: sb.AbsChunkRow(tile.Y)}] = true
	}
	return out
}

// PlayerBandTile はプレイヤーの帯ローカルなタイル座標を返す。プレイヤーが居なければ ok=false。
// マクロ地図のプレイヤーマーカーを置くのに使う。
func PlayerBandTile(world w.World) (plane.Coord[consts.Tile], bool) {
	player, err := GetPlayerEntity(world)
	if err != nil || !world.Components.GridElement.Has(player) {
		return plane.Coord[consts.Tile]{}, false
	}
	return world.Components.GridElement.Get(player).Coord, true
}

// GetVehicleModules は乗り物に装着したモジュールの一覧を返す。LocationInstalled で Owner を辿り、
// VehicleModule も併せて絞るので、返る実体は性能コンポーネントを必ず持つ。読み取り側の Has チェックが要らない。
// 反復中に return するとロックが残るので、対象を集めてから返す。
func GetVehicleModules(world w.World, vehicle ecs.Entity) []ecs.Entity {
	var items []ecs.Entity
	q := ecs.NewFilter2[gc.LocationInstalled, gc.VehicleModule](world.ECS).Query()
	for q.Next() {
		e := q.Entity()
		if world.Components.LocationInstalled.Get(e).Owner == vehicle {
			items = append(items, e)
		}
	}
	return items
}

// BackpackVehicleModules はプレイヤーのバックパックにある乗り物モジュールを返す。装着候補の一覧に使う。
// 反復中に return するとロックが残るので、対象を集めてから返す。
func BackpackVehicleModules(world w.World, player ecs.Entity) []ecs.Entity {
	var items []ecs.Entity
	q := ecs.NewFilter2[gc.LocationInBackpack, gc.VehicleModule](world.ECS).Query()
	for q.Next() {
		e := q.Entity()
		if world.Components.LocationInBackpack.Get(e).Owner == player {
			items = append(items, e)
		}
	}
	return items
}

// InstallableParts は owner のバックパックにある部品のうち、vehicle の車体の coord のマスへ付けられる物を、名前と耐久の
// 多い順に返す。付けられるのは、そのマスで付く場所が空いている部品
func InstallableParts(world w.World, owner, vehicle ecs.Entity, coord plane.Coord[consts.Tile]) []ecs.Entity {
	view := NewBodyView(world, vehicle)
	var out []ecs.Entity
	for _, e := range BackpackDeployables(world, owner) {
		if view.LocationFree(world, coord, world.Components.Deployable.Get(e).Location) {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b ecs.Entity) int {
		return cmp.Or(
			cmp.Compare(world.Components.ItemSource.Get(a).ID, world.Components.ItemSource.Get(b).ID),
			cmp.Compare(remainingCharge(world, b), remainingCharge(world, a)),
			cmp.Compare(a.ID(), b.ID()),
		)
	})
	return out
}

// remainingCharge は e の耐久の残りを返す。耐久を持たなければ0
func remainingCharge(world w.World, e ecs.Entity) int {
	if !world.Components.Charge.Has(e) {
		return 0
	}
	return world.Components.Charge.Get(e).Current
}

// BackpackDeployables はプレイヤーのバックパックにある、車体に付ける部品を返す。
// 反復中に return するとロックが残るので、対象を集めてから返す。
func BackpackDeployables(world w.World, player ecs.Entity) []ecs.Entity {
	var items []ecs.Entity
	q := ecs.NewFilter2[gc.LocationInBackpack, gc.Deployable](world.ECS).Query()
	for q.Next() {
		e := q.Entity()
		if world.Components.LocationInBackpack.Get(e).Owner == player {
			items = append(items, e)
		}
	}
	return items
}

// FacilityAt は指定タイルのフィールドに付いた部品を1つ返す。
// フィールドに付いている Deployable だけを対象にするので、grass など部品でない prop は撤去できない。
// LocationOnField を明示して確認し、座標だけ残った別ロケーションの実体を誤って引かない。
func FacilityAt(world w.World, coord plane.Coord[consts.Tile]) (ecs.Entity, bool) {
	for _, e := range GetEntitiesAt(world, coord.X, coord.Y) {
		if world.Components.Deployable.Has(e) && world.Components.Prop.Has(e) && world.Components.LocationOnField.Has(e) {
			return e, true
		}
	}
	return gc.InvalidEntity, false
}

// VehicleFacing は車体の前の向きを返す。向きを持たなければ北
func VehicleFacing(world w.World, vehicle ecs.Entity) plane.Coord[consts.Tile] {
	if !world.Components.Vehicle.Has(vehicle) {
		return plane.Coord[consts.Tile]{Y: -1}
	}
	f := world.Components.Vehicle.Get(vehicle).Facing
	if f == (plane.Coord[consts.Tile]{}) {
		return plane.Coord[consts.Tile]{Y: -1}
	}
	return f
}

// RotateAround は p を pivot の周りに、向き from から向き to へ回した位置を返す。向きは東西南北のどれか
func RotateAround(p, pivot, from, to plane.Coord[consts.Tile]) plane.Coord[consts.Tile] {
	d := p.Sub(pivot)
	switch to {
	case from:
	case plane.Coord[consts.Tile]{X: -from.Y, Y: from.X}:
		d = plane.Coord[consts.Tile]{X: -d.Y, Y: d.X}
	case plane.Coord[consts.Tile]{X: from.Y, Y: -from.X}:
		d = plane.Coord[consts.Tile]{X: d.Y, Y: -d.X}
	default:
		d = plane.Coord[consts.Tile]{X: -d.X, Y: -d.Y}
	}
	return pivot.Add(d)
}

// VehicleFuelCapacity は raw の行の燃料タンクの容量に、装着中モジュールの FuelCapacityBonus を足した容量を返す。
// 燃料タンクを持たない乗り物なら ok は偽
func VehicleFuelCapacity(world w.World, vehicle ecs.Entity) (consts.Heat, bool) {
	if !world.Components.VehicleSource.Has(vehicle) {
		return 0, false
	}
	base, ok := raw.FindVehicleEnergyMax(world.Resources.RawMaster, world.Components.VehicleSource.Get(vehicle).ID)
	if !ok {
		return 0, false
	}
	c := consts.Heat(base)
	for _, m := range GetVehicleModules(world, vehicle) {
		c += world.Components.VehicleModule.Get(m).FuelCapacityBonus
	}
	return c, true
}

// VehicleWeight は乗り物が運ぶ物の総重量を返す。燃料タンクの中身、車体の設備とその収納の中身、装着モジュールを合算する
func VehicleWeight(world w.World, vehicle ecs.Entity) consts.Milligram {
	var total consts.Milligram
	for _, item := range GetStorageItems(world, vehicle) {
		total += GetEntityWeight(world, item)
	}
	for _, f := range BodyFacilities(world, vehicle) {
		total += GetEntityWeight(world, f)
		for _, item := range GetStorageItems(world, f) {
			total += GetEntityWeight(world, item)
		}
	}
	for _, item := range GetVehicleModules(world, vehicle) {
		total += GetEntityWeight(world, item)
	}
	return total
}

// DriveFuelCost は総重量から1歩運転するのに要する燃料ポイントを返す。空でも基準量がかかり、総重量に比例して増える
func DriveFuelCost(total consts.Milligram) consts.Heat {
	kg := int(total / consts.MilligramPerKg)
	return consts.Heat(consts.DriveFuelBase + kg/consts.DriveFuelKgPerPoint)
}

// VehiclesOnStage は現ステージの乗り物を集めて返す。集めてから使うので、呼び手はクエリの反復の外で構造を変えられる
func VehiclesOnStage(world w.World) []ecs.Entity {
	var out []ecs.Entity
	q := ActiveFilter2[gc.Vehicle, gc.GridElement](world).Query()
	for q.Next() {
		out = append(out, q.Entity())
	}
	return out
}

// VehicleFuelTotal は乗り物にためた熱量を返す。乗り物でなければ0。
func VehicleFuelTotal(world w.World, vehicle ecs.Entity) consts.Heat {
	if !world.Components.Vehicle.Has(vehicle) || !world.Components.EnergyStore.Has(vehicle) {
		return 0
	}
	return consts.Heat(world.Components.EnergyStore.Get(vehicle).Amount)
}

// ActiveVehicle は現ステージで、プレイヤーにとっての今の乗り物を返す。運転している乗り物があればそれを、無ければ
// プレイヤーに一番近い運転できる乗り物を返す。クエリの順は運転の付け外しでアーキタイプが変わると入れ替わるので、順には頼らない。
// プレイヤーがいなければ見つけた最初の運転できる乗り物を返す。ダンジョンなど乗り物のいないステージでは false
func ActiveVehicle(world w.World) (ecs.Entity, bool) {
	if vehicle, ok := DrivenVehicle(world); ok {
		return vehicle, true
	}
	var drivable []ecs.Entity
	q := ActiveFilter2[gc.Vehicle, gc.GridElement](world).Query()
	var vehicles []ecs.Entity
	for q.Next() {
		vehicles = append(vehicles, q.Entity())
	}
	for _, v := range vehicles {
		if Drivable(world, v) {
			drivable = append(drivable, v)
		}
	}
	if len(drivable) == 0 {
		return gc.InvalidEntity, false
	}
	player, err := GetPlayerEntity(world)
	if err != nil || !world.Components.GridElement.Has(player) {
		return drivable[0], true
	}
	from := world.Components.GridElement.Get(player).Coord
	best, bestDist := gc.InvalidEntity, 0
	for _, v := range drivable {
		d := plane.Chebyshev(from, world.Components.GridElement.Get(v).Coord)
		if best == gc.InvalidEntity || d < bestDist {
			best, bestDist = v, d
		}
	}
	return best, true
}

// DrivenVehicle は現ステージで運転している乗り物を返す。運転している乗り物は Deployed を持たない
func DrivenVehicle(world w.World) (ecs.Entity, bool) {
	q := ActiveFilter2[gc.Vehicle, gc.GridElement](world).Without(ecs.C[gc.Deployed]()).Query()
	if !q.Next() {
		return gc.InvalidEntity, false
	}
	vehicle := q.Entity()
	q.Close()
	return vehicle, true
}

// 乗り物のメニューを開くことと運転を始めることを弾く理由
var (
	// ErrVehicleDriving は乗り物を運転している間にメニューを開こうとしたか、運転を始め直そうとしたことを表す
	ErrVehicleDriving = errors.New("vehicle is being driven")
	// ErrNotOnVehicleBody は車体のマスに立たずにメニューを開くか運転を始めようとしたことを表す
	ErrNotOnVehicleBody = errors.New("not on the vehicle body")
	// ErrAnotherVehicleDriven はほかの乗り物を運転している間に運転を始めようとしたことを表す
	ErrAnotherVehicleDriven = errors.New("another vehicle is being driven")
)

// CanOpenVehicleMenu は coord に立つ者が vehicle のメニューを開けるかを返す。開けなければ理由を返す。
// 開けるのは停めた乗り物の車体のマスに立つときだけ。この乗り物を運転している間に部品を動かさない。
// ほかの乗り物を運転している間も開ける。車体どうしは重ならないので、運転する者が停めた車体のマスに立つことは無い
func CanOpenVehicleMenu(world w.World, vehicle ecs.Entity, coord plane.Coord[consts.Tile]) error {
	if !world.Components.Deployed.Has(vehicle) {
		return ErrVehicleDriving
	}
	if !InVehicleBody(world, vehicle, coord) {
		return ErrNotOnVehicleBody
	}
	return nil
}

// CanStartDriving は coord に立つ者が vehicle の運転を始められるかを返す。始められなければ理由を返す。
// 車体のどのマスからでも始められる。運転している乗り物では運転する者が車体の上にいて、運転するのは1台だけ、という決まりを守る
func CanStartDriving(world w.World, vehicle ecs.Entity, coord plane.Coord[consts.Tile]) error {
	if !world.Components.Deployed.Has(vehicle) {
		return ErrVehicleDriving
	}
	if _, driven := DrivenVehicle(world); driven {
		return ErrAnotherVehicleDriven
	}
	if !InVehicleBody(world, vehicle, coord) {
		return ErrNotOnVehicleBody
	}
	return nil
}

// PlayerOnVehicleBody はプレイヤーが vehicle の車体のマスにいるかを返す。運転している乗り物ではこれが真であることを
// 決まりとし、運転の1歩はプレイヤーを車体と同じだけ動かす
func PlayerOnVehicleBody(world w.World, vehicle ecs.Entity) bool {
	player, err := GetPlayerEntity(world)
	if err != nil || !world.Components.GridElement.Has(player) {
		return false
	}
	return InVehicleBody(world, vehicle, world.Components.GridElement.Get(player).Coord)
}

// OnAnyVehicleBody は coord が現ステージのどれかの乗り物の車体のマスかを返す
func OnAnyVehicleBody(world w.World, coord plane.Coord[consts.Tile]) bool {
	for _, body := range BodySets(world, VehiclesOnStage(world)) {
		if body[coord] {
			return true
		}
	}
	return false
}

// DrivePivot は vehicle が向き直るときの軸のマスを返す。運転する者が車体の上にいればその立つマス、いなければ乗り物の位置にする。
// 運転する者が軸に立つので、向き直っても運転する者は動かない
func DrivePivot(world w.World, vehicle ecs.Entity) plane.Coord[consts.Tile] {
	if !world.Components.Deployed.Has(vehicle) && PlayerOnVehicleBody(world, vehicle) {
		player, _ := GetPlayerEntity(world)
		return world.Components.GridElement.Get(player).Coord
	}
	return world.Components.GridElement.Get(vehicle).Coord
}
