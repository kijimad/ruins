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

// BackpackDeployables はプレイヤーのバックパックにある装着アイテムを返す。設備画面の装着候補に使う。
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

// FacilityAt は指定タイルのフィールドにある装着設備を返す。設備画面で撤去対象を引くのに使う。
// フィールドに装着されている Deployable だけを対象にするので、grass など装着でない prop は撤去できない。
// LocationOnField を明示して確認し、座標だけ残った別ロケーションの実体を誤って引かない。
func FacilityAt(world w.World, coord consts.Coord[consts.Tile]) (ecs.Entity, bool) {
	for _, e := range GetEntitiesAt(world, coord.X, coord.Y) {
		if world.Components.Deployable.Has(e) && world.Components.Prop.Has(e) && world.Components.LocationOnField.Has(e) {
			return e, true
		}
	}
	return gc.InvalidEntity, false
}

// CubeBodyRange は車体の半径を返す。基準 consts.CubeBodyBaseRange に、装着した各モジュールの RangeBonus を足す。
// 範囲は保持せず読み取り時に導く
func CubeBodyRange(world w.World, cube ecs.Entity) consts.Tile {
	r := consts.CubeBodyBaseRange
	for _, m := range GetCubeModules(world, cube) {
		r += world.Components.CubeModule.Get(m).RangeBonus
	}
	return r
}

// InCubeBody は coord が cube の車体の範囲にあるかを返す
func InCubeBody(world w.World, cube ecs.Entity, coord consts.Coord[consts.Tile]) bool {
	return inSquare(coord, world.Components.GridElement.Get(cube).Coord, CubeBodyRange(world, cube))
}

// inSquare は coord が center から半径 r の正方形にあるかを返す
func inSquare(coord, center consts.Coord[consts.Tile], r consts.Tile) bool {
	return geometry.WithinRect(coord, center, consts.Coord[consts.Tile]{X: r, Y: r})
}

// BodyFacilities は cube の車体の範囲のマスにある設備を返す。運転席も含む。持ち主の印は持たず、位置から導く。
// 位置を持たなければ空を返す
func BodyFacilities(world w.World, cube ecs.Entity) []ecs.Entity {
	if !world.Components.GridElement.Has(cube) {
		return nil
	}
	center := world.Components.GridElement.Get(cube).Coord
	r := CubeBodyRange(world, cube)
	var out []ecs.Entity
	// 置いた設備は Prop になる。設備のアイテムを床に落としただけの物は Item のままで、車体と一緒に運ばない
	q := ActiveFilter4[gc.Deployable, gc.Prop, gc.LocationOnField, gc.GridElement](world).Query()
	for q.Next() {
		_, _, _, g := q.Get()
		if inSquare(g.Coord, center, r) {
			out = append(out, q.Entity())
		}
	}
	return out
}

// BodySpaceFree は、中心 center、半径 r の車体を dir へ1歩動かせるかを返す。dir がゼロなら center に置けるかになる。
// 車体の各マスに、キャラクターの1歩と同じ判定 CanMoveTo を当てる。プレイヤーは車体の上に立てて、運転すれば車体と一緒に
// 動くので、塞ぐ物として見ない。self 以外のキューブの車体に入るなら偽にする。車体の設備は通れる置物なので、移動の法則
// だけでは車体どうしが重なり、走り出したキューブが他のキューブの設備を持っていってしまう
func BodySpaceFree(world w.World, self ecs.Entity, center consts.Coord[consts.Tile], r consts.Tile, dir consts.Coord[consts.Tile]) bool {
	player, _ := GetPlayerEntity(world)
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			from := center.Add(consts.Coord[consts.Tile]{X: dx, Y: dy})
			if !CanMoveTo(world, from.Add(dir), from, player) {
				return false
			}
		}
	}
	return !overlapsOtherBody(world, self, center.Add(dir), r)
}

