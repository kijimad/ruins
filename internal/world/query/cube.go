package query

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/geometry"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// CubeTiles はキューブのタイル座標を集めて返す。マクロ地図のマーカー用。
// 位置は GridElement から常に導けるので保持せず、読み取り時に集める。
func CubeTiles(world w.World) []consts.Coord[consts.Tile] {
	var out []consts.Coord[consts.Tile]
	q := ActiveFilter2[gc.GridElement, gc.Cube](world).Query()
	for q.Next() {
		out = append(out, world.Components.GridElement.Get(q.Entity()).Coord)
	}
	return out
}

// DiscoveredChunks は探索済みタイルを含むチャンクの集合を絶対チャンク座標で返す。タイル単位の
// フォグ ExploredTiles をチャンク粒度へ畳み込み、マクロ地図のフォグにする。StageField が無ければ nil。
// 全画面の地形俯瞰図と HUD の右上地図が同じフォグを共有する。
func DiscoveredChunks(world w.World, sb *gc.SeamlessBand) map[consts.Coord[consts.Chunk]]bool {
	field := GetCurrentStageField(world)
	if field == nil {
		return nil
	}
	out := make(map[consts.Coord[consts.Chunk]]bool)
	// ChunkW は帯が有効なら正なのでゼロ除算しない。X は有界なので絶対チャンク列はタイルを幅で割るだけ。
	// Y は AbsChunkRow が帯ローカルの非負タイル行を絶対チャンク行へ移す。単一出どころを共有する
	for tile := range field.ExploredTiles {
		col := consts.Chunk(int(tile.X) / int(sb.ChunkW))
		out[consts.Coord[consts.Chunk]{X: col, Y: sb.AbsChunkRow(tile.Y)}] = true
	}
	return out
}

// PlayerBandTile はプレイヤーの帯ローカルなタイル座標を返す。プレイヤーが居なければ ok=false。
// マクロ地図のプレイヤーマーカーを置くのに使う。
func PlayerBandTile(world w.World) (consts.Coord[consts.Tile], bool) {
	player, err := GetPlayerEntity(world)
	if err != nil || !world.Components.GridElement.Has(player) {
		return consts.Coord[consts.Tile]{}, false
	}
	return world.Components.GridElement.Get(player).Coord, true
}

// GetCubeModules はキューブに装着したモジュールの一覧を返す。LocationInstalled で Owner を辿り、
// CubeModule も併せて絞るので、返る実体は性能コンポーネントを必ず持つ。読み取り側の Has チェックが要らない。
// 反復中に return するとロックが残るので、対象を集めてから返す。
func GetCubeModules(world w.World, cube ecs.Entity) []ecs.Entity {
	var items []ecs.Entity
	q := ecs.NewFilter2[gc.LocationInstalled, gc.CubeModule](world.ECS).Query()
	for q.Next() {
		e := q.Entity()
		if world.Components.LocationInstalled.Get(e).Owner == cube {
			items = append(items, e)
		}
	}
	return items
}

// BackpackCubeModules はプレイヤーのバックパックにあるキューブモジュールを返す。装着候補の一覧に使う。
// 反復中に return するとロックが残るので、対象を集めてから返す。
func BackpackCubeModules(world w.World, player ecs.Entity) []ecs.Entity {
	var items []ecs.Entity
	q := ecs.NewFilter2[gc.LocationInBackpack, gc.CubeModule](world.ECS).Query()
	for q.Next() {
		e := q.Entity()
		if world.Components.LocationInBackpack.Get(e).Owner == player {
			items = append(items, e)
		}
	}
	return items
}

// BackpackFrames はプレイヤーのバックパックにある車体の枠を返す。
// 反復中に return するとロックが残るので、対象を集めてから返す。
func BackpackFrames(world w.World, player ecs.Entity) []ecs.Entity {
	var items []ecs.Entity
	q := ecs.NewFilter2[gc.LocationInBackpack, gc.CubeFrame](world.ECS).Query()
	for q.Next() {
		e := q.Entity()
		if world.Components.LocationInBackpack.Get(e).Owner == player {
			items = append(items, e)
		}
	}
	return items
}

