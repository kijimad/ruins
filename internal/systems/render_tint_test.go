package systems

import (
	"image/color"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
)

// TestSampleOf はタイル描画情報から明るさと色のサンプルを起こす分岐を固定する。
// Draw を通さず、Darkness の明るさ反映と可視/記憶/未探索の分岐を単体で検証する。
func TestSampleOf(t *testing.T) {
	t.Parallel()

	t.Run("可視はDarknessを明るさへ反映する", func(t *testing.T) {
		t.Parallel()
		s, drawable, visible := sampleOf(TileRenderVisible{Darkness: 0.3})
		assert.InDelta(t, 0.7, s.brightness, 1e-9, "brightness = 1 - Darkness")
		assert.True(t, drawable)
		assert.True(t, visible)
		assert.Equal(t, [3]float64{1, 1, 1}, s.color, "無色の光源は白のまま")
	})

	t.Run("可視の光源色は最大成分で正規化して色味だけ返す", func(t *testing.T) {
		t.Parallel()
		s, _, _ := sampleOf(TileRenderVisible{LightColor: color.RGBA{R: 255, G: 128, B: 0, A: 255}})
		assert.InDelta(t, 1.0, s.color[0], 1e-9)
		assert.InDelta(t, 128.0/255, s.color[1], 1e-9)
		assert.InDelta(t, 0.0, s.color[2], 1e-9)
	})

	t.Run("記憶は描画可だが可視ではない", func(t *testing.T) {
		t.Parallel()
		s, drawable, visible := sampleOf(TileRenderRemembered{Darkness: 0.75})
		assert.InDelta(t, 0.25, s.brightness, 1e-9)
		assert.True(t, drawable)
		assert.False(t, visible)
		assert.Equal(t, [3]float64{1, 1, 1}, s.color, "記憶は光源色を持たない。セピアは描くときに色行列で染める")
	})

	t.Run("未探索は描画しない", func(t *testing.T) {
		t.Parallel()
		_, drawable, visible := sampleOf(nil)
		assert.False(t, drawable)
		assert.False(t, visible)
	})
}

// TestLightSample_overbrightとtint はフィルタ列の合成を固定する。
// 明るさを持ち上げてから色に掛け、乗算色を作ることを検証する。
func TestLightSample_overbrightとtint(t *testing.T) {
	t.Parallel()

	s := lightSample{brightness: 0.7, color: [3]float64{1, 1, 1}}.overbright(1.3)
	assert.InDelta(t, 0.91, s.brightness, 1e-9, "brightness *= boost")
	tint := s.tint()
	assert.InDelta(t, 0.91, tint[0], 1e-9, "tint = 色 × 明るさ")
	assert.InDelta(t, 0.91, tint[2], 1e-9)
}

// TestNormalizeLight は光源色の正規化と、無効時に白へフォールバックすることを固定する。
func TestNormalizeLight(t *testing.T) {
	t.Parallel()
	t.Run("最大成分で正規化し色味だけ残す", func(t *testing.T) {
		t.Parallel()
		got := normalizeLight(color.RGBA{R: 255, G: 128, B: 0, A: 255})
		assert.InDelta(t, 1.0, got[0], 1e-9)
		assert.InDelta(t, 128.0/255, got[1], 1e-9)
		assert.InDelta(t, 0.0, got[2], 1e-9)
	})
	t.Run("アルファ0は白を返す", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, [3]float64{1, 1, 1}, normalizeLight(color.RGBA{R: 255, A: 0}))
	})
	t.Run("黒は白を返す", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, [3]float64{1, 1, 1}, normalizeLight(color.RGBA{A: 255}))
	})
}

func TestVisTintFunc_受ける環境光が強いタイルだけを持ち上げる(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	outdoor := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}}
	indoor := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 0}}
	unlit := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 2, Y: 0}}
	vs := query.GetVisionState(world)
	vs.VisibleTiles = map[gc.GridElement]bool{outdoor: true, indoor: true, unlit: true}
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	vs.LightSourceCache = map[gc.GridElement]gc.LightInfo{
		outdoor: {Color: white, Ambient: 0.95},
		indoor:  {Color: white, Ambient: shelteredAmbient(0.95, 25)},
	}

	tintOf := visTintFunc(world)
	got, _, _ := tintOf(&outdoor)
	assert.InDeltaSlice(t, []float64{1 + dayOverbrightMax, 1 + dayOverbrightMax, 1 + dayOverbrightMax}, got[:], 1e-9)
	got, _, _ = tintOf(&indoor)
	assert.InDeltaSlice(t, []float64{1, 1, 1}, got[:], 1e-9)
	got, _, _ = tintOf(&unlit)
	brightness := 1 - float64(DarknessVisible)
	assert.InDeltaSlice(t, []float64{brightness, brightness, brightness}, got[:], 1e-9, "光の情報が無いタイルは底上げを受けない")
}

func TestWithSelfMinBrightness(t *testing.T) {
	t.Parallel()
	got := [][3]float64{
		withSelfMinBrightness([3]float64{0.8, 0.4, 0.2}),
		withSelfMinBrightness([3]float64{0.3, 0.15, 0.6}),
		withSelfMinBrightness([3]float64{0.2, 0.1, 0.05}),
		withSelfMinBrightness([3]float64{0, 0, 0}),
	}
	want := [][3]float64{
		{0.8, 0.4, 0.2},
		{0.3, 0.15, 0.6},
		{0.6, 0.3, 0.15},
		{0.6, 0.6, 0.6},
	}
	for i := range want {
		assert.InDeltaSlice(t, want[i][:], got[i][:], 1e-9)
	}
}
