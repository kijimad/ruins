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
	assert.Equal(t, waitPanel{label: query.T(world, "Resting..."), ratio: 0.5, bar: true}, got, "作業の文言と進み具合を出す")

	saveManager, err := save.NewSerializationManager(save.WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	job := saveManager.SaveJob(world, "slot1")
	job.Step()
	job.Step()
	got, ok = waitPanelOf(world, job)
	require.True(t, ok)
	assert.Equal(t, waitPanel{label: query.T(world, "Saving..."), ratio: 0.5, bar: true}, got, "保存のあいだは作業より先にセーブ中と保存の進み具合を出す")
}
