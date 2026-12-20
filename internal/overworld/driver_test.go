package overworld

import (
	"math"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/save"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// countCubes は移動拠点キューブの数を返す。クエリは最後まで回す
func countCubes(world w.World) int {
	count := 0
	q := query.ActiveFilter1[gc.Cube](world).Query()
	for q.Next() {
		count++
	}
	return count
}

const (
	testChunkW consts.Tile  = 30
	testChunkH consts.Tile  = 30
	testCols   consts.Chunk = 1 // 有界の回廊幅
	testRows   consts.Chunk = 3 // 北へ流す窓の行数
)

func TestDriver_Start_プレイヤー先在でもキューブをスポーンする(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	// 本番はキャラ作成で先にプレイヤーが湧く。その状況を再現する
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, testCols, testRows), &NewGameParams{RunSeed: 777})
	require.NoError(t, s.Start(world))

	assert.Equal(t, 1, countCubes(world), "プレイヤーが先在してもキューブが1体スポーンする")
	assert.Equal(t, gc.TimeMorning, query.GetGameTime(world).GetTimeOfDay(), "新規開始は朝から始まる")
}

// TestDriver_Start_復帰経路ではキューブを生成しない は、帯が active な世界で Start を起動すると
// restoreFromSave の枝を通り startInitialBand が走らないので、ドライバがキューブを生成しないことを
// 固定する。実際の復帰ではキューブはプレイヤーと同じく serde で復元され、ドライバは生成しない。
func TestDriver_Start_復帰経路ではキューブを生成しない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// 新規開始でキューブが1体湧き、帯が active になる
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, testCols, testRows), &NewGameParams{RunSeed: 777})
	require.NoError(t, s.Start(world))
	require.Equal(t, 1, countCubes(world), "前提: 新規開始でキューブが1体湧く")

	// 復帰を再現する。active な帯を持つ世界で params nil のドライバを起動すると restoreFromSave を通る
	s2 := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.DungeonOverworld, nil)
	require.NoError(t, s2.Start(world))
	assert.Equal(t, 1, countCubes(world), "復帰経路ではドライバはキューブを生成しない")
}

func TestDriver_MaybeShift_北へ進むとシフトする(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, testCols, testRows), &NewGameParams{RunSeed: 777})
	require.NoError(t, s.Start(world))
	// 停めたキューブがあると帯がずれないので、運転している状態にする
	driven, ok := query.ActiveCube(world)
	require.True(t, ok)
	lifecycle.StartDriving(world, driven)

	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	// 北は -Y。中央行の北すなわち localY=0 の行へ踏み込む
	world.Components.GridElement.Get(player).Y = 0

	shifted, err := s.MaybeShift(world)
	require.NoError(t, err)
	assert.True(t, shifted, "北へ踏み込むとシフトする")
	assert.Equal(t, 1, int(s.NorthIndex()), "北シフトで northIndex が進む")
	assert.Equal(t, testChunkH, world.Components.GridElement.Get(player).Y, "プレイヤーは中央へ戻る")
}

func TestDriver_MaybeShift_停めている間はシフトせず運転するとシフトする(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, testCols, testRows), &NewGameParams{RunSeed: 777})
	require.NoError(t, s.Start(world))
	cube, ok := query.ActiveCube(world)
	require.True(t, ok)
	require.True(t, world.Components.Deployed.Has(cube), "前提: 停めた状態で始まる")

	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	world.Components.GridElement.Get(player).Y = 0

	shifted, err := s.MaybeShift(world)
	require.NoError(t, err)
	assert.False(t, shifted, "停めている間は北の端にいてもシフトしない")
	assert.Equal(t, 0, int(s.NorthIndex()))
	at := world.Components.GridElement.Get(player).Coord
	assert.Equal(t, consts.Tile(0), at.Y)
	assert.False(t, query.CanMoveTo(world, plane.Coord[consts.Tile]{X: at.X, Y: -1}, at, player), "停めている間は北の端から先へ進めない")

	lifecycle.StartDriving(world, cube)
	shifted, err = s.MaybeShift(world)
	require.NoError(t, err)
	assert.True(t, shifted, "運転すると北へシフトする")
	assert.Equal(t, 1, int(s.NorthIndex()))
	assert.Equal(t, testChunkH, world.Components.GridElement.Get(player).Y, "プレイヤーは中央へ戻る")
}

