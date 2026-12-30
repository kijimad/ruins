package states

import (
	"slices"
	"strings"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/testutil"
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

func TestDebugMenuChoices_地上で乗り物をプレイヤーの近くに停める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	require.NoError(t, overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 3), &overworld.NewGameParams{RunSeed: 42}).Start(world))
	_, ok := query.ActiveCube(world)
	require.False(t, ok, "前提: 新規開始ではキューブが無い")

	var labels []string
	for _, c := range debugMenuChoices(world) {
		if strings.HasPrefix(c.Label, "Spawn vehicle: ") {
			labels = append(labels, c.Label)
			_, err := c.Run(world)
			require.NoError(t, err)
		}
	}

	assert.Equal(t, []string{"Spawn vehicle: cube"}, labels)
	cube, ok := query.ActiveCube(world)
	require.True(t, ok)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	pc := world.Components.GridElement.Get(player).Coord
	seat := world.Components.GridElement.Get(cube).Coord
	assert.Equal(t, []bool{true, false, true}, []bool{
		world.Components.Deployed.Has(cube),
		slices.Contains(query.BodyTiles(world, cube), pc),
		max(plane.Abs(seat.X-pc.X-debugVehicleOffset), plane.Abs(seat.Y-pc.Y)) <= debugVehicleReach,
	}, "停めた状態で、車体はプレイヤーに掛からず、探し始めた所から探す輪の内にある")
}

func TestDebugMenuChoices_乗り物の選択肢は地上でだけ出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	require.False(t, query.IsOnOverworld(world), "前提: 地上にいない")

	var labels []string
	for _, c := range debugMenuChoices(world) {
		if strings.HasPrefix(c.Label, "Spawn vehicle: ") {
			labels = append(labels, c.Label)
		}
	}

	assert.Equal(t, []string(nil), labels)
}

func TestDebugToggleMonitor_モニターの表示を切り替える(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	require.NoError(t, debugToggleMonitor(world))
	assert.True(t, world.Resources.Config.ShowMonitor)
	require.NoError(t, debugToggleMonitor(world))
	assert.False(t, world.Resources.Config.ShowMonitor)
}
