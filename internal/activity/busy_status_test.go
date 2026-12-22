package activity

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBusyStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		setup     func(t *testing.T, world w.World, player ecs.Entity)
		wantLabel i18n.Msgid
		wantRatio float64
		wantOK    bool
	}{
		{name: "作業をしていなければ出さない", setup: func(*testing.T, w.World, ecs.Entity) {}},
		{name: "待ちの表示を持たない作業は出さない", setup: func(t *testing.T, world w.World, player ecs.Entity) {
			t.Helper()
			require.NoError(t, query.SetActivity(world, player, NewActivity(gc.BehaviorReload, 10)))
		}},
		{name: "Progress を溜める作業は溜まった割合を出す", setup: func(t *testing.T, world w.World, player ecs.Entity) {
			t.Helper()
			comp := NewRestActivity()
			comp.Progress.Current = comp.Progress.Max / 4
			require.NoError(t, query.SetActivity(world, player, comp))
		}, wantLabel: "Resting", wantRatio: 0.25, wantOK: true},
		{name: "眠りは疲労が抜けた割合を出す", setup: func(t *testing.T, world w.World, player ecs.Entity) {
			t.Helper()
			f := world.Components.Fatigue.Get(player)
			f.Current = f.Max * 3 / 4
			require.NoError(t, query.SetActivity(world, player, NewSleepActivity()))
		}, wantLabel: "Asleep", wantRatio: 0.25, wantOK: true},
		{name: "疲労が上限を超えた眠りは0に収める", setup: func(t *testing.T, world w.World, player ecs.Entity) {
			t.Helper()
			*world.Components.Fatigue.Get(player) = gc.Fatigue{Current: 3000, Max: 2000}
			require.NoError(t, query.SetActivity(world, player, NewSleepActivity()))
		}, wantLabel: "Asleep", wantRatio: 0, wantOK: true},
		{name: "溜まった量が上限を超えても1に収める", setup: func(t *testing.T, world w.World, player ecs.Entity) {
			t.Helper()
			comp := NewWaitActivity(4)
			comp.Progress.Current = 10
			require.NoError(t, query.SetActivity(world, player, comp))
		}, wantLabel: "Waiting", wantRatio: 1, wantOK: true},
		{name: "終わった作業は出さない", setup: func(t *testing.T, world w.World, player ecs.Entity) {
			t.Helper()
			comp := NewWaitActivity(4)
			Complete(comp)
			require.NoError(t, query.SetActivity(world, player, comp))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			tt.setup(t, world, player)

			label, ratio, ok := BusyStatus(world, player)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.wantLabel, label)
			assert.InDelta(t, tt.wantRatio, ratio, 1e-9)
		})
	}
}

func TestProgressRatio(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		progress gc.IntPool
		want     float64
	}{
		{name: "上限が0なら0", progress: gc.IntPool{Current: 5, Max: 0}, want: 0},
		{name: "上限が負なら0", progress: gc.IntPool{Current: 5, Max: -1}, want: 0},
		{name: "溜まっていなければ0", progress: gc.IntPool{Current: 0, Max: 4}, want: 0},
		{name: "溜まった割合を返す", progress: gc.IntPool{Current: 3, Max: 4}, want: 0.75},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.InDelta(t, tt.want, progressRatio(&gc.Activity{Progress: tt.progress}), 1e-9)
		})
	}
}