// overlapsOtherBody は、中心 center、半径 r の車体が self 以外のキューブの車体と重なるかを返す
func overlapsOtherBody(world w.World, self ecs.Entity, center consts.Coord[consts.Tile], r consts.Tile) bool {
	q := ActiveFilter2[gc.Cube, gc.GridElement](world).Query()
	defer q.Close()
	for q.Next() {
		if q.Entity() == self {
			continue
		}
		_, g := q.Get()
		other := CubeBodyRange(world, q.Entity())
		if absTile(g.X-center.X) <= r+other && absTile(g.Y-center.Y) <= r+other {
			return true
		}
	}
	return false
}

func absTile(v consts.Tile) consts.Tile {
	if v < 0 {
		return -v
	}
	return v
}

// FindBodySpace は near から外側の輪へ順に、半径 r の車体を置ける中心を探す。置ける場所は BodySpaceFree が通り、
// 車体のマスに置物も落ちている物も無い場所とする。走るときと違い、新しく置くときに物と重ねると、設備と物が同じマスに
// 重なる。self は置き直すキューブで、重なりの判定から外し、その設備も物として数えない。新しく置くなら
// gc.InvalidEntity を渡す。maxDist の輪まで探して無ければ ok=false
func FindBodySpace(world w.World, self ecs.Entity, near consts.Coord[consts.Tile], r, maxDist consts.Tile) (consts.Coord[consts.Tile], bool) {
	own := map[ecs.Entity]bool{}
	if world.ECS.Alive(self) {
		for _, f := range BodyFacilities(world, self) {
			own[f] = true
		}
	}
	occupied := map[consts.Coord[consts.Tile]]bool{}
	q := ActiveFilter2[gc.LocationOnField, gc.GridElement](world).Query()
	for q.Next() {
		e := q.Entity()
		if own[e] || (!world.Components.Prop.Has(e) && !world.Components.Item.Has(e)) {
			continue
		}
		occupied[world.Components.GridElement.Get(e).Coord] = true
	}
	empty := func(c consts.Coord[consts.Tile]) bool {
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if occupied[c.Add(consts.Coord[consts.Tile]{X: dx, Y: dy})] {
					return false
				}
			}
		}
		return true
	}
	for d := consts.Tile(0); d <= maxDist; d++ {
		for dy := -d; dy <= d; dy++ {
			for dx := -d; dx <= d; dx++ {
				if d > 0 && dx > -d && dx < d && dy > -d && dy < d {
					continue
				}
				c := near.Add(consts.Coord[consts.Tile]{X: dx, Y: dy})
				if empty(c) && BodySpaceFree(world, self, c, r, consts.Coord[consts.Tile]{}) {
					return c, true
				}
			}
		}
	}
	return consts.Coord[consts.Tile]{}, false
}

// CubeFuelCapacity は基準容量に装着中モジュールの FuelCapacityBonus を足した燃料タンクの容量を返す。
func CubeFuelCapacity(world w.World, cube ecs.Entity) consts.Heat {
	c := consts.CubeFuelCapacityBase
	for _, m := range GetCubeModules(world, cube) {
		c += world.Components.CubeModule.Get(m).FuelCapacityBonus
	}
	return c
}

// CubeWeight はキューブが運ぶ物の総重量を返す。運転1歩の燃料の算出に使う。燃料タンクの中身、車体の設備と
// その収納の中身、装着モジュールを合算する。値は保持せず読み取り時に導く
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

// DriveFuelCost は総重量から1歩運転するのに要する燃料ポイントを返す。空でも基準量がかかり、
// 総重量に比例して増える。重いほど燃費が悪化する
func DriveFuelCost(total consts.Milligram) consts.Heat {
	kg := int(total / consts.MilligramPerKg)
	return consts.Heat(consts.DriveFuelBase + consts.DriveFuelPerKg*kg)
}

