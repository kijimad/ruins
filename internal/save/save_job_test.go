package save

import (
	"testing"
	"time"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSaveJob_LoadJob_1ステップずつ進めても保存した地点を読める(t *testing.T) {
	t.Parallel()

	sm, err := NewSerializationManager(WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	saved := testutil.InitTestWorld(t)
	query.GetTurnState(saved).TurnNumber = 42

	saveJob := sm.SaveJob(saved, "slot1")
	assert.Eventually(t, func() bool { done, stepErr := saveJob.Step(); err = stepErr; return done }, 30*time.Second, time.Millisecond)
	require.NoError(t, err)

	loaded := testutil.InitTestWorld(t)
	loadJob := sm.LoadJob(loaded, "slot1")
	assert.Eventually(t, func() bool { done, stepErr := loadJob.Step(); err = stepErr; return done }, 30*time.Second, time.Millisecond)
	require.NoError(t, err)
	assert.Equal(t, consts.Turn(42), query.GetTurnState(loaded).TurnNumber)
}

func TestSaveJob_最後に数えてから保存するまでのプレイ時間も保存する(t *testing.T) {
	t.Parallel()

	sm, err := NewSerializationManager(WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	saved := testutil.InitTestWorld(t)
	query.GetPlayTime(saved).Tick(time.Now())
	time.Sleep(5 * time.Millisecond)
	require.NoError(t, sm.SaveJob(saved, "slot1").Run())

	loaded := testutil.InitTestWorld(t)
	require.NoError(t, sm.LoadJob(loaded, "slot1").Run())
	assert.GreaterOrEqual(t, query.GetPlayTime(loaded).Elapsed(), 5*time.Millisecond)
}
