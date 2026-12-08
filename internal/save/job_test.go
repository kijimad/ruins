package save

import (
	"errors"
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJob_Step_1段ずつ進み進み具合を返す(t *testing.T) {
	t.Parallel()

	var ran []int
	job := newJob(
		func() error { ran = append(ran, 1); return nil },
		func() error { ran = append(ran, 2); return nil },
	)
	assert.InDelta(t, 0.0, job.Ratio(), 1e-9)
	job.Step()
	assert.Equal(t, []int{1}, ran)
	assert.InDelta(t, 0.5, job.Ratio(), 1e-9)
	assert.False(t, job.Done())
	job.Step()
	assert.Equal(t, []int{1, 2}, ran)
	assert.True(t, job.Done())
	require.NoError(t, job.Err())
}

func TestJob_Step_失敗したら残りを飛ばして失敗を覚える(t *testing.T) {
	t.Parallel()

	errBoom := errors.New("boom")
	ran := 0
	job := newJob(
		func() error { return errBoom },
		func() error { ran++; return nil },
	)
	job.Step()
	assert.True(t, job.Done())
	require.ErrorIs(t, job.Err(), errBoom)
	job.Step()
	assert.Equal(t, 0, ran, "失敗のあとの手順は走らない")
	require.ErrorIs(t, job.Run(), errBoom)
}

func TestSaveJob_LoadJob_1段ずつ進めても保存した地点を読める(t *testing.T) {
	t.Parallel()

	sm, err := NewSerializationManager(WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	saved := testutil.InitTestWorld(t)
	query.GetTurnState(saved).TurnNumber = 42

	saveJob := sm.SaveJob(saved, "slot1")
	steps := 0
	for !saveJob.Done() {
		saveJob.Step()
		steps++
	}
	require.NoError(t, saveJob.Err())
	assert.Equal(t, 4, steps, "JSON 化・包み・圧縮・書き込み")

	loaded := testutil.InitTestWorld(t)
	loadJob := sm.LoadJob(loaded, "slot1")
	steps = 0
	for !loadJob.Done() {
		loadJob.Step()
		steps++
	}
	require.NoError(t, loadJob.Err())
	assert.Equal(t, 4, steps, "読んで展開・検査・probe での復元・本番の復元")
	assert.Equal(t, consts.Turn(42), query.GetTurnState(loaded).TurnNumber)
}