// CubeFuelTotal はキューブに貯めた燃料ポイントを返す。キューブでなければ0。
func CubeFuelTotal(world w.World, cube ecs.Entity) consts.Heat {
	if !world.Components.Cube.Has(cube) {
		return 0
	}
	return consts.Heat(world.Components.Charge.Get(cube).Current)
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

// FacilityCube は設備 facility を載せたキューブを返す。車体の範囲に設備のマスが入るキューブで、車体どうしは重ならない
// ので1台に決まる。無ければ ok=false
func FacilityCube(world w.World, facility ecs.Entity) (ecs.Entity, bool) {
	if !world.Components.GridElement.Has(facility) {
		return gc.InvalidEntity, false
	}
	coord := world.Components.GridElement.Get(facility).Coord
	q := ActiveFilter2[gc.Cube, gc.GridElement](world).Query()
	defer q.Close()
	for q.Next() {
		_, g := q.Get()
		if inSquare(coord, g.Coord, CubeBodyRange(world, q.Entity())) {
			return q.Entity(), true
		}
	}
	return gc.InvalidEntity, false
}

// CanResizeBody は cube の車体を半径 r に変えられるかを返す。縮むときは、縮んだ範囲の外に設備が残るなら偽。
// 広がるときは、新しく車体に入るマスがキャラクターの入れないマスか、他のキューブの車体と重なるなら偽。
// 判定は運転と同じ移動の法則で、運転しているプレイヤーは見ない
func CanResizeBody(world w.World, cube ecs.Entity, r consts.Tile) bool {
	center := world.Components.GridElement.Get(cube).Coord
	cur := CubeBodyRange(world, cube)
	if r < cur {
		for _, f := range BodyFacilities(world, cube) {
			if !inSquare(world.Components.GridElement.Get(f).Coord, center, r) {
				return false
			}
		}
		return true
	}
	player, _ := GetPlayerEntity(world)
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			t := center.Add(consts.Coord[consts.Tile]{X: dx, Y: dy})
			if inSquare(t, center, cur) {
				continue
			}
			if !CanMoveTo(world, t, t, player) {
				return false
			}
		}
	}
	return !overlapsOtherBody(world, cube, center, r)
}

// CubeHoldsBand は帯をずらさずに止めるかを返す。停めたキューブがあり、運転しているキューブが無いときに止める。
// 運転している間はプレイヤーの位置でずれ、置いていった停めたキューブは南端で失われうる
func CubeHoldsBand(world w.World) bool {
	_, driven := DrivenCube(world)
	return HasParkedCube(world) && !driven
}

// CubeBodyOverlapsRect は、左上 (ox, oy)、幅 width、高さ height の矩形が、どれかのキューブの車体と重なるかを返す
func CubeBodyOverlapsRect(world w.World, ox, oy, width, height consts.Tile) bool {
	q := ActiveFilter2[gc.Cube, gc.GridElement](world).Query()
	defer q.Close()
	for q.Next() {
		_, g := q.Get()
		r := CubeBodyRange(world, q.Entity())
		if g.X+r >= ox && g.X-r < ox+width && g.Y+r >= oy && g.Y-r < oy+height {
			return true
		}
	}
	return false
}

// DriverSeatOf は cube の運転席を返す。運転席は1台に1つで、車体の範囲にある。無ければ ok=false
func DriverSeatOf(world w.World, cube ecs.Entity) (ecs.Entity, bool) {
	for _, f := range BodyFacilities(world, cube) {
		if world.Components.DriverSeat.Has(f) {
			return f, true
		}
	}
	return gc.InvalidEntity, false
}

// PlayerOnDriverSeat はプレイヤーが cube の運転席の上にいるかを返す。運転しているキューブではこれが真であることを
// 決まりとし、運転の1歩はプレイヤーを車体と同じだけ動かす
func PlayerOnDriverSeat(world w.World, cube ecs.Entity) bool {
	player, err := GetPlayerEntity(world)
	if err != nil {
		return false
	}
	seat, ok := DriverSeatOf(world, cube)
	return ok && world.Components.GridElement.Get(seat).Coord == world.Components.GridElement.Get(player).Coord
}
