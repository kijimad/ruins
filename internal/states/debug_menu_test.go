package states

import (
	"strings"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDebugMenuChoices_見出しで分ける(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	choices := debugMenuChoices(world)

	var headers []string
	for _, c := range choices {
		if c.Header {
			headers = append(headers, c.Label)
		}
	}
	assert.Equal(t, []string{"Items", "Body", "Enemies", "Props", "Time", "Weather", "Screens", "Messages", "Stages", "Debug"}, headers)
	assert.True(t, choices[0].Header, "どの選択肢もいずれかの見出しの下に入る")
	for i, c := range choices {
		if c.Header {
			assert.Truef(t, i+1 < len(choices) && !choices[i+1].Header, "%s の下に選択肢が無い", c.Label)
		}
	}
}

func TestDebugMenuChoices_天候を切り替える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetGameTime(world).TotalTurns = 1000

	var labels []string
	for _, c := range debugMenuChoices(world) {
		if strings.HasPrefix(c.Label, "Set weather: ") {
			labels = append(labels, c.Label)
			if c.Label == "Set weather: Blizzard" {
				_, err := c.Run(world)
				require.NoError(t, err)
			}
		}
	}

	assert.Equal(t, []string{"Set weather: Clear", "Set weather: Cloudy", "Set weather: Rain", "Set weather: Thunderstorm", "Set weather: Snow", "Set weather: Blizzard", "Set weather: Cold snap"}, labels)
	assert.Equal(t, gc.Weather{Current: gc.WeatherBlizzard, UntilTurn: consts.Turn(1000 + 1800)}, *query.GetWeather(world))
}

func TestDebugMenuChoices_乗り物の見出しと選択肢は地上でだけ行ごとに出す(t *testing.T) {
	t.Parallel()
	labels := func(world w.World) []string {
		var out []string
		for _, c := range debugMenuChoices(world) {
			if c.Label == "Vehicles" || strings.HasPrefix(c.Label, "Spawn vehicle: ") {
				out = append(out, c.Label)
			}
		}
		return out
	}
	underground := testutil.InitTestWorld(t)
	require.False(t, query.IsOnOverworld(underground), "前提: 地上にいない")
	overworldWorld := testutil.InitTestWorld(t)
	require.NoError(t, overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 3), &overworld.NewGameParams{RunSeed: 42}).Start(overworldWorld))

	assert.Equal(t, [][]string{nil, {"Vehicles", "Spawn vehicle: bicycle", "Spawn vehicle: cube"}}, [][]string{labels(underground), labels(overworldWorld)})
}

func TestSpawnVehicleNearPlayer_プレイヤーの東に乗り物を停める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)

	require.NoError(t, spawnVehicleNearPlayer(world, "cube"))

	assert.Equal(t, []plane.Coord[consts.Tile]{{X: 14, Y: 10}}, query.VehicleTiles(world))
	vehicles := query.VehiclesOnStage(world)
	require.Len(t, vehicles, 1)
	assert.True(t, world.Components.Deployed.Has(vehicles[0]), "停めた状態で出る")
}

func TestDebugToggleMonitor_モニターの表示を切り替える(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	require.NoError(t, debugToggleMonitor(world))
	assert.True(t, world.Resources.Config.ShowMonitor)
	require.NoError(t, debugToggleMonitor(world))
	assert.False(t, world.Resources.Config.ShowMonitor)
}
