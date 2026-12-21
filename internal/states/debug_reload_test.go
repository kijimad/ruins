package states

import (
	"errors"
	"testing"

	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/rawschema"
	gs "github.com/kijimaD/ruins/internal/systems"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReloadRaws_地上ならrawを入れ替え帯をその生成の調整値で作り直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	updates, draws, serr := gs.NewSchedule(world)
	require.NoError(t, serr)
	world.Schedule, world.Drawing = updates, draws
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 3), &overworld.NewGameParams{RunSeed: 5})
	require.NoError(t, drv.Start(world))
	require.NoError(t, world.Schedule.Run(world, w.PassRefocus))
	rw := world.Resources.RawMaster
	gen := *rw.OverworldGen
	gen.WideArea.LakeCell = 6
	rw.OverworldGen = &gen

	st := &DungeonState{driver: drv}
	require.NoError(t, st.reloadRaws(world, func() (rawschema.Raws, error) { return rw, nil }))

	assert.Equal(t, &gen, world.Resources.RawMaster.OverworldGen)
	assert.Equal(t, overworld.DefaultGenParams(rw), query.GetSeamlessBand(world).GenParams)
	assert.NotEmpty(t, query.GetCurrentStageField(world).ExploredTiles, "プレイヤーもターンも変わらなくても、作り直した地形で視界を計算し直して探索履歴を付ける")
	assert.Equal(t, []string{"Reloaded raw.toml."}, query.GetGameLog(world).GetRecent(1))
}

func TestReloadRaws_地上でなければrawを入れ替え地上で効くと伝える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	rw := world.Resources.RawMaster
	gen := *rw.OverworldGen
	gen.WideArea.LakeCell = 6
	rw.OverworldGen = &gen

	st := &DungeonState{}
	require.NoError(t, st.reloadRaws(world, func() (rawschema.Raws, error) { return rw, nil }))

	assert.Equal(t, &gen, world.Resources.RawMaster.OverworldGen)
	assert.Equal(t, []string{"Reloaded raw.toml.", "Generation params take effect when reloaded on the overworld."}, query.GetGameLog(world).GetRecent(2))
}

func TestReloadRaws_読めないか生成の調整値が使えなければrawも帯も変えない(t *testing.T) {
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
			drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 1, 3), &overworld.NewGameParams{RunSeed: 5})
			require.NoError(t, drv.Start(world))
			before := world.Resources.RawMaster
			params := query.GetSeamlessBand(world).GenParams

			st := &DungeonState{driver: drv}
			require.NoError(t, st.reloadRaws(world, func() (rawschema.Raws, error) { return tt.load(before) }))

			assert.Equal(t, before, world.Resources.RawMaster)
			assert.Equal(t, params, query.GetSeamlessBand(world).GenParams)
			assert.Equal(t, []string{"Failed to reload raw.toml. See the log for the reason."}, query.GetGameLog(world).GetRecent(1))
		})
	}
}
