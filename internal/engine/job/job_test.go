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
	job := New(InBackground(func() error { <-release; return nil }))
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
	job := New(
		OnMain(func() error { return errBoom }),
		OnMain(func() error { ran++; return nil }),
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
	job := New(
		InBackground(func() error { time.Sleep(10 * time.Millisecond); ran = append(ran, 1); return nil }),
		OnMain(func() error { ran = append(ran, 2); return nil }),
	)
	job.Step()
	require.NoError(t, job.Run())
	assert.Equal(t, []int{1, 2}, ran)
}

func TestStep_WrapErr_失敗したときだけ包む(t *testing.T) {
	t.Parallel()

	errBoom := errors.New("boom")
	errWrap := errors.New("wrap")
	wrap := func(err error) error { return errors.Join(errWrap, err) }
	require.NoError(t, New(OnMain(func() error { return nil }).WrapErr(wrap)).Run())
	err := New(InBackground(func() error { return errBoom }).WrapErr(wrap)).Run()
	require.ErrorIs(t, err, errWrap)
	require.ErrorIs(t, err, errBoom)
}