func TestDriver_MaybeShift_停めたキューブがあっても別のキューブを運転するとシフトする(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, testCols, testRows), &NewGameParams{RunSeed: 777})
	require.NoError(t, s.Start(world))
	parked, ok := query.ActiveCube(world)
	require.True(t, ok)
	at := world.Components.GridElement.Get(parked).Coord
	second, err := lifecycle.SpawnCube(world, "cube", at.Add(plane.Coord[consts.Tile]{X: 4}))
	require.NoError(t, err)
	lifecycle.StartDriving(world, second)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	world.Components.GridElement.Get(player).Y = 0

	shifted, err := s.MaybeShift(world)
	require.NoError(t, err)

	assert.True(t, shifted, "運転しているキューブがあれば、停めたキューブがあってもずれる")
}

func TestDriver_MaybeShift_複数チャンク跨ぎで連続シフト(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, testCols, testRows), &NewGameParams{RunSeed: 777})
	require.NoError(t, s.Start(world))
	// 停めたキューブがあると帯がずれないので、運転している状態にする
	driven, ok := query.ActiveCube(world)
	require.True(t, ok)
	lifecycle.StartDriving(world, driven)

	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	world.Components.GridElement.Get(player).Y = -10 // 2チャンク以上北（帯外）

	shifted, err := s.MaybeShift(world)
	require.NoError(t, err)
	assert.True(t, shifted)
	assert.Equal(t, 2, int(s.NorthIndex()), "収まるまで連続シフトして northIndex=2")
	py := world.Components.GridElement.Get(player).Y
	assert.GreaterOrEqual(t, py, consts.Tile(testRows/2)*testChunkH, "プレイヤーは中央チャンク内に収まる")
	assert.Less(t, py, consts.Tile(testRows/2+1)*testChunkH, "プレイヤーは中央チャンク内に収まる")
}

// TestDriver_MaybeShift_開始点より南へはシフトしない は northIndex=0 で南へ移動しても
// northIndex を負にしないことを固定する。
func TestDriver_MaybeShift_開始点より南へはシフトしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, testCols, testRows), &NewGameParams{RunSeed: 777})
	require.NoError(t, s.Start(world))
	require.Equal(t, 0, int(s.NorthIndex()), "前提: 開始時 northIndex=0")

	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	world.Components.GridElement.Get(player).Y = 2 * testChunkH // 中央チャンクより南

	_, err = s.MaybeShift(world)
	require.NoError(t, err)
	assert.Equal(t, 0, int(s.NorthIndex()), "開始点より南へはシフトしない（northIndex は負にならない）")
}

// TestDriver_MaybeShift_北進後は南へ戻らない は、北へシフトした後に南端より南へ移動しても
// 南シフトが起きず northIndex が戻らないことを固定する。帯は北へのみ進み破棄済み南チャンクを
// 再生成しないので、到達最南端より南へは戻れない。ShiftSouth 再導入への抑止線を兼ねる。
func TestDriver_MaybeShift_北進後は南へ戻らない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, testCols, testRows), &NewGameParams{RunSeed: 777})
	require.NoError(t, s.Start(world))
	// 停めたキューブがあると帯がずれないので、運転している状態にする
	driven, ok := query.ActiveCube(world)
	require.True(t, ok)
	lifecycle.StartDriving(world, driven)

	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)

	// 北チャンクへ踏み込んで1回シフトさせる
	world.Components.GridElement.Get(player).Y = 0
	shifted, err := s.MaybeShift(world)
	require.NoError(t, err)
	require.True(t, shifted, "前提: 北へ1回シフトする")
	require.Equal(t, 1, int(s.NorthIndex()), "前提: northIndex=1 になる")

	// 帯南端より南へ移動しても南シフトは起きず northIndex は戻らない
	world.Components.GridElement.Get(player).Y = testRows.Tiles(testChunkH) - 1
	shifted, err = s.MaybeShift(world)
	require.NoError(t, err)
	assert.False(t, shifted, "南へ移動してもシフトしない")
	assert.Equal(t, 1, int(s.NorthIndex()), "到達最南端より南へは戻れない（南チャンクを再生成しない）")
}

