package overworld

import (
	"sort"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// scatterTestSeed はテストで使う固定の RunSeed。散布は純関数なので同じ seed で必ず同じ世界になる。
const scatterTestSeed uint64 = 424242

// scatterTestRows はテスト帯の行数。ゾーンや経路の当選行抽選に使う。
const scatterTestRows consts.Chunk = 3

// scatterTestChunk は本番と同じ 30 タイル四方のテストチャンク寸法。散布の密度と位相を本番相当で見る。
const scatterTestChunk consts.Tile = 30

// newDirtChunk は scatterTestChunk 四方の土タイルだけを band ローカル座標 0.. へ敷き、その chunkGeom を
// 返す。散布を他フィーチャから切り離し、置ける先が土だけの開けたチャンクで検証するための土台。
func newDirtChunk(t *testing.T, world w.World) chunkGeom {
	t.Helper()
	for y := range scatterTestChunk {
		for x := range scatterTestChunk {
			_, err := lifecycle.SpawnTile(world, consts.TileNameDirt, x, y, new(0))
			require.NoError(t, err)
		}
	}
	return chunkGeom{
		offsetX: 0, offsetY: 0, chunkW: scatterTestChunk, chunkH: scatterTestChunk,
		tiles: &tileIndex{world: world, loX: 0, hiX: scatterTestChunk},
	}
}

// firstWastelandChunk は scatterTestSeed のもとで最初に見つかる wasteland チャンク座標を返す。
func firstWastelandChunk(t *testing.T) plane.Coord[consts.Chunk] {
	t.Helper()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	for cx := range consts.Chunk(200) {
		c := plane.Coord[consts.Chunk]{X: cx, Y: 0}
		if chunkTypeAt(raws, scatterTestSeed, c, scatterTestRows, 0, DefaultGenParams(raws).WideArea) == chunkWasteland {
			return c
		}
	}
	require.FailNow(t, "wasteland チャンクが見つからない")
	return plane.Coord[consts.Chunk]{}
}

// firstNonWastelandChunk は scatterTestSeed のもとで最初に見つかる、散布しない集落か点在ランドマークのチャンク座標を返す。
func firstNonWastelandChunk(t *testing.T) plane.Coord[consts.Chunk] {
	t.Helper()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	// 道と墜落現場は荒れ地と同じく散布するので、散布しない集落と点在ランドマークを探す
	for cy := range consts.Chunk(200) {
		for cx := range scatterTestRows {
			c := plane.Coord[consts.Chunk]{X: cx, Y: -cy}
			if k := chunkTypeAt(raws, scatterTestSeed, c, scatterTestRows, 0, DefaultGenParams(raws).WideArea); k == chunkSettlement || k == chunkLandmark {
				return c
			}
		}
	}
	require.FailNow(t, "集落か点在ランドマークのチャンクが見つからない")
	return plane.Coord[consts.Chunk]{}
}

// propAt は配置済み prop の座標と名前。散布結果の比較に使う。
type propAt struct {
	pos  plane.Coord[consts.Tile]
	id   string
	name string
}

// collectProps は置物の行から置いた全ての実体を座標順で集める。岩などの置物は Prop を、草や土の模様は Decor を持つ
func collectProps(world w.World) []propAt {
	var out []propAt
	q := query.ActiveFilter1[gc.GridElement](world).Query()
	for q.Next() {
		e := q.Entity()
		if !world.Components.Prop.Has(e) && !world.Components.Decor.Has(e) {
			continue
		}
		ge := *world.Components.GridElement.Get(e)
		name := ""
		if world.Components.Name.Has(e) {
			name = string(world.Components.Name.Get(e).Name)
		}
		id := query.SourceIDOf(world, e)
		out = append(out, propAt{pos: ge.Coord, id: id, name: name})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].pos.Y != out[j].pos.Y {
			return out[i].pos.Y < out[j].pos.Y
		}
		if out[i].pos.X != out[j].pos.X {
			return out[i].pos.X < out[j].pos.X
		}
		return out[i].name < out[j].name
	})
	return out
}

