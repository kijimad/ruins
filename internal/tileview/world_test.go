package tileview_test

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/tileview"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWorldProjector_画面寸法とプレイヤーの立つタイルから投影を組む(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.SetScreenDimensions(screenW, screenH)
	_, err := lifecycle.SpawnPlayer(world, playerTile, "ash")
	require.NoError(t, err)

	projector, err := tileview.WorldProjector(world)
	require.NoError(t, err)
	assert.Equal(t, tileview.NewProjector(playerTile, screenW, screenH), projector)
}

func TestWorldProjector_プレイヤーがいないとエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.SetScreenDimensions(screenW, screenH)

	_, err := tileview.WorldProjector(world)
	require.ErrorIs(t, err, query.ErrNoPlayer)
}

func TestWorldProjector_プレイヤーが複数いるとエラー(t *testing.T) {
	t.Parallel()

	// プレイヤーが2人いると投影の中心を一意に決められずエラーになる
	world := testutil.InitTestWorld(t)
	world.Resources.SetScreenDimensions(screenW, screenH)
	_, err := lifecycle.SpawnPlayer(world, playerTile, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 26, Y: 25}, "ash")
	require.NoError(t, err)

	_, err = tileview.WorldProjector(world)
	require.ErrorIs(t, err, query.ErrMultiplePlayers)
}