func TestDriver_MaybeShift_中央では動かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, testCols, testRows), &NewGameParams{RunSeed: 777})
	require.NoError(t, s.Start(world))

	shifted, err := s.MaybeShift(world)
	require.NoError(t, err)
	assert.False(t, shifted, "中央チャンク内ではシフトしない")
	assert.Equal(t, 0, int(s.NorthIndex()), "中央チャンク内では northIndex 据え置き")
}

// TestDriver_セーブ往復で帯状態が復元される は、SeamlessBand が serde に乗り、ロード後に
// ドライバが同じ northIndex で再構築できることを固定する。
func TestDriver_セーブ往復で帯状態が復元される(t *testing.T) {
	t.Parallel()

	const chunkW, chunkH consts.Tile = 30, 30
	const cols consts.Chunk = 1
	const rows consts.Chunk = 3

	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, chunkW, chunkH, cols, rows), &NewGameParams{RunSeed: 12345})
	require.NoError(t, s.Start(world))
	// 停めたキューブがあると帯がずれないので、運転している状態にする
	driven, ok := query.ActiveCube(world)
	require.True(t, ok)
	lifecycle.StartDriving(world, driven)

	// 北へ1回シフトして northIndex=1 にする
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	world.Components.GridElement.Get(player).Y = 0
	shifted, err := s.MaybeShift(world)
	require.NoError(t, err)
	require.True(t, shifted)
	require.Equal(t, 1, int(s.NorthIndex()))
	require.Equal(t, 1, int(query.GetSeamlessBand(world).NorthIndex), "永続状態に同期される")

	// セーブ往復（メモリ内）
	sm, err := save.NewSerializationManager()
	require.NoError(t, err)
	jsonData, err := sm.GenerateWorldJSON(world)
	require.NoError(t, err)

	world2 := testutil.InitTestWorld(t)
	require.NoError(t, sm.RestoreWorldFromJSON(world2, jsonData))

	// SeamlessBand が復元されている
	sb := *query.GetSeamlessBand(world2)
	assert.True(t, sb.Active, "Active が復元される")
	assert.Equal(t, 1, int(sb.NorthIndex), "NorthIndex が復元される")
	assert.Equal(t, uint64(12345), sb.RunSeed, "RunSeed が復元される")
	assert.Equal(t, chunkH, sb.ChunkH, "ChunkH が復元される")
	assert.Equal(t, rows, sb.Rows, "Rows が復元される")

	// 復元ワールドでロード用ドライバを起動 → Band が northIndex=1 で再構築される
	s2 := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.DungeonOverworld, nil)
	require.NoError(t, s2.Start(world2))
	assert.Equal(t, 1, int(s2.NorthIndex()), "ロード復元で Band が northIndex=1 で再構築される")
	assert.Equal(t, rows.Tiles(chunkH), query.GetCurrentStageField(world2).Level.TileHeight, "帯全高の Level が保たれる")

	// 復元ワールドに帯タイルが存在する（serde 復元）
	count := 0
	tileQuery := ecs.NewFilter1[gc.GridElement](world2.ECS).Query()
	for tileQuery.Next() {
		count++
	}
	assert.Positive(t, count, "帯タイルが serde で復元されている")
}

