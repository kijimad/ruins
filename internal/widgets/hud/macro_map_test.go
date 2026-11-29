package hud

import (
	"fmt"
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/loader"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestMacroMap(t *testing.T) *MacroMap {
	t.Helper()
	// フェイスは nil でよい。fakeCanvas は DrawText を記録するだけで実描画しないため、フェイスに
	// 触れない。本番の EbitenCanvas には loader 由来の非 nil フェイスが渡る
	return NewMacroMap(nil, nil, nil, Chrome{})
}

func TestMacroMap_Draw_無効なら何も描かない(t *testing.T) {
	t.Parallel()
	m := newTestMacroMap(t)
	m.enabled = false
	cv := &fakeCanvas{}

	m.Draw(cv, MacroMapData{
		Config: MacroMapConfig{Width: 150, Height: 150, CellPx: 10},
		Screen: ScreenDimensions{Width: 1024, Height: 768},
	})

	assert.Equal(t, 0, cv.roundedFills)
	assert.Empty(t, cv.texts)
	assert.Empty(t, cv.fillRects)
}

func TestMacroMap_Draw_帯がなければ地図を出さない(t *testing.T) {
	t.Parallel()
	m := newTestMacroMap(t)
	cv := &fakeCanvas{}

	m.Draw(cv, MacroMapData{
		HasBand: false,
		Config:  MacroMapConfig{Width: 150, Height: 150, CellPx: 10},
		Screen:  ScreenDimensions{Width: 1024, Height: 768},
	})

	assert.Equal(t, 0, cv.roundedFills, "帯が無ければ背景パネルも出さない")
	assert.Empty(t, cv.texts)
	assert.Empty(t, cv.fillRects)
}

func TestMacroMap_Draw_サイズ0なら背景パネルを描かない(t *testing.T) {
	t.Parallel()
	m := newTestMacroMap(t)
	cv := &fakeCanvas{}

	m.Draw(cv, MacroMapData{
		HasBand: true,
		Config:  MacroMapConfig{Width: 0, Height: 0, CellPx: 10},
		Screen:  ScreenDimensions{Width: 1024, Height: 768},
	})

	assert.Equal(t, 0, cv.roundedFills, "サイズ0のときは背景を敷かない")
}

func TestMacroMap_Draw_開放セルを塗り未開放は伏せる(t *testing.T) {
	t.Parallel()
	m := newTestMacroMap(t)
	cv := &fakeCanvas{}

	// 開放済み1セルと未開放1セルを並べる。MinGlyphPx を大きくして記号描画は避ける
	view := overworld.MacroView{
		Cells: [][]overworld.MacroCell{{
			{Glyph: '.', Discovered: true},
			{Glyph: '.', Discovered: false},
		}},
	}
	m.Draw(cv, MacroMapData{
		HasBand: true,
		View:    view,
		Config:  MacroMapConfig{Width: 150, Height: 150, MinGlyphPx: 999, CellPx: 10},
		Screen:  ScreenDimensions{Width: 1024, Height: 768},
	})

	assert.Equal(t, 1, cv.roundedFills, "背景パネルを描く")
	assert.Len(t, cv.fillRects, 1, "開放済みセルだけ塗り、未開放は伏せる")
}

func TestMacroMap_Draw_現在地は三角ポインタで描く(t *testing.T) {
	t.Parallel()
	m := newTestMacroMap(t)
	cv := &fakeCanvas{}

	view := overworld.MacroView{
		Cells:      [][]overworld.MacroCell{{{Glyph: '.', Discovered: true}}},
		PlayerCell: &consts.Coord[consts.Chunk]{X: 0, Y: 0},
	}
	m.Draw(cv, MacroMapData{
		HasBand:      true,
		View:         view,
		PlayerFacing: 0,
		Config:       MacroMapConfig{Width: 150, Height: 150, MinGlyphPx: 999, CellPx: 10},
		Screen:       ScreenDimensions{Width: 1024, Height: 768},
	})

	assert.Len(t, cv.triangles, 2, "現在地は上下対称の二色針(前方金・後方シルバー)で示す")
	assert.Empty(t, cv.strokeRects, "四角枠の現在地マーカーは描かない")
}