// collectBlockingTiles は通れない地形と置物の占有タイルを集める。通行性の flood 判定で
// 壁として扱うのはこれだけで、歩行可能な草地や plant・moving_stone は含まない。
func collectBlockingTiles(world w.World) map[plane.Coord[consts.Tile]]bool {
	blocked := make(map[plane.Coord[consts.Tile]]bool)
	query.ForEachImpassable(world, func(e ecs.Entity) {
		blocked[world.Components.GridElement.Get(e).Coord] = true
	})
	return blocked
}

// TestScatterFeature_同じseedは同じ配置 は散布が決定的な純関数であることを固定する。同じ seed と
// チャンク座標なら別の world でも同じ prop が同じ座標に並ぶ。再訪一致と serde 安全の土台。
func TestScatterFeature_同じseedは同じ配置(t *testing.T) {
	t.Parallel()
	c := firstWastelandChunk(t)

	run := func() []propAt {
		world := testutil.InitTestWorld(t)
		g := newDirtChunk(t, world)
		require.NoError(t, openTerrainFeature{}.place(world, scatterTestSeed, c, scatterTestRows, g, DefaultGenParams(world.Resources.RawMaster)))
		return collectProps(world)
	}

	a := run()
	b := run()
	assert.NotEmpty(t, a, "wasteland チャンクには何か散布される")
	assert.Equal(t, a, b, "同じ seed と座標なら同じ配置になる")
}

// TestScatterFeature_土系の空きにだけ置く は、散布した prop が必ず土系の地面の上にあり、かつ2つの
// prop が同じタイルへ重ならないことを固定する。占有回避と非地面回避の回帰。座標の一意性を全 prop で
// 見るので、anchor 同士だけでなく衛星と anchor、衛星同士の重複もここで捕捉する。
func TestScatterFeature_土系の空きにだけ置く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	c := firstWastelandChunk(t)
	g := newDirtChunk(t, world)
	require.NoError(t, openTerrainFeature{}.place(world, scatterTestSeed, c, scatterTestRows, g, DefaultGenParams(world.Resources.RawMaster)))

	tiles := g.tiles.get()
	seen := make(map[gc.GridElement]bool)
	props := collectProps(world)
	require.NotEmpty(t, props)
	for _, p := range props {
		assert.True(t, earthTilesOf(world.Resources.RawMaster).at(world, tiles, p.pos), "散布は土の地面の上にだけ置く: %v", p)
		key := gc.GridElement{Coord: p.pos}
		assert.False(t, seen[key], "2つの prop が同じタイルへ重ならない: %v", p)
		seen[key] = true
	}
}

func TestScatterFeature_草と土の飾りを種類を混ぜて撒く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	c := firstWastelandChunk(t)
	g := newDirtChunk(t, world)
	require.NoError(t, openTerrainFeature{}.place(world, scatterTestSeed, c, scatterTestRows, g, DefaultGenParams(world.Resources.RawMaster)))

	cat, err := scatterCatalogFrom(world.Resources.RawMaster, rawschema.ScatterZoneId(zoneWild))
	require.NoError(t, err)
	variants := map[rawschema.DecorId]bool{}
	for _, v := range append(append([]scatterEntry[rawschema.DecorId]{}, cat.Grass...), cat.Soil...) {
		variants[v.Ref] = true
	}
	kinds := map[string]bool{}
	for _, p := range collectProps(world) {
		if variants[rawschema.DecorId(p.id)] {
			kinds[p.id] = true
		}
	}
	assert.GreaterOrEqual(t, len(kinds), 3, "複数の種類が混ざる: %v", kinds)
}

// TestScatterFeature_wasteland以外は置かない は、散布のスコープが wasteland 限定であることを固定する。
// 集落や市街地のチャンクでは散布が何も置かず、建物との占有衝突を構造的に避ける。
func TestScatterFeature_wasteland以外は置かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	c := firstNonWastelandChunk(t)
	g := newDirtChunk(t, world)
	require.NoError(t, openTerrainFeature{}.place(world, scatterTestSeed, c, scatterTestRows, g, DefaultGenParams(world.Resources.RawMaster)))

	assert.Empty(t, collectProps(world), "wasteland 以外では散布しない")
}

