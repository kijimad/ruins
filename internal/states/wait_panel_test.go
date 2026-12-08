package states

import (
	"testing"

	"github.com/kijimaD/ruins/internal/activity"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWaitPanelOf(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	_, ok := waitPanelOf(world)
	assert.False(t, ok, "待つものが無ければ出さない")

	comp := activity.NewRestActivity()
	comp.Progress.Current = comp.Progress.Max / 2
	require.NoError(t, query.SetActivity(world, player, comp))
	got, ok := waitPanelOf(world)
	require.True(t, ok)
	assert.Equal(t, waitPanel{label: query.T(world, "Resting..."), progress: hud.WaitBar{Ratio: 0.5}}, got, "作業は進み具合を数えられるのでバーで出す")

}
