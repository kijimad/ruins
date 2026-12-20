package overworld_test

import (
	"strings"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestChunkGen_継ぎ目は生成順に依存しない は、隣接2チャンクの境界オートタイルが
// 生成順（東シフト=西→東 / 西シフト=東→西）に依存しないことを固定する。
func TestChunkGen_継ぎ目は生成順に依存しない(t *testing.T) {
	t.Parallel()

	const chunkW, chunkH consts.Tile = 30, 30
	const runSeed uint64 = 42
	planner := mapplanner.PlannerTypeOverworldField

	// 西→東の順（通常の初期生成・東シフト相当）
	wEast := testutil.InitTestWorld(t)
	genA := overworld.NewChunkGen(wEast, runSeed, chunkW, chunkH, 1, planner, overworld.DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster))
	require.NoError(t, genA(plane.Coord[consts.Chunk]{X: 0}, 0, 0))
	require.NoError(t, genA(plane.Coord[consts.Chunk]{X: 1}, chunkW, 0))

	// 東→西の順（西シフト相当: 東チャンクが既に在り、後から西端を生成）
	wWest := testutil.InitTestWorld(t)
	genB := overworld.NewChunkGen(wWest, runSeed, chunkW, chunkH, 1, planner, overworld.DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster))
	require.NoError(t, genB(plane.Coord[consts.Chunk]{X: 1}, chunkW, 0))
	require.NoError(t, genB(plane.Coord[consts.Chunk]{X: 0}, 0, 0))

	// 境界2列(chunkW-1 = 西チャンク東端, chunkW = 東チャンク西端)の SpriteKey が一致する
	for _, x := range []consts.Tile{chunkW - 1, chunkW} {
		for y := range chunkH {
			ka := spriteKeyAtOrEmpty(wEast, x, y)
			kb := spriteKeyAtOrEmpty(wWest, x, y)
			assert.Equalf(t, ka, kb, "境界(%d,%d)の SpriteKey は生成順に依存しない", x, y)
		}
	}
}

// spriteKeyAtOrEmpty は指定座標のタイルの SpriteKey を返す。無ければ空文字。
func spriteKeyAtOrEmpty(world w.World, x, y consts.Tile) string {
	q := ecs.NewFilter3[gc.GridElement, gc.SpriteRender, gc.Tile](world.ECS).Query()
	for q.Next() {
		g, sr, _ := q.Get()
		if g.X == x && g.Y == y {
			key := sr.SpriteKey
			q.Close()
			return key
		}
	}
	return ""
}

// TestRecalcAutotileInRect_東西境界は隣を見て再計算する は、境界2列のオートタイルが接合後に
// 隣チャンクを見て再計算されることを固定する。境界を跨いで dirt を敷き、端スプライト(_0)で
// 生成した後に再計算すると、近傍がすべて dirt なので全方向接続(_15)になる。
func TestRecalcAutotileInRect_東西境界は隣を見て再計算する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	const boundaryX consts.Tile = 50

	// 境界の周囲に dirt の 4x3 ブロックを敷く（各境界タイルの4近傍が dirt になるように）。
	// 端スプライトを模して autoTileIndex=0 で生成する
	for x := boundaryX - 2; x <= boundaryX+1; x++ {
		for y := consts.Tile(4); y <= 6; y++ {
			_, err := lifecycle.SpawnTile(world, "dirt", x, y, new(0))
			require.NoError(t, err)
		}
	}

	// 境界の2列だけを矩形にする
	overworld.RecalcAutotileInRect(world, plane.Coord[consts.Tile]{X: boundaryX - 1}, plane.Coord[consts.Tile]{X: boundaryX + 1, Y: 100})

	// 境界タイル (boundaryX-1, 5) と (boundaryX, 5) は4近傍すべて dirt なので _15 になる
	for _, bx := range []consts.Tile{boundaryX - 1, boundaryX} {
		key := spriteKeyAt(t, world, bx, 5)
		assert.Truef(t, strings.HasSuffix(key, "_15"),
			"境界タイル x=%d は近傍反映で全接続(_15)になる。実際: %s", bx, key)
	}

	// 再計算対象は境界の2列 {boundaryX-1, boundaryX} のみ。外側の boundaryX-2 と boundaryX+1 は
	// 近傍として参照されるだけで、端スプライト _0 のまま変わらないことを固定する。範囲が漏れて
	// 広がる退行を検知する。
	for _, bx := range []consts.Tile{boundaryX - 2, boundaryX + 1} {
		key := spriteKeyAt(t, world, bx, 5)
		assert.Truef(t, strings.HasSuffix(key, "_0"),
			"境界外 x=%d は再計算されず _0 のまま。実際: %s", bx, key)
	}
}