// TestNewChunkGen_集落は種別分類と一致し帯へ束縛される は、chunkTypeAt が集落と分類する
// チャンクに集落の会話NPCが実際に spawn され、オーバーワールド帯へ束縛され相互作用を持つことを
// 固定する。集落は Y 方向の枠に並ぶので、Y を走査して当選チャンクを探す。
func TestNewChunkGen_集落は種別分類と一致し帯へ束縛される(t *testing.T) {
	t.Parallel()

	const chunkW, chunkH consts.Tile = 30, 30
	// 集落は道の脇に置くので、道の脇が空く3列で探す
	const cols consts.Chunk = 3
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	var seed uint64
	var c plane.Coord[consts.Chunk]
	found := false
	for s := uint64(1); s < 500 && !found; s++ {
		for y := range consts.Chunk(12) {
			for x := range cols {
				// 帯を作らずに生成するので、生成の側は開始の行を0とみなす
				if !found && chunkTypeAt(raws, s, plane.Coord[consts.Chunk]{X: x, Y: y}, cols, 0, DefaultGenParams(raws).WideArea) == chunkSettlement {
					seed, c, found = s, plane.Coord[consts.Chunk]{X: x, Y: y}, true
				}
			}
		}
	}
	require.True(t, found, "前提: 集落と分類されるチャンクが見つかる")

	world := testutil.InitTestWorld(t)
	gen := NewChunkGen(world, seed, chunkW, chunkH, cols, mapplanner.PlannerTypeOverworldField, DefaultGenParams(world.Resources.RawMaster))
	require.NoError(t, gen(c, 0, 0))

	// 集落の施設の扉が置かれ、オーバーワールド帯へ束縛される。原野の散布は扉を置かないので、扉で施設を見分ける
	doors := 0
	q := ecs.NewFilter1[gc.Door](world.ECS).Query()
	for q.Next() {
		e := q.Entity()
		doors++
		require.True(t, world.Components.StageBound.Has(e), "扉はステージへ束縛される")
		assert.Equal(t, gc.NewOverworldStage(), world.Components.StageBound.Get(e).Key, "扉はオーバーワールド帯へ束縛される")
	}
	assert.Positive(t, doors, "集落と分類されるチャンクに施設の扉が置かれる")
}

// TestDriver_Rowsの書き込みと正規化 は、新規開始が Rows をセーブ対象へ書き込み、
// ゼロ値の Rows を復元時に 1 へ正規化することを固定する。
func TestDriver_Rowsの書き込みと正規化(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, testCols, testRows), &NewGameParams{RunSeed: 777})
	require.NoError(t, s.Start(world))
	assert.Equal(t, testRows, query.GetSeamlessBand(world).Rows, "新規開始で Rows がセーブ対象へ書き込まれる")

	// Rows がゼロ値で復元される場合。1行帯へ正規化される
	oldWorld := testutil.InitTestWorld(t)
	drOld := NewDriver(mapplanner.PlannerTypeOverworldField, nil, nil)
	sbOld := &gc.SeamlessBand{Active: true, RunSeed: 1, ChunkW: testChunkW, ChunkH: testChunkH, Cols: testCols, GenParams: DefaultGenParams(world.Resources.RawMaster)}
	require.NoError(t, drOld.restoreFromSave(oldWorld, sbOld))
	assert.Equal(t, consts.Chunk(1), drOld.band.Rows(), "旧セーブのゼロ値 Rows は 1 へ正規化される")

	// Rows=3 のセーブはそのまま3行で復元される
	world3 := testutil.InitTestWorld(t)
	dr3 := NewDriver(mapplanner.PlannerTypeOverworldField, nil, nil)
	sb3 := &gc.SeamlessBand{Active: true, RunSeed: 1, ChunkW: testChunkW, ChunkH: testChunkH, Cols: testCols, Rows: 3, GenParams: DefaultGenParams(world.Resources.RawMaster)}
	require.NoError(t, dr3.restoreFromSave(world3, sb3))
	assert.Equal(t, consts.Chunk(3), dr3.band.Rows(), "Rows=3 のセーブは3行で復元される")
}

