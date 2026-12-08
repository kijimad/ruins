package save

import (
	"errors"
	"testing"
	"time"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJob_Step_ワールドに触る段はその場で1段ずつ進む(t *testing.T) {
	t.Parallel()

	var ran []int
	job := newJob(
		onMain(func() error { ran = append(ran, 1); return nil }),
		onMain(func() error { ran = append(ran, 2); return nil }),
	)
	job.Step()
	assert.Equal(t, []int{1}, ran)
	assert.False(t, job.Done())
	job.Step()
	assert.Equal(t, []int{1, 2}, ran)
	assert.True(t, job.Done())
	require.NoError(t, job.Err())
}

func TestJob_Step_裏の段は終わるまで次へ進まない(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	job := newJob(inBackground(func() error { <-release; return nil }))
	job.Step()
	job.Step()
	assert.False(t, job.Done(), "裏の段が終わるまでは Step を呼んでも進まない")
	close(release)
	assert.Eventually(t, func() bool { job.Step(); return job.Done() }, 5*time.Second, time.Millisecond)
	require.NoError(t, job.Err())
}

func TestJob_Step_失敗したら残りを飛ばして失敗を覚える(t *testing.T) {
	t.Parallel()

	errBoom := errors.New("boom")
	ran := 0
	job := newJob(
		onMain(func() error { return errBoom }),
		onMain(func() error { ran++; return nil }),
	)
	job.Step()
	assert.True(t, job.Done())
	require.ErrorIs(t, job.Err(), errBoom)
	job.Step()
	assert.Equal(t, 0, ran, "失敗のあとの手順は走らない")
	require.ErrorIs(t, job.Run(), errBoom)
}

func TestJob_Run_裏で走らせている段の終わりを待ってから残りを進める(t *testing.T) {
	t.Parallel()

	var ran []int
	job := newJob(
		inBackground(func() error { time.Sleep(10 * time.Millisecond); ran = append(ran, 1); return nil }),
		onMain(func() error { ran = append(ran, 2); return nil }),
	)
	job.Step()
	require.NoError(t, job.Run())
	assert.Equal(t, []int{1, 2}, ran)
}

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