// BackpackDeployables はプレイヤーのバックパックにある装着アイテムを返す。車体の枠は除く。
// 反復中に return するとロックが残るので、対象を集めてから返す。
func BackpackDeployables(world w.World, player ecs.Entity) []ecs.Entity {
	var items []ecs.Entity
	q := ecs.NewFilter2[gc.LocationInBackpack, gc.Deployable](world.ECS).Without(ecs.C[gc.CubeFrame]()).Query()
	for q.Next() {
		e := q.Entity()
		if world.Components.LocationInBackpack.Get(e).Owner == player {
			items = append(items, e)
		}
	}
	return items
}

// FacilityAt は指定タイルのフィールドにある装着設備を返す。車体の枠は設備に数えない。
// フィールドに装着されている Deployable だけを対象にするので、grass など装着でない prop は撤去できない。
// LocationOnField を明示して確認し、座標だけ残った別ロケーションの実体を誤って引かない。
func FacilityAt(world w.World, coord consts.Coord[consts.Tile]) (ecs.Entity, bool) {
	for _, e := range GetEntitiesAt(world, coord.X, coord.Y) {
		if world.Components.CubeFrame.Has(e) {
			continue
		}
		if world.Components.Deployable.Has(e) && world.Components.Prop.Has(e) && world.Components.LocationOnField.Has(e) {
			return e, true
		}
	}
	return gc.InvalidEntity, false
}

// CubeFacing は車体の前の向きを返す。向きを持たなければ北
func CubeFacing(world w.World, cube ecs.Entity) consts.Coord[consts.Tile] {
	if !world.Components.Cube.Has(cube) {
		return consts.Coord[consts.Tile]{Y: -1}
	}
	f := world.Components.Cube.Get(cube).Facing
	if f == (consts.Coord[consts.Tile]{}) {
		return consts.Coord[consts.Tile]{Y: -1}
	}
	return f
}

// RotateAround は p を pivot の周りに、向き from から向き to へ回した位置を返す。向きは東西南北のどれか
func RotateAround(p, pivot, from, to consts.Coord[consts.Tile]) consts.Coord[consts.Tile] {
	d := p.Sub(pivot)
	switch to {
	case from:
	case consts.Coord[consts.Tile]{X: -from.Y, Y: from.X}:
		d = consts.Coord[consts.Tile]{X: -d.Y, Y: d.X}
	case consts.Coord[consts.Tile]{X: from.Y, Y: -from.X}:
		d = consts.Coord[consts.Tile]{X: d.Y, Y: -d.X}
	default:
		d = consts.Coord[consts.Tile]{X: -d.X, Y: -d.Y}
	}
	return pivot.Add(d)
}

// CubeFuelCapacity は基準容量に装着中モジュールの FuelCapacityBonus を足した燃料タンクの容量を返す。
func CubeFuelCapacity(world w.World, cube ecs.Entity) consts.Heat {
	c := consts.CubeFuelCapacityBase
	for _, m := range GetCubeModules(world, cube) {
		c += world.Components.CubeModule.Get(m).FuelCapacityBonus
	}
	return c
}

// CubeWeight はキューブが運ぶ物の総重量を返す。燃料タンクの中身、車体の設備とその収納の中身、装着モジュールを合算する
func CubeWeight(world w.World, cube ecs.Entity) consts.Milligram {
	var total consts.Milligram
	for _, item := range GetStorageItems(world, cube) {
		total += GetEntityWeight(world, item)
	}
	for _, f := range BodyFacilities(world, cube) {
		total += GetEntityWeight(world, f)
		for _, item := range GetStorageItems(world, f) {
			total += GetEntityWeight(world, item)
		}
	}
	for _, item := range GetCubeModules(world, cube) {
		total += GetEntityWeight(world, item)
	}
	return total
}

// DriveFuelCost は総重量から1歩運転するのに要する燃料ポイントを返す。空でも基準量がかかり、総重量に比例して増える
func DriveFuelCost(total consts.Milligram) consts.Heat {
	kg := int(total / consts.MilligramPerKg)
	return consts.Heat(consts.DriveFuelBase + kg/consts.DriveFuelKgPerPoint)
}

// CubesOnStage は現ステージのキューブを集めて返す。集めてから使うので、呼び手はクエリの反復の外で構造を変えられる
func CubesOnStage(world w.World) []ecs.Entity {
	var out []ecs.Entity
	q := ActiveFilter2[gc.Cube, gc.GridElement](world).Query()
	for q.Next() {
		out = append(out, q.Entity())
	}
	return out
}

