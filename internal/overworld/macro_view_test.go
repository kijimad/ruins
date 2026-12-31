package overworld

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBuildMacroView_北進帯は絶対チャンク行をnorthIndexでずらす は、北進した帯で toCell が
// タイル行を northIndex ぶんずらして絶対チャンク行へ移し、プレイヤー中心の縦窓へ正しく落とすことを固定する。
// 表示範囲外のマーカーを落とす分岐も northIndex 込みで押さえる。
func TestBuildMacroView_北進帯は絶対チャンク行をnorthIndexでずらす(t *testing.T) {
	t.Parallel()

	const chunkW, chunkH consts.Tile = 10, 10
	const northIndex consts.Chunk = 2
	// プレイヤーは帯ローカル (5,5) すなわちチャンク列0。絶対チャンク行 = 0 - northIndex = -2
	player := plane.Coord[consts.Tile]{X: 5, Y: 5}
	centerRow := consts.Chunk(int(player.Y)/int(chunkH)) - northIndex // -2
	area := PlayerCenteredRange(centerRow, 3, 1)                      // OriginY=-3, Rows=3, Cols=3
	// 表示範囲外の乗り物。ずっと南のチャンクに置く
	vehicles := []plane.Coord[consts.Tile]{{X: 5, Y: 95}}
	view := BuildMacroView(testutil.InitTestWorld(t).Resources.RawMaster, 1, northIndex, 0, chunkW, chunkH, area, player, true, vehicles, nil, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)

	require.Len(t, view.Cells, 3, "窓は 2*radius+1 行")
	require.Len(t, view.Cells[0], 3, "窓は cols 列")
	// northIndex ずらしを含めてプレイヤーは窓ローカルの中央行・列0へ来る
	assert.Equal(t, &plane.Coord[consts.Chunk]{X: 0, Y: 1}, view.PlayerCell, "プレイヤーが中央行へ来る")
	assert.Empty(t, view.VehicleCells, "表示範囲外の乗り物は落とす")
}

func TestFullBandRange_帯全体に南北の余白を足す(t *testing.T) {
	t.Parallel()
	area := FullBandRange(10, 4, 3)
	assert.Equal(t, consts.Chunk(0), area.OriginX, "表示範囲の左端は帯左端の0")
	assert.Equal(t, consts.Chunk(4), area.Cols, "列数は帯の有界幅そのまま")
	assert.Equal(t, -10-MacroMargin, area.OriginY, "表示範囲の上端は北進位置から余白ぶん北。北は -Y")
	assert.Equal(t, 3+2*MacroMargin, area.Rows, "行数は帯高に南北の余白を足す")
}

func TestBuildMacroView_表示範囲の格子とマーカーを表示範囲ローカルへ組む(t *testing.T) {
	t.Parallel()
	// eastIndex=0, 1チャンク=10タイル。表示範囲は絶対列0から3列×2行
	area := MacroRange{OriginX: 0, Cols: 3, Rows: 2}
	player := plane.Coord[consts.Tile]{X: 15, Y: 5}        // チャンク(1,0)
	vehicles := []plane.Coord[consts.Tile]{{X: 25, Y: 12}} // チャンク(2,1)
	view := BuildMacroView(testutil.InitTestWorld(t).Resources.RawMaster, 1, 0, 0, 10, 10, area, player, true, vehicles, nil, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)

	assert.Len(t, view.Cells, 2, "行数は表示範囲の Rows")
	assert.Len(t, view.Cells[0], 3, "列数は表示範囲の Cols")
	assert.Equal(t, &plane.Coord[consts.Chunk]{X: 1, Y: 0}, view.PlayerCell, "プレイヤーは表示範囲ローカル(1,0)")
	assert.Equal(t, []plane.Coord[consts.Chunk]{{X: 2, Y: 1}}, view.VehicleCells, "乗り物は表示範囲ローカル(2,1)")
	assert.False(t, view.Cells[0][0].Discovered, "discovered が nil なら何も開放されずフォグになる")
}

func TestBuildMacroView_現在地と重なる乗り物は落とす(t *testing.T) {
	t.Parallel()
	// 1チャンク=10タイル。プレイヤーと乗り物が同じチャンク(1,0)に居る
	area := MacroRange{OriginX: 0, Cols: 3, Rows: 2}
	player := plane.Coord[consts.Tile]{X: 15, Y: 5}
	vehicles := []plane.Coord[consts.Tile]{
		{X: 15, Y: 5},  // チャンク(1,0)。プレイヤーと重なるので落とす
		{X: 25, Y: 12}, // チャンク(2,1)。重ならないので残す
	}
	view := BuildMacroView(testutil.InitTestWorld(t).Resources.RawMaster, 1, 0, 0, 10, 10, area, player, true, vehicles, nil, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)

	assert.Equal(t, &plane.Coord[consts.Chunk]{X: 1, Y: 0}, view.PlayerCell)
	assert.Equal(t, []plane.Coord[consts.Chunk]{{X: 2, Y: 1}}, view.VehicleCells, "現在地セルの乗り物は落とし、向きポインタだけ見せる")
}