// TestScatterFeature_外周は空けて横断できる は、散布後も外周1タイルの環が空いたままで、隊商が
// チャンクを横断できることを固定する。密度の希釈と経路マスクによる通行性の構造保証の回帰。
func TestScatterFeature_外周は空けて横断できる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	c := firstWastelandChunk(t)
	g := newDirtChunk(t, world)
	require.NoError(t, openTerrainFeature{}.place(world, scatterTestSeed, c, scatterTestRows, g, DefaultGenParams(world.Resources.RawMaster)))

	// 壁として扱うのは Passable を持たない地形と置物だけ。草地・plant・moving_stone は歩行可能
	blocked := collectBlockingTiles(world)

	// 外周1タイルの環は候補から外れるので常に空く。西端から東端、北端から南端の双方へ到達できる
	for y := range scatterTestChunk {
		assert.False(t, blocked[plane.Coord[consts.Tile]{X: 0, Y: y}], "西端の列は空く")
		assert.False(t, blocked[plane.Coord[consts.Tile]{X: scatterTestChunk - 1, Y: y}], "東端の列は空く")
	}
	for x := range scatterTestChunk {
		assert.False(t, blocked[plane.Coord[consts.Tile]{X: x, Y: 0}], "北端の行は空く")
		assert.False(t, blocked[plane.Coord[consts.Tile]{X: x, Y: scatterTestChunk - 1}], "南端の行は空く")
	}
	assert.True(t, floodCrosses(blocked, scatterTestChunk, scatterTestChunk, true), "西端から東端へ到達できる")
	assert.True(t, floodCrosses(blocked, scatterTestChunk, scatterTestChunk, false), "北端から南端へ到達できる")
}

// floodCrosses は blocked を壁として、horizontal なら西端の列から東端へ、そうでなければ北端の行から
// 南端へ、4近傍 flood-fill で到達できるかを返す。隊商が縦横どちらにも横断できることの検証に使う。
func floodCrosses(blocked map[plane.Coord[consts.Tile]]bool, cw, ch consts.Tile, horizontal bool) bool {
	visited := make(map[plane.Coord[consts.Tile]]bool)
	var stack []plane.Coord[consts.Tile]
	push := func(p plane.Coord[consts.Tile]) {
		if !blocked[p] && !visited[p] {
			visited[p] = true
			stack = append(stack, p)
		}
	}
	if horizontal {
		for y := range ch {
			push(plane.Coord[consts.Tile]{X: 0, Y: y})
		}
	} else {
		for x := range cw {
			push(plane.Coord[consts.Tile]{X: x, Y: 0})
		}
	}
	dirs := []plane.Coord[consts.Tile]{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if (horizontal && cur.X == cw-1) || (!horizontal && cur.Y == ch-1) {
			return true
		}
		for _, d := range dirs {
			n := plane.Coord[consts.Tile]{X: cur.X + d.X, Y: cur.Y + d.Y}
			if n.X < 0 || n.X >= cw || n.Y < 0 || n.Y >= ch {
				continue
			}
			push(n)
		}
	}
	return false
}

// TestPickScatterEntry_決定的に重みで引く は、同じハッシュ値なら同じ entry を返し、重みに比例して
// 選ばれることを固定する。Go の map を抽選に使わず slice を順に走るので決定的。
// rollHash は [0, 1) の f を、HashRoll が f と読むハッシュ値へ写す。
func rollHash(f float64) uint64 {
	return uint64(f*(1<<53)) << 11
}

func TestPickScatterEntry_決定的に重みで引く(t *testing.T) {
	t.Parallel()
	entries := []scatterEntry[rawschema.PropId]{
		{Ref: "", Weight: 1},
		{Ref: "a", Weight: 2},
		{Ref: "b", Weight: 1},
	}
	// total=4。[0, 0.25) は null、[0.25, 0.75) は a、[0.75, 1) は b
	assert.Empty(t, pickScatterEntry(entries, true, rollHash(0)).Ref)
	assert.Equal(t, rawschema.PropId("a"), pickScatterEntry(entries, true, rollHash(0.25)).Ref)
	assert.Equal(t, rawschema.PropId("a"), pickScatterEntry(entries, true, rollHash(0.5)).Ref)
	assert.Equal(t, rawschema.PropId("b"), pickScatterEntry(entries, true, rollHash(0.75)).Ref)
}

