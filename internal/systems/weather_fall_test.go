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

func TestFallingAt(t *testing.T) {
	t.Parallel()

	snow := gc.WeatherFall{Shape: rawschema.Flake, Count: 220, Speed: 1.2, Drift: 0.4, Veil: 0}
	tests := []struct {
		name    string
		weather gc.WeatherKind
		shelter *rawschema.Shelter
		want    gc.WeatherFall
	}{
		{name: "屋外の雪は雪の粒が降る", weather: gc.WeatherSnow, want: snow},
		{name: "屋外の吹雪は幕もかける", weather: gc.WeatherBlizzard, want: gc.WeatherFall{Shape: rawschema.Flake, Count: 500, Speed: 3.5, Drift: 5, Veil: 0.25}},
		{name: "屋外の雨は雨の筋が降る", weather: gc.WeatherRain, want: gc.WeatherFall{Shape: rawschema.Streak, Count: 160, Speed: 9, Drift: 1.5, Veil: 0}},
		{name: "屋外の寒波は何も降らない", weather: gc.WeatherColdSnap, want: gc.WeatherFall{}},
		{name: "屋内の雪は何も降らない", weather: gc.WeatherSnow, shelter: new(rawschema.Indoor), want: gc.WeatherFall{}},
		{name: "半屋外の雪は何も降らない", weather: gc.WeatherSnow, shelter: new(rawschema.Partial), want: gc.WeatherFall{}},
		{name: "屋外と書いたマスの雪は雪の粒が降る", weather: gc.WeatherSnow, shelter: new(rawschema.Outdoor), want: snow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			at := consts.Coord[consts.Tile]{X: 5, Y: 5}
			_, err := lifecycle.SpawnPlayer(world, at, "ash")
			require.NoError(t, err)
			if tt.shelter != nil {
				tile := world.ECS.NewEntity()
				world.Components.GridElement.Add(tile, &gc.GridElement{Coord: at})
				world.Components.TileEnvironment.Add(tile, &gc.TileEnvironment{Shelter: *tt.shelter})
			}
			query.GetWeather(world).Current = tt.weather

			assert.Equal(t, tt.want, fallingAt(world))
		})
	}
}

func TestFallingAt_プレイヤーがいなければ何も降らない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetWeather(world).Current = gc.WeatherSnow

	assert.Equal(t, gc.WeatherFall{}, fallingAt(world))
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

func TestWrap(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []float64{3, 7, 0}, []float64{wrap(13, 10), wrap(-3, 10), wrap(20, 10)})
}
