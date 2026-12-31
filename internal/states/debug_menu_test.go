package states

import (
	"strings"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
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
	assert.Equal(t, []string{"Items", "Body", "Enemies", "Props", "Vehicles", "Time", "Weather", "Screens", "Messages", "Stages", "Debug"}, headers)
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

func TestDebugMenuChoices_乗り物の選択肢は地上の外でも出し今のステージに停める(t *testing.T) {
	t.Parallel()
	town := gc.NewDungeonStage(dungeon.DebugTownID, 1)
	world := testutil.InitTestWorld(t, testutil.WithCurrentStage(town))
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	require.False(t, query.IsOnOverworld(world), "前提: 地上にいない")
	var labels []string
	for _, c := range debugMenuChoices(world) {
		if c.Label == "Vehicles" || strings.HasPrefix(c.Label, "Spawn vehicle: ") {
			labels = append(labels, c.Label)
		}
		if c.Label == "Spawn vehicle: bicycle" {
			_, err := c.Run(world)
			require.NoError(t, err)
		}
	}

	vehicles := query.VehiclesOnStage(world)
	require.Len(t, vehicles, 1)
	parts := query.BodyFacilities(world, vehicles[0])
	assert.Equal(t, []any{[]string{"Vehicles", "Spawn vehicle: bicycle", "Spawn vehicle: test_van"}, town, 4, town}, []any{
		labels, world.Components.StageBound.Get(vehicles[0]).Key, len(parts), world.Components.StageBound.Get(parts[0]).Key,
	}, "デバッグ街でも乗り物と部品を今のステージに束ねて停める")
}

func TestSpawnVehicleNearPlayer_プレイヤーの東に乗り物を停める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)

	require.NoError(t, spawnVehicleNearPlayer(world, "test_van"))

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