// TestPickScatterEntry_bigAllowed偽はBigを外す は、位相や経路で大物が許されないタイルでは Big を
// 候補から除いて引くことを固定する。実効的に大物を1位相かつ経路外へ寄せる仕組み。
func TestPickScatterEntry_bigAllowed偽はBigを外す(t *testing.T) {
	t.Parallel()
	entries := []scatterEntry[rawschema.PropId]{
		{Ref: "small", Weight: 1},
		{Ref: "huge", Weight: 100, Big: true},
	}
	for _, f := range []float64{0, 0.5, 0.99} {
		assert.Equal(t, rawschema.PropId("small"), pickScatterEntry(entries, false, rollHash(f)).Ref, "Big を外すと small だけ引く")
	}
	assert.Equal(t, rawschema.PropId("huge"), pickScatterEntry(entries, true, rollHash(0.5)).Ref, "bigAllowed 真なら Big も引ける")
}

// TestOnBigPhase_位相0のタイルだけ真 は、大物を乗せる位相が P で1つに絞られ実効密度が 1/P に
// 希釈されることを固定する。
func TestOnBigPhase_位相0のタイルだけ真(t *testing.T) {
	t.Parallel()
	// (x + 2y) mod 3 == 0 のタイルだけ真
	assert.True(t, onBigPhase(plane.Coord[consts.Tile]{X: 0, Y: 0}, 3))
	assert.True(t, onBigPhase(plane.Coord[consts.Tile]{X: 3, Y: 0}, 3))
	assert.True(t, onBigPhase(plane.Coord[consts.Tile]{X: 1, Y: 1}, 3), "1+2=3 は位相0")
	assert.False(t, onBigPhase(plane.Coord[consts.Tile]{X: 1, Y: 0}, 3))
	assert.False(t, onBigPhase(plane.Coord[consts.Tile]{X: 2, Y: 0}, 3))
	// 負の座標でも周期が連続する
	assert.True(t, onBigPhase(plane.Coord[consts.Tile]{X: -3, Y: 0}, 3))
	assert.False(t, onBigPhase(plane.Coord[consts.Tile]{X: -1, Y: 0}, 3))
}

// TestOutdoorZoneAt_道と集落の近傍は道沿い は、道と集落のチャンクが道沿いゾーンになり、奥地の
// wasteland が別ゾーンになることを固定する。
func TestOutdoorZoneAt_道と集落の近傍は道沿い(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	plan := planAt(raws, scatterTestSeed, 0, scatterTestRows, 0, DefaultGenParams(raws).WideArea)
	require.NotEmpty(t, plan.roads, "前提: 区画に道がある")
	require.NotEmpty(t, plan.settlements, "前提: 区画に集落がある")
	for c := range plan.roads {
		assert.Equal(t, zoneRoadside, outdoorZoneAt(raws, scatterTestSeed, c, scatterTestRows, 0, DefaultGenParams(raws).WideArea), "道のチャンクは道沿い %v", c)
	}
	for c := range plan.settlements {
		assert.Equal(t, zoneRoadside, outdoorZoneAt(raws, scatterTestSeed, c, scatterTestRows, 0, DefaultGenParams(raws).WideArea), "集落のチャンクは道沿い %v", c)
	}

	// 奥地ゾーンのチャンクが少なくとも1つ存在し、関数がゾーンを識別できる。3列の帯はどこも道に近いので、9列で探す
	const wideCols consts.Chunk = 9
	foundWild := false
	for cy := range consts.Chunk(100) {
		for cx := range wideCols {
			if outdoorZoneAt(raws, scatterTestSeed, plane.Coord[consts.Chunk]{X: cx, Y: cy}, wideCols, 0, DefaultGenParams(raws).WideArea) == zoneWild {
				foundWild = true
			}
		}
	}
	assert.True(t, foundWild, "奥地ゾーンのチャンクが存在する")
}