func TestDrawMapGrid_現在地ポインタは画面の上へ進む方角を指す(t *testing.T) {
	t.Parallel()

	// PlayerCell(0,0)・cell=20 なので中央は (10,10)
	const cell = 20
	cx, cy, fwd := 10.0, 10.0, playerMarkerTip*float64(cell)
	for o := range gc.CameraOrientCount {
		facing := gc.Orient(o)
		t.Run(fmt.Sprintf("Orient%d", o), func(t *testing.T) {
			t.Parallel()
			cv := &fakeCanvas{}
			view := overworld.MacroView{
				Cells:      [][]overworld.MacroCell{{{Glyph: '.', Discovered: true}}},
				PlayerCell: &consts.Coord[consts.Chunk]{X: 0, Y: 0},
			}
			DrawMapGrid(cv, view, MapGridStyle{CellPx: cell, MinGlyphPx: 999, PlayerFacing: facing})

			delta := gc.RotateScreenDir(gc.DirectionUp, facing.Yaw()).GetDelta()
			norm := math.Hypot(float64(delta.X), float64(delta.Y))
			require.Len(t, cv.triangles, 2, "前方と後方の2枚を描く")
			tip := cv.triangles[0][0]
			assert.InDelta(t, cx+fwd*float64(delta.X)/norm, float64(tip[0]), 1e-4)
			assert.InDelta(t, cy+fwd*float64(delta.Y)/norm, float64(tip[1]), 1e-4)
		})
	}
}

func TestDrawMapGrid_プレイヤー不在なら現在地ポインタを描かない(t *testing.T) {
	t.Parallel()
	cv := &fakeCanvas{}

	// PlayerCell を nil のままにする
	view := overworld.MacroView{
		Cells: [][]overworld.MacroCell{{{Glyph: '.', Discovered: true}}},
	}
	DrawMapGrid(cv, view, MapGridStyle{CellPx: 20, MinGlyphPx: 999})

	assert.Empty(t, cv.triangles, "プレイヤー不在なら現在地ポインタを描かない")
}

func TestDrawMapGrid_道を持つセルは接続方角ごとに線分を描く(t *testing.T) {
	t.Parallel()
	cv := &fakeCanvas{}

	// 4方角すべてに繋がる道を持つ開放済み1セル。プレイヤー不在・キューブ無しにして道だけを数える
	view := overworld.MacroView{
		Cells: [][]overworld.MacroCell{{{
			Glyph:      '.',
			Discovered: true,
			Road:       overworld.RoadN | overworld.RoadS | overworld.RoadE | overworld.RoadW,
		}}},
	}
	DrawMapGrid(cv, view, MapGridStyle{CellPx: 20, MinGlyphPx: 999})

	// セルの地色1つと、接続方角4つの道で計5つの矩形を塗る
	assert.Len(t, cv.fillRects, 5, "地色1つと4方角の道4つを描く")
}

func TestDrawMapLegend_種別ごとに色見本と名前を描く(t *testing.T) {
	t.Parallel()
	cv := &fakeCanvas{}
	raws := testutil.InitTestWorld(t).Resources.RawMaster

	glyphs := overworld.LegendGlyphs(raws)
	require.NotEmpty(t, glyphs)
	// フェイスは nil でよい。fakeCanvas は描画命令を記録するだけで実描画しない
	DrawMapLegend(cv, glyphs, func(msgid string) string { return msgid }, nil, nil, 100)

	assert.Len(t, cv.fillRects, len(glyphs), "種別ごとに色見本を1つ塗る")
	assert.Len(t, cv.texts, len(glyphs)*2)
}

func TestDrawMapGrid_極小セルでも道が消えない(t *testing.T) {
	t.Parallel()
	cv := &fakeCanvas{}

	// t = max(cell/5, 1) のクランプで、cell=3 でも太さ1pxの道が残る
	view := overworld.MacroView{
		Cells: [][]overworld.MacroCell{{{
			Glyph:      '.',
			Discovered: true,
			Road:       overworld.RoadN | overworld.RoadS | overworld.RoadE | overworld.RoadW,
		}}},
	}
	DrawMapGrid(cv, view, MapGridStyle{CellPx: 3, MinGlyphPx: 999})

	assert.Len(t, cv.fillRects, 5, "極小セルでも地色1つと4方角の道4つを描く")
}

