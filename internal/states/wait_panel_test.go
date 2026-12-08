package states

import (
	"testing"

	"github.com/kijimaD/ruins/internal/activity"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/save"
	"github.com/kijimaD/ruins/internal/testutil"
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

	_, ok := waitPanelOf(world, nil)
	assert.False(t, ok, "待つものが無ければ出さない")

	comp := activity.NewRestActivity()
	comp.Progress.Current = comp.Progress.Max / 2
	require.NoError(t, query.SetActivity(world, player, comp))
	got, ok := waitPanelOf(world, nil)
	require.True(t, ok)
	assert.Equal(t, waitPanel{label: query.T(world, "Resting..."), progress: waitBar{ratio: 0.5}}, got, "作業は進み具合を数えられるのでバーで出す")

	saveManager, err := save.NewSerializationManager(save.WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	got, ok = waitPanelOf(world, saveManager.SaveJob(world, "slot1"))
	require.True(t, ok)
	assert.Equal(t, waitPanel{label: query.T(world, "Saving..."), progress: waitSpinner{}}, got, "保存のあいだは作業より先にセーブ中を出し、進み具合を数えられないのでスピナーで出す")
}