// TestChebToSeg_線分までのチェビシェフ距離 は、経路マスクが使う水平・垂直線分への距離が正しいことを
// 固定する。線分の内側は直交距離、端点の外側は角までの距離になる。
func TestChebToSeg_線分までのチェビシェフ距離(t *testing.T) {
	t.Parallel()
	// 水平線分 y=0, x in [0,10]
	assert.Equal(t, consts.Tile(0), chebToHSeg(plane.Coord[consts.Tile]{X: 5, Y: 0}, 0, 0, 10), "線分上は0")
	assert.Equal(t, consts.Tile(5), chebToHSeg(plane.Coord[consts.Tile]{X: 5, Y: 5}, 0, 0, 10), "内側は直交距離")
	assert.Equal(t, consts.Tile(5), chebToHSeg(plane.Coord[consts.Tile]{X: 15, Y: 0}, 0, 0, 10), "端の外は水平はみ出し")
	// 垂直線分 x=0, y in [0,10]
	assert.Equal(t, consts.Tile(0), chebToVSeg(plane.Coord[consts.Tile]{X: 0, Y: 5}, 0, 0, 10), "線分上は0")
	assert.Equal(t, consts.Tile(3), chebToVSeg(plane.Coord[consts.Tile]{X: 3, Y: 5}, 0, 0, 10), "内側は直交距離")
}

func TestScatterCatalogFrom_全outdoorZoneに散布行がある(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	for _, z := range []outdoorZone{zoneRoadside, zoneWild} {
		_, err := scatterCatalogFrom(raws, rawschema.ScatterZoneId(z))
		assert.NoErrorf(t, err, "zone %q", z)
	}
}

func TestScatterCatalogFrom_未登録zoneはerror(t *testing.T) {
	t.Parallel()

	_, err := scatterCatalogFrom(rawschema.Raws{}, rawschema.ScatterZoneId(zoneWild))
	assert.Error(t, err)
}

func TestScatterCatalogFrom_地面を覆う草と土の実データ(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	grass := []scatterEntry[rawschema.DecorId]{
		{Ref: "grass", Weight: 30}, {Ref: "grass_lush", Weight: 15}, {Ref: "grass_sprig", Weight: 15},
		{Ref: "weeds", Weight: 10}, {Ref: "grass_dry", Weight: 10}, {Ref: "grass_dark", Weight: 10},
		{Ref: "grass_dry_sprig", Weight: 10},
	}
	soil := []scatterEntry[rawschema.DecorId]{
		{Ref: "soil_pebbles", Weight: 3}, {Ref: "soil_dark", Weight: 3}, {Ref: "soil_dry", Weight: 3}, {Ref: "soil_crack", Weight: 2},
		{Ref: "soil_gravel", Weight: 3}, {Ref: "soil_frost", Weight: 3}, {Ref: "soil_stones", Weight: 2}, {Ref: "soil_ice", Weight: 1},
	}
	for _, z := range []outdoorZone{zoneRoadside, zoneWild} {
		cat, err := scatterCatalogFrom(raws, rawschema.ScatterZoneId(z))
		require.NoError(t, err)
		assert.Equal(t, grass, cat.Grass, z)
		assert.Equal(t, soil, cat.Soil, z)
		assert.InDelta(t, 0.03, cat.SoilDensity, 1e-12, z)
	}
}

func TestOutdoorZoneAt_リージョンが出さない区域の当選の隣は道沿いにしない(t *testing.T) {
	t.Parallel()

	// 道の表を持たないので、道沿いになるのは区域の近くだけ。起点より南の行は危険度1で、リージョン south に属す
	town := rawschema.District{
		Id: "town", Spacing: 7, Separation: 2, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers,
		Sizes: []rawschema.DistrictSize{{W: 3, H: 3, Weight: 1}},
	}
	const cols consts.Chunk = 9
	r := districtsFrom(rawschema.Raws{Districts: &[]rawschema.District{town}}, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)[0].slotIn(scatterTestSeed, 2, cols)
	c := plane.Coord[consts.Chunk]{X: r.anchor.X + r.w, Y: r.anchor.Y}
	if c.X >= cols {
		c.X = r.anchor.X - 1
	}

	assert.Equal(t, zoneRoadside, outdoorZoneAt(rawschema.Raws{Districts: &[]rawschema.District{town}}, scatterTestSeed, c, cols, farSpawnRow, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea))
	regions := []rawschema.Region{{Id: "south", MinDanger: 1, Weight: 1, Districts: []rawschema.DistrictId{"farm"}}}
	assert.Equal(t, zoneWild, outdoorZoneAt(rawschema.Raws{Districts: &[]rawschema.District{town}, Regions: &regions}, scatterTestSeed, c, cols, farSpawnRow, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea))
}