// TestDriver_3行帯の通し は rows=3 の帯で、新規開始の全行生成・行単位の北シフト・
// セーブ復元までが一貫して3行のまま保たれることを固定する。
func TestDriver_3行帯の通し(t *testing.T) {
	t.Parallel()

	const rows consts.Chunk = 3
	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, testCols, rows), &NewGameParams{RunSeed: 900})
	require.NoError(t, s.Start(world))
	// 停めたキューブがあると帯がずれないので、運転している状態にする
	driven, ok := query.ActiveCube(world)
	require.True(t, ok)
	lifecycle.StartDriving(world, driven)

	countRows := func(wld w.World) []int {
		counts := make([]int, int(rows))
		q := ecs.NewFilter1[gc.GridElement](wld.ECS).Query()
		for q.Next() {
			y := wld.Components.GridElement.Get(q.Entity()).Y
			if y < 0 || y >= rows.Tiles(testChunkH) {
				continue
			}
			counts[int(y/testChunkH)]++
		}
		return counts
	}

	// Level は帯全域になり、全3行にタイルが生成されている
	field := query.GetCurrentStageField(world)
	assert.Equal(t, testCols.Tiles(testChunkW), field.Level.TileWidth, "幅は cols*chunkW")
	assert.Equal(t, rows.Tiles(testChunkH), field.Level.TileHeight, "高さは rows*chunkH")
	for r, c := range countRows(world) {
		assert.Positivef(t, c, "行%d にタイルが生成されている", r)
	}

	// プレイヤーは中央チャンク・中央行に立つ。中央のマスが塞がっていれば近くの歩けるマスへずれる
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	pg := world.Components.GridElement.Get(player)
	assert.Equal(t, testCols/2, consts.Chunk(pg.X/testChunkW), "中央チャンク")
	assert.Equal(t, rows/2, consts.Chunk(pg.Y/testChunkH), "中央行")

	// 北シフトは行単位で全列を入れ替え、3行とも埋まったまま
	pg.Y = 0
	shifted, err := s.MaybeShift(world)
	require.NoError(t, err)
	require.True(t, shifted, "北へ踏み込むとシフトする")
	assert.Equal(t, 1, int(s.NorthIndex()), "northIndex が進む")
	for r, c := range countRows(world) {
		assert.Positivef(t, c, "シフト後も行%d にタイルがある", r)
	}

	// セーブ往復で Rows=3 が復元され、帯も3行で再構築される
	sm, err := save.NewSerializationManager()
	require.NoError(t, err)
	jsonData, err := sm.GenerateWorldJSON(world)
	require.NoError(t, err)
	world2 := testutil.InitTestWorld(t)
	require.NoError(t, sm.RestoreWorldFromJSON(world2, jsonData))
	assert.Equal(t, rows, query.GetSeamlessBand(world2).Rows, "Rows が復元される")

	s2 := NewDriver(mapplanner.PlannerTypeOverworldField, nil, nil)
	require.NoError(t, s2.Start(world2))
	assert.Equal(t, rows, s2.band.Rows(), "ロード復元で帯が3行で再構築される")
	assert.Equal(t, rows.Tiles(testChunkH), query.GetCurrentStageField(world2).Level.TileHeight, "帯全高の Level が保たれる")
	for r, c := range countRows(world2) {
		assert.Positivef(t, c, "復元後も行%d にタイルがある", r)
	}
}

