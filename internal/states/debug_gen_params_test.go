package states

import (
	"slices"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/dungeon"
	mapplanner "github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/overworld"
	gs "github.com/kijimaD/ruins/internal/systems"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNextStep_次に大きい段階へ進み一番上から最初へ戻る(t *testing.T) {
	t.Parallel()
	steps := []float64{0, 0.5, 1, 2}
	tests := []struct {
		name string
		cur  float64
		want float64
	}{
		{"段階の上なら次の段階", 0.5, 1},
		{"段階の間なら次に大きい段階", 1.5, 2},
		{"一番上なら最初", 2, 0},
		{"一番上より大きければ最初", 9, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, nextStep(steps, tt.cur))
		})
	}
}

func TestGenParamsChoices_選んだ項目の下書きを巡らせ適用で作り直しを求める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	draft := overworld.DefaultGenParams()
	run := func(label string) {
		choices := genParamsChoices(world, &draft)
		i := slices.IndexFunc(choices, func(c Choice) bool { return c.Label == label })
		require.NotEqual(t, -1, i, label)
		_, err := choices[i].Run(world)
		require.NoError(t, err)
	}

	run("Wide area loot multiplier: 1")
	run("Forest cell: 4")
	run("Forest cell: 6")

	choices := genParamsChoices(world, &draft)
	labels := make([]string, 0, len(choices))
	for _, c := range choices {
		labels = append(labels, c.Label)
	}
	assert.Equal(t, []string{
		"Wide area layer",
		"Wide area loot multiplier: 2", "Wide area enemy multiplier: 1", "Roadside range: 1", "Big phase mod: 3", "Forest cell: 8", "Lake cell: 3", "Spacing multiplier: 1",
		"Facility layer",
		"Facility loot multiplier: 1", "Facility enemy multiplier: 1",
		"Apply",
		"Apply and regenerate band", "Reset draft to defaults",
	}, labels)

	want := overworld.DefaultGenParams()
	want.WideArea.LootMultiplier, want.WideArea.ForestCell = 2, 8
	run("Apply and regenerate band")
	assert.Equal(t, &gc.StateChangeRequest{Payload: gc.DebugRegenerateBand{Params: want}}, lifecycle.ConsumeStateChange(world))

	run("Reset draft to defaults")
	assert.Equal(t, overworld.DefaultGenParams(), draft)
}

func TestDebug_作り直すイベントで帯の値を変えて作り直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	updates, draws, serr := gs.NewSchedule(world)
	require.NoError(t, serr)
	world.Schedule, world.Drawing = updates, draws
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 3), &overworld.NewGameParams{RunSeed: 5})
	require.NoError(t, drv.Start(world))

	p := overworld.DefaultGenParams()
	p.WideArea.LakeCell = 6
	require.NoError(t, lifecycle.RequestStateChange(world, gc.DebugRegenerateBandEvent(p)))
	st := &DungeonState{driver: drv}
	_, err := st.handleStateChangeRequest(world)
	require.NoError(t, err)

	assert.Equal(t, p, query.GetSeamlessBand(world).GenParams)
}
