package lifecycle

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequestStateChange(t *testing.T) {
	t.Parallel()

	t.Run("正常に状態変更を要求できる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		err := RequestStateChange(world, gc.WarpDescendEvent())
		require.NoError(t, err)

		req := ConsumeStateChange(world)
		assert.IsType(t, gc.WarpDescend{}, req.Payload)
	})

	t.Run("既にリクエストが設定されている場合はエラーを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		err := RequestStateChange(world, gc.WarpAscendEvent())
		require.NoError(t, err)

		err = RequestStateChange(world, gc.WarpDescendEvent())
		require.ErrorIs(t, err, errStateChangeAlreadyRequested)
	})

	t.Run("リクエストがない場合はnilを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		req := ConsumeStateChange(world)
		assert.Nil(t, req)
	})

	t.Run("消費後は新しいリクエストを設定可能", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		err := RequestStateChange(world, gc.WarpAscendEvent())
		require.NoError(t, err)

		req := ConsumeStateChange(world)
		assert.IsType(t, gc.WarpAscend{}, req.Payload)

		err = RequestStateChange(world, gc.WarpDescendEvent())
		require.NoError(t, err)

		req = ConsumeStateChange(world)
		assert.IsType(t, gc.WarpDescend{}, req.Payload)
	})
}

func TestHasStateChangeRequest_求めてから処理するまでだけ真(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	assert.False(t, HasStateChangeRequest(world), "求めが無ければ偽")

	require.NoError(t, RequestStateChange(world, gc.WarpDescendEvent()))
	assert.True(t, HasStateChangeRequest(world), "求めた後は真")

	ConsumeStateChange(world)
	assert.False(t, HasStateChangeRequest(world), "処理した後は偽")
}