// TestDriver_シフト後もタイルは座標ごとに1枚 は、市街地を含む帯を北へ複数回シフトしても
// タイルエンティティが座標ごとに1枚のままであることを固定する。置換や破棄の取りこぼしが
// あると同一座標に古いタイルが残留し、見えない壁の影などの怪奇現象になる。
func TestDriver_シフト後もタイルは座標ごとに1枚(t *testing.T) {
	t.Parallel()

	// 北へ3行流した帯に市街地の断片が入る seed を選ぶ。3回目に生成する行 -3 で探す
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	var seed uint64
	for s := uint64(1); s < 500; s++ {
		if _, ok := districtAt(raws, s, plane.Coord[consts.Chunk]{Y: -3}, testCols, gc.SeamlessBand{Rows: testRows}.SpawnChunkY(), DefaultGenParams(raws).WideArea); ok {
			seed = s
			break
		}
	}
	require.NotZero(t, seed, "前提: 市街地が行 -3 に当たる seed がある")

	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, testCols, testRows), &NewGameParams{RunSeed: seed})
	require.NoError(t, s.Start(world))
	// 停めたキューブがあると帯がずれないので、運転している状態にする
	driven, ok := query.ActiveCube(world)
	require.True(t, ok)
	lifecycle.StartDriving(world, driven)

	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)

	for range 3 {
		world.Components.GridElement.Get(player).Y = 0
		shifted, err := s.MaybeShift(world)
		require.NoError(t, err)
		require.True(t, shifted)
	}

	counts := map[gc.GridElement]int{}
	q := ecs.NewFilter2[gc.GridElement, gc.Tile](world.ECS).Query()
	for q.Next() {
		counts[*world.Components.GridElement.Get(q.Entity())]++
	}
	for g, c := range counts {
		assert.Equalf(t, 1, c, "座標 (%d,%d) のタイルは1枚", g.X, g.Y)
	}
}

// TestWalkableSpawnNear_壁に囲まれた中心でも歩行可能タイルを返す は、開始チャンクが建物で
// 中心が壁でも、プレイヤーを壁の中へ湧かせず近傍の歩行可能タイルへ逃がすことを固定する。
func TestWalkableSpawnNear_壁に囲まれた中心でも歩行可能タイルを返す(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}

	// 中心とその 3×3 近傍を通れない壁で埋める。raw に依存せず直接コンポーネントを付ける
	blockedCoords := map[plane.Coord[consts.Tile]]bool{}
	for dy := consts.Tile(-1); dy <= 1; dy++ {
		for dx := consts.Tile(-1); dx <= 1; dx++ {
			pos := plane.Coord[consts.Tile]{X: center.X + dx, Y: center.Y + dy}
			e := world.ECS.NewEntity()
			world.Components.GridElement.Add(e, &gc.GridElement{Coord: pos})
			world.Components.Tile.Add(e, &gc.Tile{})
			world.Components.Passage.Add(e, &gc.Passage{})
			world.Components.Visibility.Add(e, &gc.Visibility{})
			blockedCoords[pos] = true
		}
	}

	got := walkableSpawnNear(world, center)

	assert.Falsef(t, blockedCoords[got], "返り値 %v は壁でない", got)
	assert.NotEqual(t, center, got, "壁の中心そのものは返さず外へ逃げる")
}

func TestDriver_MaybeShift_キューブが南端の行に入ると警告する(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		cubeY   consts.Tile
		wantLog bool
	}{
		// 中央行のキューブはシフトで南端の行へ移る
		{"中央行のキューブは南端に入るので警告する", testChunkH + 5, true},
		// 北端行のキューブはシフトで中央行へ移るだけ
		{"北端行のキューブは南端に入らないので警告しない", 5, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, testCols, testRows), &NewGameParams{RunSeed: 777})
			require.NoError(t, s.Start(world))
			// 停めたキューブがあると帯がずれないので、運転している状態にする
			driven, ok := query.ActiveCube(world)
			require.True(t, ok)
			lifecycle.StartDriving(world, driven)
			cube, ok := query.ActiveCube(world)
			require.True(t, ok)
			lifecycle.ShiftCube(world, cube, plane.Coord[consts.Tile]{Y: tt.cubeY - world.Components.GridElement.Get(cube).Y})
			player, err := query.GetPlayerEntity(world)
			require.NoError(t, err)
			world.Components.GridElement.Get(player).Y = 0

			shifted, err := s.MaybeShift(world)
			require.NoError(t, err)
			require.True(t, shifted)

			warned := false
			for _, e := range query.GetGameLog(world).GetRecentEntries(10) {
				if e.Text() == query.T(world, "The cube is too far behind. Go further north and it will be left behind.") {
					warned = true
				}
			}
			assert.Equal(t, tt.wantLog, warned)
		})
	}
}

