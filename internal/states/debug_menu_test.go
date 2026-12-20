package states

import (
	"strings"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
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
	assert.Equal(t, []string{"Spawn items", "Body", "Enemies", "Props", "Time", "Weather", "Screens", "Messages", "Stages", "Diagnostics"}, headers)
	assert.True(t, choices[0].Header, "どの選択肢もいずれかの見出しの下に入る")
	for i, c := range choices {
		if c.Header {
			assert.Truef(t, i+1 < len(choices) && !choices[i+1].Header, "%s の下に選択肢が無い", c.Label)
		}
	}
}

func TestDebugChoices_日本語の設定でも英語で出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	draft := overworld.DefaultGenParams()
	labels := func() []string {
		choices := append(debugMenuChoices(world), genParamsChoices(world, &draft)...)
		out := make([]string, 0, len(choices))
		for _, c := range choices {
			out = append(out, c.Label)
		}
		return out
	}
	en := labels()

	query.GetUserSettings(world).Language = "ja"
	assert.Equal(t, en, labels())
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

func TestDebugToggleMonitor_モニターの表示を切り替える(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	require.NoError(t, debugToggleMonitor(world))
	assert.True(t, world.Resources.Config.ShowMonitor)
	require.NoError(t, debugToggleMonitor(world))
	assert.False(t, world.Resources.Config.ShowMonitor)
}
