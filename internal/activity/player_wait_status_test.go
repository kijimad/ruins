package activity

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlayerWaitStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		setup     func(t *testing.T, world w.World, player ecs.Entity)
		wantLabel i18n.Msgid
		wantRatio float64
		wantOK    bool
	}{
		{name: "作業をしていなければ出さない", setup: func(*testing.T, w.World, ecs.Entity) {}},
		{name: "文言の無い作業は出さない", setup: func(t *testing.T, world w.World, player ecs.Entity) {
			t.Helper()
			require.NoError(t, query.SetActivity(world, player, NewActivity(gc.BehaviorReload, 10)))
		}},
		{name: "決まった量を注ぐ作業は注いだ割合を出す", setup: func(t *testing.T, world w.World, player ecs.Entity) {
			t.Helper()
			comp := NewRestActivity()
			comp.Progress.Current = comp.Progress.Max / 4
			require.NoError(t, query.SetActivity(world, player, comp))
		}, wantLabel: "Resting...", wantRatio: 0.25, wantOK: true},
		{name: "眠りは疲労が抜けた割合を出す", setup: func(t *testing.T, world w.World, player ecs.Entity) {
			t.Helper()
			f := world.Components.Fatigue.Get(player)
			f.Current = f.Max * 3 / 4
			require.NoError(t, query.SetActivity(world, player, NewSleepActivity()))
		}, wantLabel: "Sleeping...", wantRatio: 0.25, wantOK: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			tt.setup(t, world, player)

			label, ratio, ok := PlayerWaitStatus(world, player)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.wantLabel, label)
			assert.InDelta(t, tt.wantRatio, ratio, 1e-9)
		})
	}
}
