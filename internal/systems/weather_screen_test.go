package systems

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWeatherAt(t *testing.T) {
	t.Parallel()

	type drawn struct {
		Fall  gc.WeatherFall
		Flash gc.WeatherFlash
	}
	snow := drawn{Fall: gc.WeatherFall{Shape: rawschema.Flake, Count: 90, Speed: 1.2, Drift: 0.4, Veil: 0}}
	tests := []struct {
		name    string
		weather gc.WeatherKind
		shelter *rawschema.Shelter
		want    drawn
	}{
		{name: "屋外の雪は雪の粒が降る", weather: gc.WeatherSnow, want: snow},
		{name: "屋外の吹雪は幕もかける", weather: gc.WeatherBlizzard, want: drawn{Fall: gc.WeatherFall{Shape: rawschema.Flake, Count: 220, Speed: 3.5, Drift: 5, Veil: 0.25}}},
		{name: "屋外の雨は雨の筋が降る", weather: gc.WeatherRain, want: drawn{Fall: gc.WeatherFall{Shape: rawschema.Streak, Count: 70, Speed: 9, Drift: 1.5, Veil: 0}}},
		{name: "屋外の雷雨は斜めの筋と稲光", weather: gc.WeatherThunderstorm, want: drawn{Fall: gc.WeatherFall{Shape: rawschema.Streak, Count: 70, Speed: 14, Drift: 4, Veil: 0}, Flash: gc.WeatherFlash{Interval: 360, Strength: 0.6}}},
		{name: "屋外の寒波は何も降らない", weather: gc.WeatherColdSnap, want: drawn{}},
		{name: "屋内の雷雨は何も描かない", weather: gc.WeatherThunderstorm, shelter: new(rawschema.Indoor), want: drawn{}},
		{name: "半屋外の雪は何も降らない", weather: gc.WeatherSnow, shelter: new(rawschema.Partial), want: drawn{}},
		{name: "屋外と書いたマスの雪は雪の粒が降る", weather: gc.WeatherSnow, shelter: new(rawschema.Outdoor), want: snow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			at := consts.Coord[consts.Tile]{X: 5, Y: 5}
			_, err := lifecycle.SpawnPlayer(world, at, "ash")
			require.NoError(t, err)
			query.EnsureSeamlessBand(world)
			if tt.shelter != nil {
				tile := world.ECS.NewEntity()
				world.Components.GridElement.Add(tile, &gc.GridElement{Coord: at})
				world.Components.TileEnvironment.Add(tile, &gc.TileEnvironment{Shelter: *tt.shelter})
			}
			query.GetWeather(world).Current = tt.weather

			fall, flash := weatherAt(world)
			assert.Equal(t, tt.want, drawn{Fall: fall, Flash: flash})
		})
	}
}

func TestWeatherAt_遺跡の中は何も描かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	query.GetWeather(world).Current = gc.WeatherThunderstorm

	fall, flash := weatherAt(world)
	assert.Equal(t, gc.WeatherFall{}, fall)
	assert.Equal(t, gc.WeatherFlash{}, flash)
}

func TestWeatherAt_プレイヤーがいなければ何も描かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.EnsureSeamlessBand(world)
	query.GetWeather(world).Current = gc.WeatherSnow

	fall, flash := weatherAt(world)
	assert.Equal(t, gc.WeatherFall{}, fall)
	assert.Equal(t, gc.WeatherFlash{}, flash)
}

func TestFallPosition_進んだ分を画面で巻き戻す(t *testing.T) {
	t.Parallel()
	f := gc.WeatherFall{Speed: 10, Drift: -4}
	x0, y0, scale := fallPosition(3, 0, f, 100, 50)
	x, y, gotScale := fallPosition(3, 20, f, 100, 50)

	assert.Equal(t, scale, gotScale)
	assert.InDelta(t, wrap(x0-4*scale*20, 100), x, 1e-9)
	assert.InDelta(t, wrap(y0+10*scale*20, 50), y, 1e-9)
}

func TestFlashAmount_区切りごとに1度強く光りもう1度弱く光る(t *testing.T) {
	t.Parallel()
	f := gc.WeatherFlash{Interval: 360, Strength: 0.6}

	var lit []float64
	for frame := range 2 * f.Interval {
		if a := flashAmount(f, frame); a > 0 {
			lit = append(lit, a)
		}
	}
	assert.Equal(t, []float64{0.6, 0.6, 0.6, 0.3, 0.3, 0.3, 0.6, 0.6, 0.6, 0.3, 0.3, 0.3}, lit)
}

func TestFlashAmount_稲光の無い天候は光らない(t *testing.T) {
	t.Parallel()
	for frame := range 1000 {
		require.Zero(t, flashAmount(gc.WeatherFlash{}, frame))
	}
}

func TestSnapPixel(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []float64{0, 2, 4, 4}, []float64{snapPixel(1.9), snapPixel(2), snapPixel(4.1), snapPixel(5.99)})
}

func TestWrap(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []float64{3, 7, 0}, []float64{wrap(13, 10), wrap(-3, 10), wrap(20, 10)})
}
