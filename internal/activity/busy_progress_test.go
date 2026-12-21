package activity

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

func TestBusyStatus_溜まった量が上限を超えても1に収める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	comp := NewWaitActivity(4)
	comp.Progress.Current = 10
	require.NoError(t, query.SetActivity(world, player, comp))

	_, ratio, ok := BusyStatus(world, player)
	assert.True(t, ok)
	assert.InDelta(t, 1.0, ratio, 1e-9)
}

func TestBusyStatus_終わった作業は出さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	comp := NewWaitActivity(4)
	Complete(comp)
	require.NoError(t, query.SetActivity(world, player, comp))

	label, ratio, ok := BusyStatus(world, player)
	assert.False(t, ok)
	assert.Empty(t, label)
	assert.Zero(t, ratio)
}

func TestNewWaitActivity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		duration consts.Turn
		wantMax  int
	}{
		{name: "0ターンは1ターンに丸める", duration: 0, wantMax: 1},
		{name: "負のターンは1ターンに丸める", duration: -3, wantMax: 1},
		{name: "指定したターン数をそのまま上限にする", duration: 5, wantMax: 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			comp := NewWaitActivity(tt.duration)
			assert.Equal(t, gc.BehaviorWait, comp.BehaviorName)
			assert.Equal(t, tt.wantMax, comp.Progress.Max)
			assert.Equal(t, 0, comp.Progress.Current)
		})
	}
}
