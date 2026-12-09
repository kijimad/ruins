package job

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJob_Step_ワールドに触る段はその場で1段ずつ進む(t *testing.T) {
	t.Parallel()

	var ran []int
	job := New(
		OnMain(func() error { ran = append(ran, 1); return nil }),
		OnMain(func() error { ran = append(ran, 2); return nil }),
	)
	done, err := job.Step()
	require.NoError(t, err)
	assert.False(t, done)
	assert.Equal(t, []int{1}, ran)
	done, err = job.Step()
	require.NoError(t, err)
	assert.True(t, done)
	assert.Equal(t, []int{1, 2}, ran)
}

func TestJob_Step_段が無ければ終わっている(t *testing.T) {
	t.Parallel()

	done, err := New().Step()
	require.NoError(t, err)
	assert.True(t, done)
}

func TestJob_Step_裏の段は終わるまで次へ進まない(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	job := New(InBackground(func() error { <-release; return nil }))
	_, err := job.Step()
	require.NoError(t, err)
	done, err := job.Step()
	require.NoError(t, err)
	assert.False(t, done, "裏の段が終わるまでは Step を呼んでも進まない")
	close(release)
	assert.Eventually(t, func() bool { done, err = job.Step(); return done }, 5*time.Second, time.Millisecond)
	require.NoError(t, err)
}

func TestJob_Step_失敗したら残りを飛ばして失敗を返し続ける(t *testing.T) {
	t.Parallel()

	errBoom := errors.New("boom")
	ran := 0
	job := New(
		OnMain(func() error { return errBoom }),
		OnMain(func() error { ran++; return nil }),
	)
	done, err := job.Step()
	assert.True(t, done)
	require.ErrorIs(t, err, errBoom)
	done, err = job.Step()
	assert.True(t, done)
	require.ErrorIs(t, err, errBoom)
	require.ErrorIs(t, job.Run(), errBoom)
	assert.Equal(t, 0, ran, "失敗のあとの手順は実行しない")
}

func TestJob_Run_裏で実行している段の終わりを待ってから残りを進める(t *testing.T) {
	t.Parallel()

	var ran []int
	job := New(
		InBackground(func() error { time.Sleep(10 * time.Millisecond); ran = append(ran, 1); return nil }),
		OnMain(func() error { ran = append(ran, 2); return nil }),
	)
	_, err := job.Step()
	require.NoError(t, err)
	require.NoError(t, job.Run())
	assert.Equal(t, []int{1, 2}, ran)
}
