package mapplanner

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
)

func TestCalculateAutoTileIndex(t *testing.T) {
	t.Parallel()

	const dirtTileType = "dirt"
	const floorTileType = "floor"

	// テスト用の5x5マップを作成
	width, height := consts.Tile(5), consts.Tile(5)
	metaPlan := &MetaPlan{
		Level: gc.Level{
			TileWidth:  width,
			TileHeight: height,
		},
		Tiles:     make([]rawschema.Tile, int(width)*int(height)),
		RawMaster: createTestRawMaster(t),
	}

	// 全体を非土タイル（Floor）で初期化
	for i := range metaPlan.Tiles {
		tile, err := raw.GetTile(*metaPlan.RawMaster, floorTileType)
		require.NoError(t, err, "床タイル生成エラー")
		metaPlan.Tiles[i] = tile
	}

	// 中央（2,2）を土タイルに設定
	centerIdx := metaPlan.Level.CoordToIndex(plane.Coord[consts.Tile]{X: consts.Tile(2), Y: consts.Tile(2)})
	dirtTile, err := raw.GetTile(*metaPlan.RawMaster, dirtTileType)
	require.NoError(t, err, "土タイル生成エラー")
	metaPlan.Tiles[centerIdx] = dirtTile

	// テストケース1: 孤立した土タイル
	autoTileIndex := metaPlan.CalculateAutoTileIndex(centerIdx, dirtTileType)
	assert.Equal(t, AutoTileIsolated, autoTileIndex, "孤立タイルの判定が間違っています")

	// テストケース2: 上に土タイルを追加（下だけが異なる状態）
	topIdx := metaPlan.Level.CoordToIndex(plane.Coord[consts.Tile]{X: consts.Tile(2), Y: consts.Tile(1)})
	topDirt, err := raw.GetTile(*metaPlan.RawMaster, dirtTileType)
	require.NoError(t, err, "土タイル生成エラー")
	metaPlan.Tiles[topIdx] = topDirt

	autoTileIndex = metaPlan.CalculateAutoTileIndex(centerIdx, dirtTileType)

	// デバッグ情報を出力
	up := metaPlan.UpTile(centerIdx).Name == dirtTileType
	down := metaPlan.DownTile(centerIdx).Name == dirtTileType
	left := metaPlan.LeftTile(centerIdx).Name == dirtTileType
	right := metaPlan.RightTile(centerIdx).Name == dirtTileType
	t.Logf("デバッグ: 上=%t, 下=%t, 左=%t, 右=%t, ビットマスク=%d", up, down, left, right, int(autoTileIndex))

	assert.Equal(t, AutoTileUp, autoTileIndex, "上だけが同じタイルの判定が間違っています")

	// テストケース3: 右にも土タイルを追加（下左が異なる状態）
	rightIdx := metaPlan.Level.CoordToIndex(plane.Coord[consts.Tile]{X: consts.Tile(3), Y: consts.Tile(2)})
	rightDirt, err := raw.GetTile(*metaPlan.RawMaster, dirtTileType)
	require.NoError(t, err, "土タイル生成エラー")
	metaPlan.Tiles[rightIdx] = rightDirt

	autoTileIndex = metaPlan.CalculateAutoTileIndex(centerIdx, dirtTileType)
	assert.Equal(t, AutoTileUpRight, autoTileIndex, "上右が同じタイルの判定が間違っています")

	// テストケース4: 全方向に土タイルを配置（中央タイル）
	bottomIdx := metaPlan.Level.CoordToIndex(plane.Coord[consts.Tile]{X: consts.Tile(2), Y: consts.Tile(3)})
	leftIdx := metaPlan.Level.CoordToIndex(plane.Coord[consts.Tile]{X: consts.Tile(1), Y: consts.Tile(2)})
	bottomDirt, err := raw.GetTile(*metaPlan.RawMaster, dirtTileType)
	require.NoError(t, err, "土タイル生成エラー")
	leftDirt, err := raw.GetTile(*metaPlan.RawMaster, dirtTileType)
	require.NoError(t, err, "土タイル生成エラー")
	metaPlan.Tiles[bottomIdx] = bottomDirt
	metaPlan.Tiles[leftIdx] = leftDirt

	autoTileIndex = metaPlan.CalculateAutoTileIndex(centerIdx, dirtTileType)
	assert.Equal(t, AutoTileCenter, autoTileIndex, "中央タイルの判定が間違っています")
}

