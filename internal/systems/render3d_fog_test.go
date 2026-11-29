package systems

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/render3d"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSceneFogAmount_床の上の距離で濃くなる(t *testing.T) {
	t.Parallel()
	fog := sceneFog{enabled: true, cx: 0.5, cz: 0.5, start: 28, end: 40}
	got := map[float64]float64{}
	for _, d := range []float64{0, 28, 34, 40, 50} {
		got[d] = fog.amount(render3d.At(0.5+d, 0, 0.5))
	}
	assert.Equal(t, map[float64]float64{0: 0, 28: 0, 34: 0.5, 40: 1, 50: 1}, got)
	assert.Equal(t, 0.5, fog.amount(render3d.At(0.5, 3, 34.5)), "高さは見ない")
}

func TestFogOf_地上でなければ霧をかけない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	fog, err := (&Render3DSystem{UseFOV: true}).fogOf(world)
	require.NoError(t, err)
	assert.Equal(t, sceneFog{}, fog)
	assert.Equal(t, 0.0, fog.amount(render3d.At(100, 0, 100)))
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
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 7}, "ash")
		require.NoError(t, err)
		query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
		query.EnsureSeamlessBand(world)
		query.GetWeather(world).Current = tc.weather
		query.GetGameTime(world).TotalTurns = 625
		day := world.Resources.CalendarDefs.TimesOfDay[gc.TimeDay]

		fog, err := (&Render3DSystem{UseFOV: true}).fogOf(world)
		require.NoError(t, err)
		assert.Equal(t, sceneFog{
			enabled: true,
			color:   scaleCol(day.AmbientColor, day.Daylight),
			cx:      5.5,
			cz:      7.5,
			start:   tc.radius * fogStartRatio,
			end:     tc.radius,
		}, fog)
	}
}