// TestRecalcAutotileInRect_南北境界は隣を見て再計算する は、南北境界2行のオートタイルが接合後に
// 隣チャンクを見て再計算されることを固定する。
func TestRecalcAutotileInRect_南北境界は隣を見て再計算する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	const boundaryY consts.Tile = 40

	// 境界の周囲に dirt の 3x4 ブロックを敷く。端スプライトを模して autoTileIndex=0 で生成する
	for y := boundaryY - 2; y <= boundaryY+1; y++ {
		for x := consts.Tile(4); x <= 6; x++ {
			_, err := lifecycle.SpawnTile(world, "dirt", x, y, new(0))
			require.NoError(t, err)
		}
	}

	// 境界の2行だけを矩形にする
	overworld.RecalcAutotileInRect(world, plane.Coord[consts.Tile]{Y: boundaryY - 1}, plane.Coord[consts.Tile]{X: 100, Y: boundaryY + 1})

	// 境界タイル (5, boundaryY-1) と (5, boundaryY) は4近傍すべて dirt なので _15 になる
	for _, by := range []consts.Tile{boundaryY - 1, boundaryY} {
		key := spriteKeyAt(t, world, 5, by)
		assert.Truef(t, strings.HasSuffix(key, "_15"),
			"境界タイル y=%d は近傍反映で全接続(_15)になる。実際: %s", by, key)
	}
}

// TestChunkGen_縦の継ぎ目は生成順に依存しない は、縦に積んだ2チャンクの境界2行が
// 生成順（上→下 / 下→上）に依存しないことを固定する。行が増えたときの縦版の対称性。
func TestChunkGen_縦の継ぎ目は生成順に依存しない(t *testing.T) {
	t.Parallel()

	const chunkW, chunkH consts.Tile = 30, 30
	const runSeed uint64 = 42
	planner := mapplanner.PlannerTypeOverworldField

	// 上→下の順
	wTop := testutil.InitTestWorld(t)
	genA := overworld.NewChunkGen(wTop, runSeed, chunkW, chunkH, 1, planner, overworld.DefaultGenParams(wTop.Resources.RawMaster))
	require.NoError(t, genA(plane.Coord[consts.Chunk]{X: 0, Y: 0}, 0, 0))
	require.NoError(t, genA(plane.Coord[consts.Chunk]{X: 0, Y: 1}, 0, chunkH))

	// 下→上の順
	wBottom := testutil.InitTestWorld(t)
	genB := overworld.NewChunkGen(wBottom, runSeed, chunkW, chunkH, 1, planner, overworld.DefaultGenParams(wBottom.Resources.RawMaster))
	require.NoError(t, genB(plane.Coord[consts.Chunk]{X: 0, Y: 1}, 0, chunkH))
	require.NoError(t, genB(plane.Coord[consts.Chunk]{X: 0, Y: 0}, 0, 0))

	// 境界2行(chunkH-1 = 上チャンク南端, chunkH = 下チャンク北端)の SpriteKey が一致する
	for _, y := range []consts.Tile{chunkH - 1, chunkH} {
		for x := range chunkW {
			ka := spriteKeyAtOrEmpty(wTop, x, y)
			kb := spriteKeyAtOrEmpty(wBottom, x, y)
			assert.Equalf(t, ka, kb, "境界(%d,%d)の SpriteKey は生成順に依存しない", x, y)
		}
	}
}

// TestRecalcAutotileInRect_境界の隣接方向が正しいビットになる は、seam をまたぐ隣接が上1右2下4左8 の
// 正しいビットへ入ることを固定する。_15 は全ビット集合ゆえ方向の取り違えを検知できないので、
// 片方向だけ接続する非対称な配置で東西・南北の各ビットを突く。
func TestRecalcAutotileInRect_境界の隣接方向が正しいビットになる(t *testing.T) {
	t.Parallel()

	t.Run("東西境界の左右ビット", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		const boundaryX consts.Tile = 50
		// seam をまたぐ2タイルだけ dirt。上下左は空にして右左のビットだけを残す
		for _, x := range []consts.Tile{boundaryX - 1, boundaryX} {
			_, err := lifecycle.SpawnTile(world, "dirt", x, 5, new(0))
			require.NoError(t, err)
		}
		overworld.RecalcAutotileInRect(world, plane.Coord[consts.Tile]{X: boundaryX - 1}, plane.Coord[consts.Tile]{X: boundaryX + 1, Y: 100})
		// 西端は右(=seam越しの東端)だけ dirt → 右ビット2
		assert.Truef(t, strings.HasSuffix(spriteKeyAt(t, world, boundaryX-1, 5), "_2"),
			"右だけ接続は _2。実際: %s", spriteKeyAt(t, world, boundaryX-1, 5))
		// 東端は左(=西端)だけ dirt → 左ビット8
		assert.Truef(t, strings.HasSuffix(spriteKeyAt(t, world, boundaryX, 5), "_8"),
			"左だけ接続は _8。実際: %s", spriteKeyAt(t, world, boundaryX, 5))
	})

	t.Run("南北境界の上下ビット", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		const boundaryY consts.Tile = 40
		for _, y := range []consts.Tile{boundaryY - 1, boundaryY} {
			_, err := lifecycle.SpawnTile(world, "dirt", 5, y, new(0))
			require.NoError(t, err)
		}
		overworld.RecalcAutotileInRect(world, plane.Coord[consts.Tile]{Y: boundaryY - 1}, plane.Coord[consts.Tile]{X: 100, Y: boundaryY + 1})
		// 北端は下(=seam越しの南端)だけ dirt → 下ビット4
		assert.Truef(t, strings.HasSuffix(spriteKeyAt(t, world, 5, boundaryY-1), "_4"),
			"下だけ接続は _4。実際: %s", spriteKeyAt(t, world, 5, boundaryY-1))
		// 南端は上(=北端)だけ dirt → 上ビット1
		assert.Truef(t, strings.HasSuffix(spriteKeyAt(t, world, 5, boundaryY), "_1"),
			"上だけ接続は _1。実際: %s", spriteKeyAt(t, world, 5, boundaryY))
	})
}