// CubeFuelTotal はキューブにためた熱量を返す。キューブでなければ0。
func CubeFuelTotal(world w.World, cube ecs.Entity) consts.Heat {
	if !world.Components.Cube.Has(cube) || !world.Components.EnergyStore.Has(cube) {
		return 0
	}
	return consts.Heat(world.Components.EnergyStore.Get(cube).Amount)
}

// ActiveCube は現ステージで、プレイヤーにとっての今のキューブを返す。運転しているキューブがあればそれを、無ければ
// プレイヤーに一番近いキューブを返す。クエリの順は運転の付け外しでアーキタイプが変わると入れ替わるので、順には頼らない。
// プレイヤーがいなければ見つけた最初のキューブを返す。ダンジョンなどキューブのいないステージでは false
func ActiveCube(world w.World) (ecs.Entity, bool) {
	if cube, ok := DrivenCube(world); ok {
		return cube, true
	}
	player, err := GetPlayerEntity(world)
	if err != nil || !world.Components.GridElement.Has(player) {
		q := ActiveFilter2[gc.Cube, gc.GridElement](world).Query()
		defer q.Close()
		if !q.Next() {
			return gc.InvalidEntity, false
		}
		return q.Entity(), true
	}
	from := world.Components.GridElement.Get(player).Coord
	best, bestDist := gc.InvalidEntity, 0
	q := ActiveFilter2[gc.Cube, gc.GridElement](world).Query()
	for q.Next() {
		_, g := q.Get()
		d := geometry.ChebyshevDistance(from, g.Coord)
		if best == gc.InvalidEntity || d < bestDist {
			best, bestDist = q.Entity(), d
		}
	}
	return best, best != gc.InvalidEntity
}

// HasParkedCube は現ステージに停めたキューブがあるかを返す
func HasParkedCube(world w.World) bool {
	q := ActiveFilter2[gc.Cube, gc.Deployed](world).Query()
	if !q.Next() {
		return false
	}
	q.Close()
	return true
}

// DrivenCube は現ステージで運転しているキューブを返す。運転しているキューブは Deployed を持たない
func DrivenCube(world w.World) (ecs.Entity, bool) {
	q := ActiveFilter2[gc.Cube, gc.GridElement](world).Without(ecs.C[gc.Deployed]()).Query()
	if !q.Next() {
		return gc.InvalidEntity, false
	}
	cube := q.Entity()
	q.Close()
	return cube, true
}

// CubeHoldsBand は帯をずらさずに止めるかを返す。停めたキューブがあり、運転しているキューブが無いときに止める。
// 運転している間はプレイヤーの位置でずれ、置いていった停めたキューブは南端で失われうる
func CubeHoldsBand(world w.World) bool {
	_, driven := DrivenCube(world)
	return HasParkedCube(world) && !driven
}

// BlockedWhileDriving は運転している間に target を使えないかを返す。運転している間は、運転しているキューブの操縦盤のほかは、
// キューブも、どこに置いた設備も使わない。隣に停めた別のキューブの操縦盤も、そこから設備を変えられるので使わせない
func BlockedWhileDriving(world w.World, target ecs.Entity) bool {
	driven, driving := DrivenCube(world)
	if !driving {
		return false
	}
	if world.Components.Cube.Has(target) {
		return true
	}
	if !world.Components.Deployable.Has(target) || !world.Components.Prop.Has(target) {
		return false
	}
	seat, ok := CubeControlsOf(world, driven)
	return !ok || seat != target
}

// CubeControlsOf は cube の操縦盤を返す。操縦盤は1台に1つで、車体の範囲にある。無ければ ok=false
func CubeControlsOf(world w.World, cube ecs.Entity) (ecs.Entity, bool) {
	for _, f := range BodyFacilities(world, cube) {
		if world.Components.CubeControls.Has(f) {
			return f, true
		}
	}
	return gc.InvalidEntity, false
}

// PlayerOnCubeControls はプレイヤーが cube の操縦盤の上にいるかを返す。運転しているキューブではこれが真であることを
// 決まりとし、運転の1歩はプレイヤーを車体と同じだけ動かす
func PlayerOnCubeControls(world w.World, cube ecs.Entity) bool {
	player, err := GetPlayerEntity(world)
	if err != nil {
		return false
	}
	seat, ok := CubeControlsOf(world, cube)
	return ok && world.Components.GridElement.Get(seat).Coord == world.Components.GridElement.Get(player).Coord
}
