package states

import (
	"testing"

	"github.com/kijimaD/ruins/internal/activity"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBusyOf(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	_, ok := busyOf(world)
	assert.False(t, ok, "待つものが無ければ出さない")

	comp := activity.NewRestActivity()
	comp.Progress.Current = comp.Progress.Max / 2
	require.NoError(t, query.SetActivity(world, player, comp))
	got, ok := busyOf(world)
	require.True(t, ok)
	assert.Equal(t, busy{label: query.T(world, "Resting"), ratio: 0.5}, got)

}

func TestWaitClock_Elapsed_出し始めから数え出さないあいだは数え直す(t *testing.T) {
	t.Parallel()

	var c waitClock
	got := []int64{
		c.elapsed(100, true),
		c.elapsed(130, true),
		c.elapsed(140, false),
		c.elapsed(200, true),
		c.elapsed(210, true),
	}
	assert.Equal(t, []int64{0, 30, 0, 0, 10}, got)
}