func TestDriver_MaybeShift_南端の行に掛かる停めた車体は設備ごと消す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, testChunkW, testChunkH, testCols, testRows), &NewGameParams{RunSeed: 777})
	require.NoError(t, s.Start(world))
	driven, ok := query.ActiveCube(world)
	require.True(t, ok)
	lifecycle.StartDriving(world, driven)
	// 中心は南端の行の1つ上で、車体の南の行だけが南端の行に掛かる
	southTop := testChunkH * consts.Tile(testRows-1)
	left, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 3, Y: southTop - 1})
	require.NoError(t, err)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	world.Components.GridElement.Get(player).Y = 0

	shifted, err := s.MaybeShift(world)
	require.NoError(t, err)
	require.True(t, shifted)

	assert.False(t, world.ECS.Alive(left), "置いていったキューブは消える")
	seats := 0
	q := query.ActiveFilter1[gc.CubeControls](world).Query()
	for q.Next() {
		seats++
	}
	assert.Equal(t, 1, seats, "消えたキューブの操縦盤は残らず、運転しているキューブの操縦盤だけが残る")
}

// 運転している車体が南端の行に届かないことは、帯の形と枠の数の上限の条件で守る。帯をずらす直前から、ずらして
// プレイヤーが中央の行の南の端へ移った直後まで、操縦盤から一番遠い枠が南端の行の手前に収まることを確かめる
func TestBandShape_運転している車体は南端の行に届かない(t *testing.T) {
	t.Parallel()
	// 枠は上下左右でつながるので、操縦盤から一番遠い枠でも、枠の数の上限より近い
	maxReach := consts.Tile(query.CubeFrameMax - 1)
	_, chunkH, _, rows := dungeon.DungeonOverworld.BandShape()
	centerTop := (rows / 2).Tiles(chunkH)
	southTop := (rows - 1).Tiles(chunkH)

	assert.Less(t, centerTop+chunkH-1+maxReach, southTop, "帯の中央の行の南の端から南端の行までが、操縦盤から一番遠い枠までより長いこと。帯の形か枠の数の上限を変えたら見直す")
}

func TestDriver_生成の調整値を帯に書きロードで帯から読む(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 1, 3), &NewGameParams{RunSeed: 12345})
	require.NoError(t, s.Start(world))
	require.Equal(t, DefaultGenParams(world.Resources.RawMaster), query.GetSeamlessBand(world).GenParams, "新規開始は既定の値を帯に書く")

	tuned := DefaultGenParams(world.Resources.RawMaster)
	tuned.WideArea.ForestCell = 5
	tuned.Facility.LootMultiplier = 0.5
	query.GetSeamlessBand(world).GenParams = tuned
	sm, err := save.NewSerializationManager()
	require.NoError(t, err)
	jsonData, err := sm.GenerateWorldJSON(world)
	require.NoError(t, err)
	world2 := testutil.InitTestWorld(t)
	require.NoError(t, sm.RestoreWorldFromJSON(world2, jsonData))

	s2 := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.DungeonOverworld, nil)
	require.NoError(t, s2.Start(world2))
	assert.Equal(t, tuned, query.GetSeamlessBand(world2).GenParams, "セーブに載る")
}

