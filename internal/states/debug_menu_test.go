package states

import (
	"errors"
	"strings"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/rawschema"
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
	assert.Equal(t, []string{"Spawn items", "Body", "Enemies", "Props", "Time", "Weather", "Screens", "Messages", "Stages", "Diagnostics"}, headers)
	assert.True(t, choices[0].Header, "どの選択肢もいずれかの見出しの下に入る")
	for i, c := range choices {
		if c.Header {
			assert.Truef(t, i+1 < len(choices) && !choices[i+1].Header, "%s の下に選択肢が無い", c.Label)
		}
	}
}

func TestDebugMenuChoices_日本語の設定でも英語で出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	labels := func() []string {
		choices := debugMenuChoices(world)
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

func TestDebugReloadRaws_読み直したrawに入れ替え帯をその生成の調整値で作り直すよう求める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	require.NoError(t, overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 1, 3), &overworld.NewGameParams{RunSeed: 5}).Start(world))
	rw := world.Resources.RawMaster
	gen := *rw.OverworldGen
	gen.WideArea.LakeCell = 6
	rw.OverworldGen = &gen

	require.NoError(t, debugReloadRaws(func() (rawschema.Raws, error) { return rw, nil })(world))

	assert.Equal(t, &gen, world.Resources.RawMaster.OverworldGen)
	want := overworld.DefaultGenParams(rw)
	assert.Equal(t, &gc.StateChangeRequest{Payload: gc.DebugRegenerateBand{Params: want}}, lifecycle.ConsumeStateChange(world))
	assert.Equal(t, []string{"Reloaded raw.toml."}, query.GetGameLog(world).GetRecent(1))
}

func TestDebugReloadRaws_地上でなければrawを入れ替え作り直しは求めず地上で効くと伝える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	rw := world.Resources.RawMaster
	gen := *rw.OverworldGen
	gen.WideArea.LakeCell = 6
	rw.OverworldGen = &gen

	require.NoError(t, debugReloadRaws(func() (rawschema.Raws, error) { return rw, nil })(world))

	assert.Equal(t, &gen, world.Resources.RawMaster.OverworldGen)
	assert.Nil(t, lifecycle.ConsumeStateChange(world))
	assert.Equal(t, []string{"Reloaded raw.toml.", "Generation params take effect when reloaded on the overworld."}, query.GetGameLog(world).GetRecent(2))
}

func TestDebugReloadRaws_読めないか生成の調整値が使えなければrawを変えず作り直しも求めない(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		load func(rawschema.Raws) (rawschema.Raws, error)
	}{
		{"読めない", func(rawschema.Raws) (rawschema.Raws, error) { return rawschema.Raws{}, errors.New("broken") }},
		{"生成の調整値の表が無い", func(rw rawschema.Raws) (rawschema.Raws, error) {
			rw.OverworldGen = nil
			return rw, nil
		}},
		{"生成の調整値が使えない", func(rw rawschema.Raws) (rawschema.Raws, error) {
			gen := *rw.OverworldGen
			gen.WideArea.BigPhaseMod = 0
			rw.OverworldGen = &gen
			return rw, nil
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			require.NoError(t, overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 1, 3), &overworld.NewGameParams{RunSeed: 5}).Start(world))
			before := world.Resources.RawMaster

			require.NoError(t, debugReloadRaws(func() (rawschema.Raws, error) { return tt.load(before) })(world))

			assert.Equal(t, before, world.Resources.RawMaster)
			assert.Nil(t, lifecycle.ConsumeStateChange(world))
			assert.Equal(t, []string{"Failed to reload raw.toml. See the log for the reason."}, query.GetGameLog(world).GetRecent(1))
		})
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

func TestDebugToggleMonitor_モニターの表示を切り替える(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	require.NoError(t, debugToggleMonitor(world))
	assert.True(t, world.Resources.Config.ShowMonitor)
	require.NoError(t, debugToggleMonitor(world))
	assert.False(t, world.Resources.Config.ShowMonitor)
}
