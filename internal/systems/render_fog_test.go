package systems

import (
	"fmt"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSceneFogAmount_マスの中心の距離で濃くなる(t *testing.T) {
	t.Parallel()
	fog := sceneFog{enabled: true, cx: 0.5, cy: 0.5, start: 28, end: 40}
	got := map[consts.Tile]float64{}
	for _, d := range []consts.Tile{0, 28, 34, 40, 50} {
		got[d] = fog.amount(plane.Coord[consts.Tile]{X: d})
	}
	assert.Equal(t, map[consts.Tile]float64{0: 0, 28: 0, 34: 0.5, 40: 1, 50: 1}, got)
	assert.Equal(t, 0.0, sceneFog{}.amount(plane.Coord[consts.Tile]{X: 100}), "霧が無ければ濃さは0")
}

func TestFogOf_地上でなければ霧をかけない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	fog, err := fogOf(world)
	require.NoError(t, err)
	assert.Equal(t, sceneFog{}, fog)
}

func TestFogOf_地上では日照の色で天候の視界の端に霧をかける(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		weather gc.WeatherKind
		radius  float64
	}{
		{gc.WeatherClear, 40},
		{gc.WeatherBlizzard, 12},
	} {
		t.Run(fmt.Sprint(tc.radius), func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 7}, "ash")
			require.NoError(t, err)
			query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
			query.EnsureSeamlessBand(world)
			query.GetWeather(world).Current = tc.weather
			query.GetGameTime(world).TotalTurns = gc.MidTurnAt(1, gc.TimeDay)
			day := world.Resources.CalendarDefs.TimesOfDay[gc.TimeDay]

			fog, err := fogOf(world)
			require.NoError(t, err)
			assert.Equal(t, sceneFog{
				enabled: true,
				color:   scaleCol(day.AmbientColor, day.Daylight),
				cx:      5.5,
				cy:      7.5,
				start:   tc.radius * fogStartRatio,
				end:     tc.radius,
			}, fog)
		})
	}
}

func TestSceneFogClip_霧の端より外のマスは描かない(t *testing.T) {
	t.Parallel()
	fog := sceneFog{enabled: true, cx: 0.5, cy: 0.5, start: 28, end: 40}
	all := func(*gc.GridElement) ([3]float64, bool, bool) { return [3]float64{1, 1, 1}, true, false }
	clipped := fog.clip(all)

	got := map[consts.Tile]bool{}
	for _, x := range []consts.Tile{0, 40, 41} {
		_, drawable, _ := clipped(&gc.GridElement{Coord: plane.Coord[consts.Tile]{X: x, Y: 0}})
		got[x] = drawable
	}
	assert.Equal(t, map[consts.Tile]bool{0: true, 40: true, 41: false}, got, "中心が霧の端の40以内なら描く")
	_, drawable, _ := sceneFog{}.clip(all)(&gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 100, Y: 0}})
	assert.True(t, drawable, "霧が無ければ遠くも描く")
}

func TestCollectFog_見えているマスに霧の濃さの不透明度で霧の色を重ねる(t *testing.T) {
	t.Parallel()
	fog := sceneFog{enabled: true, color: [3]float64{0.8, 0.8, 0.9}, cx: 0.5, cy: 0.5, start: 1, end: 3}
	view := spriteView{tile: 32, lo: plane.Coord[consts.Tile]{X: 0, Y: 0}, hi: plane.Coord[consts.Tile]{X: 3, Y: 0}}
	// 2のマスは見えていない記憶のマス
	visTint := func(g *gc.GridElement) ([3]float64, bool, bool) { return [3]float64{1, 1, 1}, true, g.X != 2 }

	// 0 と 1 のマスは霧の始まりより内側で、2 は記憶のマスなので重ねない
	assert.Equal(t, []spriteDraw{
		{atlas: whitePixel(), src: whitePixelRect, geo: fitRect(1, 1, 3, 0, 1, 1), tint: fog.color, alpha: 1, layer: drawLayerFog},
	}, collectFog(nil, view, fog, visTint))
	assert.Empty(t, collectFog(nil, view, sceneFog{}, visTint), "霧が無ければ重ねない")
}