func TestBuildMacroView_フォグは探索済みチャンクだけ開放する(t *testing.T) {
	t.Parallel()
	area := MacroRange{OriginX: 0, Cols: 3, Rows: 1}
	// 絶対チャンク(1,0)だけ開放済みにする
	discovered := map[plane.Coord[consts.Chunk]]bool{{X: 1, Y: 0}: true}
	view := BuildMacroView(testutil.InitTestWorld(t).Resources.RawMaster, 1, 0, 0, 10, 10, area, plane.Coord[consts.Tile]{}, false, nil, discovered, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)

	assert.False(t, view.Cells[0][0].Discovered, "未探索チャンクは伏せる")
	assert.True(t, view.Cells[0][1].Discovered, "探索済みチャンクは開放する")
	assert.False(t, view.Cells[0][2].Discovered, "未探索チャンクは伏せる")
}

func TestBuildMacroView_道の接続方角をセルに埋める(t *testing.T) {
	t.Parallel()
	const runSeed uint64 = 12345
	const rows consts.Chunk = 9
	// 複数の枠を覆う表示範囲なら街道が必ず通る。道セルは Road のビットが立つ
	area := MacroRange{OriginX: 0, Cols: 3 * placementOf(testutil.InitTestWorld(t).Resources.RawMaster, rawschema.PointFeatureKindSettlement, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea).Spacing, Rows: rows}
	view := BuildMacroView(testutil.InitTestWorld(t).Resources.RawMaster, runSeed, 0, 0, 10, 10, area, plane.Coord[consts.Tile]{}, false, nil, nil, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)

	found := false
	for _, row := range view.Cells {
		for _, cell := range row {
			if cell.Road.Any() {
				found = true
				assert.Zero(t, cell.Road&^(RoadN|RoadS|RoadE|RoadW), "未定義ビットは立たない")
			}
		}
	}
	assert.True(t, found, "複数の枠を覆う表示範囲には道セルがある")
}

func TestBuildMacroView_表示範囲外のマーカーは落とす(t *testing.T) {
	t.Parallel()
	area := MacroRange{OriginX: 0, Cols: 2, Rows: 1}
	player := plane.Coord[consts.Tile]{X: 55, Y: 5} // チャンク(5,0)。表示範囲の外
	view := BuildMacroView(testutil.InitTestWorld(t).Resources.RawMaster, 1, 0, 0, 10, 10, area, player, true, []plane.Coord[consts.Tile]{{X: 99, Y: 99}}, nil, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)

	assert.Nil(t, view.PlayerCell, "表示範囲外のプレイヤーは現在地なし")
	assert.Empty(t, view.VehicleCells, "表示範囲外の乗り物は載せない")
}

func TestBuildMacroView_プレイヤー不在なら現在地なし(t *testing.T) {
	t.Parallel()
	area := MacroRange{OriginX: 0, Cols: 2, Rows: 1}
	view := BuildMacroView(testutil.InitTestWorld(t).Resources.RawMaster, 1, 0, 0, 10, 10, area, plane.Coord[consts.Tile]{}, false, nil, nil, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)

	assert.Nil(t, view.PlayerCell, "プレイヤー不在なら現在地なし")
}

func TestMacroView_MarkNests_スポナーのあるチャンクを巣の記号にして開放する(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	area := MacroRange{OriginX: 0, OriginY: 0, Cols: 3, Rows: 2}
	view := BuildMacroView(raws, 1, 0, 0, 10, 10, area, plane.Coord[consts.Tile]{}, false, nil, nil, DefaultGenParams(raws).WideArea)
	before := view.Cells[0][0]

	view.MarkNests(raws, 0, 10, 10, area, []NestMark{{Tile: plane.Coord[consts.Tile]{X: 25, Y: 15}, Facility: "nest"}, {Tile: plane.Coord[consts.Tile]{X: 99, Y: 99}, Facility: "nest"}})

	got := view.Cells[1][2]
	assert.Equal(t, []any{'&', true, true}, []any{got.Glyph, got.HasColor, got.Discovered}, "スポナーのチャンクは巣の記号で開放する")
	assert.Equal(t, before, view.Cells[0][0], "ほかのチャンクは変えない")
}

func TestMacroView_Legend_開放済みのチャンクに出ている記号だけを凡例の順に返す(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	view := MacroView{Cells: [][]MacroCell{
		{{Glyph: 'h', Discovered: true}, {Glyph: '.', Discovered: true}},
		{{Glyph: 'h', Discovered: true}, {Glyph: 'S', Discovered: false}},
	}}
	legend := view.Legend(raws)
	got := make([]rune, 0, len(legend))
	for _, g := range legend {
		got = append(got, g.Label)
	}
	assert.Equal(t, []rune{'.', 'h'}, got)
}
