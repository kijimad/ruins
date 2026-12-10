package job

import (
	"errors"
	"runtime"
	"testing"
	"time"
	"weak"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJob_Step_同期ステップはその場で1つずつ進む(t *testing.T) {
	t.Parallel()

	var ran []int
	job := New(
		Sync(func() error { ran = append(ran, 1); return nil }),
		Sync(func() error { ran = append(ran, 2); return nil }),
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

func TestJob_Step_ステップが無ければ終わっている(t *testing.T) {
	t.Parallel()

	done, err := New().Step()
	require.NoError(t, err)
	assert.True(t, done)
}

func TestJob_Step_非同期ステップは終わるまで次へ進まない(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	job := New(Async(func() error { <-release; return nil }))
	_, err := job.Step()
	require.NoError(t, err)
	done, err := job.Step()
	require.NoError(t, err)
	assert.False(t, done, "非同期ステップが終わるまでは Step を呼んでも進まない")
	close(release)
	assert.Eventually(t, func() bool { done, err = job.Step(); return done }, 5*time.Second, time.Millisecond)
	require.NoError(t, err)
}

func TestJob_Step_失敗したら残りを飛ばして失敗を返し続ける(t *testing.T) {
	t.Parallel()

	errBoom := errors.New("boom")
	ran := 0
	job := New(
		Sync(func() error { return errBoom }),
		Sync(func() error { ran++; return nil }),
	)
	done, err := job.Step()
	assert.True(t, done)
	require.ErrorIs(t, err, errBoom)
	done, err = job.Step()
	assert.True(t, done)
	require.ErrorIs(t, err, errBoom)
	require.ErrorIs(t, job.Run(), errBoom)
	assert.Equal(t, 0, ran, "失敗のあとのステップは実行しない")
}

func TestJob_Run_非同期ステップの終わりを待ってから残りを進める(t *testing.T) {
	t.Parallel()

	var ran []int
	job := New(
		Async(func() error { time.Sleep(10 * time.Millisecond); ran = append(ran, 1); return nil }),
		Sync(func() error { ran = append(ran, 2); return nil }),
	)
	_, err := job.Step()
	require.NoError(t, err)
	require.NoError(t, job.Run())
	assert.Equal(t, []int{1, 2}, ran)
}

func TestAsync_panicしたらステップの失敗として返す(t *testing.T) {
	t.Parallel()

	job := New(Async(func() error { panic("boom") }))
	require.ErrorIs(t, job.Run(), errPanicked)
}

func TestJob_Step_終えたステップが捕まえた値を手放す(t *testing.T) {
	t.Parallel()

	data := make([]byte, 1<<20)
	held := weak.Make(&data[0])
	job := New(
		Sync(func() error { data[0] = 1; return nil }),
		Sync(func() error { return nil }),
	)
	done, err := job.Step()
	require.NoError(t, err)
	require.False(t, done)

	runtime.GC()
	assert.Nil(t, held.Value())
	done, err = job.Step()
	require.NoError(t, err)
	assert.True(t, done)
}