func TestDriver_帯の生成の調整値が使えない値ならロードを止める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 1, 3), &NewGameParams{RunSeed: 12345})
	require.NoError(t, s.Start(world))
	query.GetSeamlessBand(world).GenParams = gc.GenParams{}

	s2 := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.DungeonOverworld, nil)
	require.ErrorIs(t, s2.Start(world), errInvalidGenParams)
}

func TestDefaultGenParams_rawの表の値を写し表が無ければゼロ値を返す(t *testing.T) {
	t.Parallel()
	raws := rawschema.Raws{OverworldGen: &rawschema.OverworldGen{
		WideArea: rawschema.WideAreaGen{LootMultiplier: 1.5, EnemyMultiplier: 2.5, RoadsideRange: 3, BigPhaseMod: 4, ForestCell: 5.5, LakeCell: 6.5, SpacingMultiplier: 7.5},
		Facility: rawschema.FacilityGen{LootMultiplier: 8.5, EnemyMultiplier: 9.5},
	}}

	assert.Equal(t, gc.GenParams{
		WideArea: gc.WideAreaParams{LootMultiplier: 1.5, EnemyMultiplier: 2.5, RoadsideRange: 3, BigPhaseMod: 4, ForestCell: 5.5, LakeCell: 6.5, SpacingMultiplier: 7.5},
		Facility: gc.FacilityParams{LootMultiplier: 8.5, EnemyMultiplier: 9.5},
	}, DefaultGenParams(raws))
	assert.Equal(t, gc.GenParams{}, DefaultGenParams(rawschema.Raws{}))
}

func TestValidateGenParams_生成が壊れる値と定まらない値を止める(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		modify func(*gc.GenParams)
		want   error
	}{
		{"既定の値は通す", func(*gc.GenParams) {}, nil},
		{"量の倍率0は通す", func(p *gc.GenParams) { p.WideArea.LootMultiplier, p.Facility.EnemyMultiplier = 0, 0 }, nil},
		{"位相の法0は止める", func(p *gc.GenParams) { p.WideArea.BigPhaseMod = 0 }, errInvalidGenParams},
		{"森の格子0は止める", func(p *gc.GenParams) { p.WideArea.ForestCell = 0 }, errInvalidGenParams},
		{"湖の格子0は止める", func(p *gc.GenParams) { p.WideArea.LakeCell = 0 }, errInvalidGenParams},
		{"間隔の倍率0は止める", func(p *gc.GenParams) { p.WideArea.SpacingMultiplier = 0 }, errInvalidGenParams},
		{"格子の NaN は止める", func(p *gc.GenParams) { p.WideArea.ForestCell = math.NaN() }, errInvalidGenParams},
		{"間隔の倍率の無限大は止める", func(p *gc.GenParams) { p.WideArea.SpacingMultiplier = math.Inf(1) }, errInvalidGenParams},
		{"道沿いの半径0は通す", func(p *gc.GenParams) { p.WideArea.RoadsideRange = 0 }, nil},
		{"道沿いの半径が負なら止める", func(p *gc.GenParams) { p.WideArea.RoadsideRange = -1 }, errInvalidGenParams},
		{"広域の量の倍率が負なら止める", func(p *gc.GenParams) { p.WideArea.LootMultiplier = -1 }, errInvalidGenParams},
		{"広域の敵の倍率の無限大は止める", func(p *gc.GenParams) { p.WideArea.EnemyMultiplier = math.Inf(1) }, errInvalidGenParams},
		{"施設の量の倍率の NaN は止める", func(p *gc.GenParams) { p.Facility.LootMultiplier = math.NaN() }, errInvalidGenParams},
		{"施設の敵の倍率が負なら止める", func(p *gc.GenParams) { p.Facility.EnemyMultiplier = -0.5 }, errInvalidGenParams},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster)
			tt.modify(&p)
			assert.ErrorIs(t, validateGenParams(p), tt.want)
		})
	}
}
