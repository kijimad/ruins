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

func TestWorldPerspectiveProjector_ワールドのカメラとプレイヤー位置から投影を組む(t *testing.T) {
	t.Parallel()

	// プレイヤーの spawn がカメラを既定の3Dオービットごと用意する
	world := testutil.InitTestWorld(t)
	world.Resources.SetScreenDimensions(screenW, screenH)
	_, err := lifecycle.SpawnPlayer(world, playerTile, "ash")
	require.NoError(t, err)

	// 同じ状態からは同じ投影が組める。呼び出し側ごとに寸法の取り方が分かれないことを固定する
	projector, err := tileview.WorldPerspectiveProjector(world)
	require.NoError(t, err)
	assert.Equal(t, tileview.NewPerspectiveProjector(defaultView, playerTile, screenW, screenH), projector)
}

func TestWorldPerspectiveProjector_カメラを回すと投影が追随する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.SetScreenDimensions(screenW, screenH)
	_, err := lifecycle.SpawnPlayer(world, playerTile, "ash")
	require.NoError(t, err)
	camera := query.GetPlayerCamera(world)
	require.NotNil(t, camera)
	far := plane.Coord[consts.Tile]{X: 25, Y: 20}

	projector, err := tileview.WorldPerspectiveProjector(world)
	require.NoError(t, err)
	north, ok := projector.TileCenter(far, 0)
	require.True(t, ok)
	camera.Orient = 1
	projector, err = tileview.WorldPerspectiveProjector(world)
	require.NoError(t, err)
	rotated, ok := projector.TileCenter(far, 0)
	require.True(t, ok)

	assert.Greater(t, float64(rotated.X), float64(north.X)+100)
}

func TestWorldPerspectiveProjector_カメラがいないとエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.SetScreenDimensions(screenW, screenH)

	_, err := tileview.WorldPerspectiveProjector(world)
	require.ErrorIs(t, err, tileview.ErrNoPlayerCamera)
}

func TestWorldPerspectiveProjector_プレイヤーが複数いるとエラー(t *testing.T) {
	t.Parallel()

	// プレイヤーが2人いると投影の注視点を一意に決められずエラーになる
	world := testutil.InitTestWorld(t)
	world.Resources.SetScreenDimensions(screenW, screenH)
	_, err := lifecycle.SpawnPlayer(world, playerTile, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 26, Y: 25}, "ash")
	require.NoError(t, err)

	_, err = tileview.WorldPerspectiveProjector(world)
	require.ErrorIs(t, err, query.ErrMultiplePlayers)
}

func TestPlayerTile_プレイヤーがいないとエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	_, err := tileview.PlayerTile(world)
	require.ErrorIs(t, err, query.ErrNoPlayer)
}

func TestTileTopHeight_壁は天面床は地面の高さになる(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnTile(world, "wall", 25, 24, nil)
	require.NoError(t, err)
	_, err = lifecycle.SpawnTile(world, "floor", 25, 23, nil)
	require.NoError(t, err)

	// 壁は箱として描かれるので、カーソルは天面へ描かないと箱に埋もれる
	assert.InDelta(t, tileview.WallHeight, tileview.TileTopHeight(world, plane.Coord[consts.Tile]{X: 25, Y: 24}), 1e-9)
	assert.InDelta(t, 0.0, tileview.TileTopHeight(world, plane.Coord[consts.Tile]{X: 25, Y: 23}), 1e-9)
	assert.InDelta(t, 0.0, tileview.TileTopHeight(world, plane.Coord[consts.Tile]{X: 40, Y: 40}), 1e-9)
}

func TestIsBoxTile_通行を塞ぐだけの物は箱にならない(t *testing.T) {
	t.Parallel()

	// 閉じた扉は通れないが Tile ではないので箱として描かれない。
	// 通行不能をそのまま壁とみなすと、箱の無い場所へカーソルが浮く
	world := testutil.InitTestWorld(t)
	door, err := lifecycle.SpawnDoor(world, plane.Coord[consts.Tile]{X: 25, Y: 24}, 0)
	require.NoError(t, err)
	require.False(t, world.Components.Passage.Get(door).Passable)

	assert.False(t, tileview.IsBoxTile(world, plane.Coord[consts.Tile]{X: 25, Y: 24}))
}

func TestBoxTileSet_箱になるタイルだけを集める(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnTile(world, "wall", 25, 24, nil)
	require.NoError(t, err)
	_, err = lifecycle.SpawnTile(world, "floor", 25, 23, nil)
	require.NoError(t, err)

	// 壁の側面を省く判定と、タイルを指す判定が同じ集合を見る
	walls := tileview.BoxTileSet(world)
	assert.True(t, walls[plane.Coord[consts.Tile]{X: 25, Y: 24}])
	assert.False(t, walls[plane.Coord[consts.Tile]{X: 25, Y: 23}])
}