// TestRecalcAutotileInRect_非オートタイルは再計算されない は、数値サフィックスの無いタイルが再計算対象の
// ラインにあってもスキップされ SpriteKey を変えないことを固定する。autotileBase の判定が効く境界。
func TestRecalcAutotileInRect_非オートタイルは再計算されない(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	const boundaryX consts.Tile = 50

	// 西側は通常のオートタイル dirt。東側は数値サフィックスの無い "void" を手で置く
	_, err := lifecycle.SpawnTile(world, "dirt", boundaryX-1, 5, new(0))
	require.NoError(t, err)

	voidE := world.ECS.NewEntity()
	world.Components.GridElement.Add(voidE, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: boundaryX, Y: 5}})
	world.Components.SpriteRender.Add(voidE, &gc.SpriteRender{SpriteKey: "void"})
	world.Components.Tile.Add(voidE, &gc.Tile{})
	world.Components.Passage.Add(voidE, &gc.Passage{})
	world.Components.Visibility.Add(voidE, &gc.Visibility{})
	world.Components.Name.Add(voidE, &gc.Name{Name: "void"})

	overworld.RecalcAutotileInRect(world, plane.Coord[consts.Tile]{X: boundaryX - 1}, plane.Coord[consts.Tile]{X: boundaryX + 1, Y: 100})

	assert.Equal(t, "void", spriteKeyAt(t, world, boundaryX, 5),
		"数値サフィックスの無いタイルは再計算対象でも SpriteKey を変えない")
}

// TestRecalcAutotileInRect_座標0近傍の境界でも破綻しない は、境界が座標0の近くでもアンダーフローや
// クラッシュが起きないことを固定する。符号付き座標なので boundary-2 が負でも安全に不在扱いになる。
func TestRecalcAutotileInRect_座標0近傍の境界でも破綻しない(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	const boundaryX consts.Tile = 1
	for _, x := range []consts.Tile{0, 1} {
		_, err := lifecycle.SpawnTile(world, "dirt", x, 5, new(0))
		require.NoError(t, err)
	}
	overworld.RecalcAutotileInRect(world, plane.Coord[consts.Tile]{X: boundaryX - 1}, plane.Coord[consts.Tile]{X: boundaryX + 1, Y: 100})

	// x=0 は右(x=1)だけ接続 → _2。左(x=-1)は不在で無視され、負座標でも破綻しない
	assert.Truef(t, strings.HasSuffix(spriteKeyAt(t, world, 0, 5), "_2"),
		"x=0 は右だけ接続で _2。実際: %s", spriteKeyAt(t, world, 0, 5))
	assert.Truef(t, strings.HasSuffix(spriteKeyAt(t, world, 1, 5), "_8"),
		"x=1 は左だけ接続で _8。実際: %s", spriteKeyAt(t, world, 1, 5))
}

// spriteKeyAt は指定座標のタイルの SpriteKey を返す。
func spriteKeyAt(t *testing.T, world w.World, x, y consts.Tile) string {
	t.Helper()
	q := ecs.NewFilter3[gc.GridElement, gc.SpriteRender, gc.Tile](world.ECS).Query()
	for q.Next() {
		g, sr, _ := q.Get()
		if g.X == x && g.Y == y {
			key := sr.SpriteKey
			q.Close()
			return key
		}
	}
	require.Failf(t, "タイルが見つからない", "(%d,%d)", x, y)
	return ""
}

// TestRecalcAutotileInRect_隣のチャンクがまだ無い縁は作ったときの添字のまま は、矩形の外側の1マスにタイルが無いとき、縁のタイルを
// 外側が void のときと同じ添字に計算し、外側にタイルを足さないことを固定する
func TestRecalcAutotileInRect_隣のチャンクがまだ無い縁は作ったときの添字のまま(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnTile(world, "dirt", 0, 5, new(2))
	require.NoError(t, err)
	_, err = lifecycle.SpawnTile(world, "dirt", 1, 5, new(8))
	require.NoError(t, err)

	overworld.RecalcAutotileInRect(world, plane.Coord[consts.Tile]{X: -1, Y: 4}, plane.Coord[consts.Tile]{X: 3, Y: 7})

	got := map[consts.Tile]string{}
	for x := consts.Tile(-1); x <= 2; x++ {
		got[x] = spriteKeyAtOrEmpty(world, x, 5)
	}
	assert.Equal(t, map[consts.Tile]string{-1: "", 0: "dirt_loam_2", 1: "dirt_loam_8", 2: ""}, got)
}