func TestDrawMapGrid_キューブは縁取り付きの記号で描く(t *testing.T) {
	t.Parallel()
	cv := &fakeCanvas{}

	view := overworld.MacroView{
		Cells:     [][]overworld.MacroCell{{{Glyph: '.', Discovered: true}}},
		CubeCells: []consts.Coord[consts.Chunk]{{X: 0, Y: 0}},
	}
	DrawMapGrid(cv, view, MapGridStyle{CellPx: 20, MinGlyphPx: 999})

	cubes := 0
	for _, tc := range cv.texts {
		if tc.str == consts.IconCube {
			cubes++
		}
	}
	assert.Equal(t, 5, cubes, "キューブは縁取り4つと本体1つで計5回描く")
}

func TestMacroMap_Draw_キューブがいれば地図の下に名前とHPと燃料のゲージを描く(t *testing.T) {
	t.Parallel()
	res, err := loader.LoadUIResources()
	require.NoError(t, err)
	m := NewMacroMap(res.Text.BodyFace, res.Text.SmallFace, ebiten.NewImage(1, 1), Chrome{})
	cv := &fakeCanvas{}

	m.Draw(cv, MacroMapData{
		HasBand: true,
		View:    overworld.MacroView{Cells: [][]overworld.MacroCell{{{Glyph: '.', Discovered: false}}}},
		Config:  MacroMapConfig{Width: 150, Height: 150, MinGlyphPx: 999, CellPx: 10},
		Screen:  ScreenDimensions{Width: 1024, Height: 768},
		Cube:    CubeStatusData{Visible: true, Name: "Cube", HPRatio: 0.75, FuelRatio: 0.5},
	})

	names := make([]string, 0, len(cv.texts))
	for _, c := range cv.texts {
		names = append(names, c.str)
	}
	assert.Contains(t, names, "Cube", "名前を描く")
	require.Len(t, cv.tintedRects, 2, "HP ゲージと燃料ゲージの塗りを描く")
	hp, fuel := cv.tintedRects[0], cv.tintedRects[1]
	assert.Equal(t, []int{111, 74}, []int{hp.Dx(), fuel.Dx()}, "地図と同じ幅のゲージの枠の内側を充填率ぶん塗る")
	assert.Greater(t, hp.Min.Y, 150, "地図の下に置く")
	assert.Less(t, hp.Max.Y, fuel.Min.Y, "HP を燃料の上に置く")
}

func TestMacroMap_Draw_キューブがいなければ欄を出さない(t *testing.T) {
	t.Parallel()
	m := NewMacroMap(nil, nil, ebiten.NewImage(1, 1), Chrome{})
	cv := &fakeCanvas{}

	m.Draw(cv, MacroMapData{
		HasBand: true,
		View:    overworld.MacroView{Cells: [][]overworld.MacroCell{{{Glyph: '.', Discovered: false}}}},
		Config:  MacroMapConfig{Width: 150, Height: 150, MinGlyphPx: 999, CellPx: 10},
		Screen:  ScreenDimensions{Width: 1024, Height: 768},
	})

	assert.Empty(t, cv.tintedRects)
	assert.Empty(t, cv.texts)
}

func TestMacroMap_Draw_セルは等倍で描きパネルの中央に置く(t *testing.T) {
	t.Parallel()
	const screenW, panelW = 1024, 150
	panelMinX := screenW - theme.Space4 - panelW
	tests := []struct {
		name       string
		cols, rows int
		wantCell   int
		wantOffX   int
	}{
		{"列が少なくても引き伸ばさず中央に置く", 3, 1, 10, (panelW - 30) / 2},
		{"15列は等倍でパネルの幅いっぱい", 15, 1, 10, 0},
		{"幅に収まらない30列は縮める", 30, 1, 5, 0},
		{"高さに収まらない行数は縮める", 3, 30, 5, (panelW - 15) / 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cells := make([][]overworld.MacroCell, tt.rows)
			for y := range cells {
				cells[y] = make([]overworld.MacroCell, tt.cols)
				for x := range cells[y] {
					cells[y][x] = overworld.MacroCell{Glyph: '.', Discovered: true}
				}
			}
			cv := &fakeCanvas{}

			newTestMacroMap(t).Draw(cv, MacroMapData{
				HasBand: true,
				View:    overworld.MacroView{Cells: cells},
				Config:  MacroMapConfig{Width: panelW, Height: 150, MinGlyphPx: 999, CellPx: 10},
				Screen:  ScreenDimensions{Width: screenW, Height: 768},
			})

			require.Len(t, cv.fillRects, tt.cols*tt.rows)
			first := cv.fillRects[0]
			assert.Equal(t, tt.wantCell, first.Dx())
			assert.Equal(t, tt.wantOffX, first.Min.X-panelMinX)
		})
	}
}
