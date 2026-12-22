package activity

import (
	"testing"

	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/i18n"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWaitBehavior_Validate(t *testing.T) {
	t.Parallel()

	t.Run("有効な待機回数の場合は成功", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		comp := &gc.Activity{
			BehaviorName: gc.BehaviorWait,
			Progress:     gc.IntPool{Max: 1},
		}

		wa := &WaitBehavior{}
		err = wa.Validate(comp, player, world)
		assert.NoError(t, err)
	})

	t.Run("Requiredが0以下の場合はエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		comp := &gc.Activity{
			BehaviorName: gc.BehaviorWait,
			Progress:     gc.IntPool{Max: 0},
		}

		wa := &WaitBehavior{}
		err = wa.Validate(comp, player, world)
		require.ErrorIs(t, err, ErrWaitInvalidDuration)
	})
}

func TestWaitBehavior_DoTurn(t *testing.T) {
	t.Parallel()

	t.Run("1ターン進行する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		comp := &gc.Activity{
			BehaviorName: gc.BehaviorWait,
			State:        gc.ActivityStateRunning,
			Progress:     gc.IntPool{Max: 5, Current: 2},
		}

		wa := &WaitBehavior{}
		err = wa.DoTurn(comp, player, world)

		require.NoError(t, err)
		assert.Equal(t, 3, comp.Progress.Current)
		assert.False(t, IsCompleted(comp))
	})

	t.Run("必要量に達したら完了", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		comp := &gc.Activity{
			BehaviorName: gc.BehaviorWait,
			State:        gc.ActivityStateRunning,
			Progress:     gc.IntPool{Max: 5, Current: 4},
		}

		wa := &WaitBehavior{}
		err = wa.DoTurn(comp, player, world)

		require.NoError(t, err)
		assert.Equal(t, gc.ActivityStateCompleted, comp.State)
	})

	t.Run("最後のターンで完了する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		comp := &gc.Activity{
			BehaviorName: gc.BehaviorWait,
			State:        gc.ActivityStateRunning,
			Progress:     gc.IntPool{Max: 5, Current: 4},
		}

		wa := &WaitBehavior{}
		err = wa.DoTurn(comp, player, world)

		require.NoError(t, err)
		assert.Equal(t, gc.ActivityStateCompleted, comp.State)
		assert.Equal(t, 5, comp.Progress.Current)
	})
}

func TestWaitBehavior_Finish(t *testing.T) {
	t.Parallel()

	t.Run("1ターン待機ではログを出さない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		comp := &gc.Activity{
			BehaviorName: gc.BehaviorWait,
			Progress:     gc.IntPool{Max: 1},
		}

		wa := &WaitBehavior{}
		err = wa.Finish(comp, player, world)
		require.NoError(t, err)

		store := query.GetGameLog(world)
		assert.Equal(t, 0, store.Count())
	})

	t.Run("複数ターン待機ではログを出す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		comp := &gc.Activity{
			BehaviorName: gc.BehaviorWait,
			Progress:     gc.IntPool{Max: 5},
		}

		wa := &WaitBehavior{}
		err = wa.Finish(comp, player, world)
		require.NoError(t, err)

		store := query.GetGameLog(world)
		recent := store.GetRecent(1)
		require.Len(t, recent, 1)
		assert.Contains(t, recent[0], "Finished waiting")
	})
}

func TestWaitBehavior_長い待機は敵接近で中断する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	actor, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "fireball")
	require.NoError(t, err)

	wa := &WaitBehavior{}
	comp := &gc.Activity{BehaviorName: gc.BehaviorWait, State: gc.ActivityStateRunning, Progress: gc.IntPool{Max: 5}}

	require.NoError(t, wa.DoTurn(comp, actor, world))
	assert.Equal(t, gc.ActivityStateCanceled, comp.State)
	assert.Equal(t, i18n.Msgid("wait interrupted because enemies are nearby"), comp.CancelReason)
}

func TestWaitBehavior_1ターンの待機は敵が隣接していても完結する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	actor, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "fireball")
	require.NoError(t, err)

	wa := &WaitBehavior{}
	comp := &gc.Activity{BehaviorName: gc.BehaviorWait, State: gc.ActivityStateRunning, Progress: gc.IntPool{Max: 1}}

	require.NoError(t, wa.DoTurn(comp, actor, world))
	require.NoError(t, wa.DoTurn(comp, actor, world))
	assert.Equal(t, gc.ActivityStateCompleted, comp.State,
		"ターン送りやAIの手番調整は中断の対象外にするべき")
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