func TestAutoTileBits_各方向が独立したビットに対応する(t *testing.T) {
	t.Parallel()

	// 上1・右2・下4・左8 の割り当てを1方向ずつ立てて固定する。_15 のような対称値では方向の
	// 取り違えを検知できないため、各方向を単独および非対称な組で突く。
	assert.Equal(t, AutoTileIsolated, AutoTileBits(false, false, false, false), "無接続")
	assert.Equal(t, AutoTileUp, AutoTileBits(true, false, false, false), "上だけ")
	assert.Equal(t, AutoTileRight, AutoTileBits(false, true, false, false), "右だけ")
	assert.Equal(t, AutoTileDown, AutoTileBits(false, false, true, false), "下だけ")
	assert.Equal(t, AutoTileLeft, AutoTileBits(false, false, false, true), "左だけ")
	assert.Equal(t, AutoTileUpRight, AutoTileBits(true, true, false, false), "上右")
	assert.Equal(t, AutoTileDownLeft, AutoTileBits(false, false, true, true), "下左")
	assert.Equal(t, AutoTileUpDownRight, AutoTileBits(true, true, true, false), "上右下")
	assert.Equal(t, AutoTileCenter, AutoTileBits(true, true, true, true), "全接続")
}

func TestAutoTileIndexString(t *testing.T) {
	t.Parallel()

	testCases := []struct {
		index    AutoTileIndex
		expected string
	}{
		{AutoTileIsolated, "Isolated"},
		{AutoTileUp, "Up"},
		{AutoTileRight, "Right"},
		{AutoTileUpRight, "UpRight"},
		{AutoTileDown, "Down"},
		{AutoTileVertical, "Vertical"},
		{AutoTileDownRight, "DownRight"},
		{AutoTileUpDownRight, "UpDownRight"},
		{AutoTileLeft, "Left"},
		{AutoTileUpLeft, "UpLeft"},
		{AutoTileHorizontal, "Horizontal"},
		{AutoTileUpLeftRight, "UpLeftRight"},
		{AutoTileDownLeft, "DownLeft"},
		{AutoTileUpDownLeft, "UpDownLeft"},
		{AutoTileDownLeftRight, "DownLeftRight"},
		{AutoTileCenter, "Center"},
	}

	for _, tc := range testCases {
		actual := tc.index.String()
		assert.Equal(t, tc.expected, actual, "AutoTileIndex.String()が間違っています。インデックス: %d", int(tc.index))
	}
}

func TestIsValidIndex(t *testing.T) {
	t.Parallel()

	// 3x3のテストマップ
	metaPlan := &MetaPlan{
		Tiles: make([]rawschema.Tile, 9), // 3x3 = 9タイル
	}

	testCases := []struct {
		idx      gc.TileIdx
		expected bool
	}{
		{gc.TileIdx(0), true},    // 有効な最小インデックス
		{gc.TileIdx(8), true},    // 有効な最大インデックス
		{gc.TileIdx(4), true},    // 有効な中央インデックス
		{gc.TileIdx(-1), false},  // 無効な負のインデックス
		{gc.TileIdx(9), false},   // 無効な範囲外インデックス
		{gc.TileIdx(100), false}, // 無効な大きすぎるインデックス
	}

	for _, tc := range testCases {
		actual := metaPlan.IsValidIndex(tc.idx)
		assert.Equal(t, tc.expected, actual, "IsValidIndex(%d)が間違っています", int(tc.idx))
	}
}

// createTestRawMaster はテスト用のrawマスターを作成する
func createTestRawMaster(t *testing.T) *rawschema.Raws {
	t.Helper()

	rawData := `
[[Tiles]]
Id = "floor"
Name = "floor"
Description = "床タイル"

[[Tiles]]
Id = "dirt"
Name = "dirt"
Description = "土タイル"

[[Tiles]]
Id = "wall"
Name = "wall"
Description = "壁タイル"

[[Tiles]]
Id = "void"
Name = "void"
Description = "暗闇"
`

	raws, err := raw.DecodeRaws(rawData)
	require.NoError(t, err)

	return &raws
}