func TestPlaceScatterEntry_置いた置物と衛星をチャンクの置物の索引へ足す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	for x := range consts.Tile(4) {
		_, err := lifecycle.SpawnTile(world, "dirt_orange", x, 0, new(0))
		require.NoError(t, err)
	}
	ix := &tileIndex{world: world, loX: 0, hiX: 4}
	at := func(x consts.Tile) plane.Coord[consts.Tile] { return plane.Coord[consts.Tile]{X: x} }
	// 索引を先に作り、置いた後に addProp で足されることを見る
	require.False(t, ix.hasProp(at(1)))

	entry := scatterEntry[rawschema.PropId]{Ref: "window", Satellites: []relSpot{{id: "window", dx: 1}}}
	require.NoError(t, placeScatterEntry(world, ix, earthTilesOf(world.Resources.RawMaster), map[gc.GridElement]bool{}, entry, at(1)))

	got := map[consts.Tile]bool{}
	for x := range consts.Tile(4) {
		got[x] = ix.hasProp(at(x))
	}
	assert.Equal(t, map[consts.Tile]bool{0: false, 1: true, 2: true, 3: false}, got)
}

func TestOutdoorLootTileCount_基準の数に倍率を掛け端数をハッシュの引きで切り上げる(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		multiplier float64
		roll       random.HashRoll
		want       int
	}{
		{"倍率1は基準の数のまま", 1, 0, 2},
		{"倍率0.75の端数0.5は小さい引きで切り上げる", 0.75, random.HashRoll(1 << 62), 2},
		{"倍率0.75の端数0.5は大きい引きで切り捨てる", 0.75, random.HashRoll(3 << 62), 1},
		{"倍率2は倍", 2, 0, 4},
		{"倍率0は置かない", 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, outdoorLootTileCount(30, 30, 0.002, tt.multiplier, tt.roll))
		})
	}
}

func TestOutdoorLootTileCount_多くのチャンクで平均すると基準の数の倍率倍になる(t *testing.T) {
	t.Parallel()
	const n = 10000
	sum := 0
	for i := range uint64(n) {
		sum += outdoorLootTileCount(30, 30, 0.002, 0.3, random.HashRoll(random.Mix64(i)))
	}
	assert.InDelta(t, 2*0.3, float64(sum)/n, 0.02)
}

func TestOutdoorZoneAt_区域から道沿いの半径までを道沿いにする(t *testing.T) {
	t.Parallel()
	town := rawschema.District{
		Id: "town", Spacing: 7, Separation: 2, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers,
		Sizes: []rawschema.DistrictSize{{W: 3, H: 3, Weight: 1}},
	}
	raws := rawschema.Raws{Districts: &[]rawschema.District{town}}
	const cols consts.Chunk = 9
	r := districtsFrom(raws, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)[0].slotIn(scatterTestSeed, 2, cols)
	c := plane.Coord[consts.Chunk]{X: r.anchor.X + r.w, Y: r.anchor.Y}
	if c.X >= cols {
		c.X = r.anchor.X - 1
	}
	tests := []struct {
		name   string
		radius consts.Chunk
		want   outdoorZone
	}{
		{"半径0は区域の隣を奥地にする", 0, zoneWild},
		{"半径1は区域の隣を道沿いにする", 1, zoneRoadside},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			wa := DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea
			wa.RoadsideRange = tt.radius
			assert.Equal(t, tt.want, outdoorZoneAt(raws, scatterTestSeed, c, cols, farSpawnRow, wa))
		})
	}
}

func TestOnBigPhase_法を変えると大物を乗せる位相の間隔が変わる(t *testing.T) {
	t.Parallel()
	var got2, got3 []consts.Tile
	for x := range consts.Tile(7) {
		if onBigPhase(plane.Coord[consts.Tile]{X: x}, 2) {
			got2 = append(got2, x)
		}
		if onBigPhase(plane.Coord[consts.Tile]{X: x}, 3) {
			got3 = append(got3, x)
		}
	}
	assert.Equal(t, []consts.Tile{0, 2, 4, 6}, got2)
	assert.Equal(t, []consts.Tile{0, 3, 6}, got3)
}
