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

func TestSaveJob_LoadJob_1段ずつ進めても保存した地点を読める(t *testing.T) {
	t.Parallel()

	sm, err := NewSerializationManager(WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	saved := testutil.InitTestWorld(t)
	query.GetTurnState(saved).TurnNumber = 42

	saveJob := sm.SaveJob(saved, "slot1")
	assert.Eventually(t, func() bool { saveJob.Step(); return saveJob.Done() }, 30*time.Second, time.Millisecond)
	require.NoError(t, saveJob.Err())

	loaded := testutil.InitTestWorld(t)
	loadJob := sm.LoadJob(loaded, "slot1")
	assert.Eventually(t, func() bool { loadJob.Step(); return loadJob.Done() }, 30*time.Second, time.Millisecond)
	require.NoError(t, loadJob.Err())
	assert.Equal(t, consts.Turn(42), query.GetTurnState(loaded).TurnNumber)
}
