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

func TestProjector_TileCenter(t *testing.T) {
	t.Parallel()

	p := tileview.NewProjector(playerTile, screenW, screenH)
	tests := []struct {
		name string
		tile plane.Coord[consts.Tile]
		want plane.Coord[consts.ScreenPixel]
	}{
		{"中心のタイルは画面の中心に写る", playerTile, plane.Coord[consts.ScreenPixel]{X: 480, Y: 360}},
		{"北東のタイルは画面の右上に写る", plane.Coord[consts.Tile]{X: 27, Y: 23}, plane.Coord[consts.ScreenPixel]{X: 544, Y: 296}},
		{"南西のタイルは画面の左下に写る", plane.Coord[consts.Tile]{X: 24, Y: 26}, plane.Coord[consts.ScreenPixel]{X: 448, Y: 392}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, p.TileCenter(tt.tile))
		})
	}
}

func TestProjector_TileCornersは北西から時計回りにタイルの寸法で並ぶ(t *testing.T) {
	t.Parallel()

	assert.Equal(t, [4]plane.Coord[consts.ScreenPixel]{
		{X: 464, Y: 344},
		{X: 496, Y: 344},
		{X: 496, Y: 376},
		{X: 464, Y: 376},
	}, tileview.NewProjector(playerTile, screenW, screenH).TileCorners(playerTile))
}

func TestProjector_TileTopはマスの上の辺の中点を返す(t *testing.T) {
	t.Parallel()

	assert.Equal(t, plane.Coord[consts.ScreenPixel]{X: 480, Y: 344},
		tileview.NewProjector(playerTile, screenW, screenH).TileTop(playerTile))
}

func TestProjector_VisibleTiles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		center plane.Coord[consts.Tile]
		sw, sh int
		lo, hi plane.Coord[consts.Tile]
	}{
		{
			name:   "半マスずれて画面の端に掛かるタイルも含む",
			center: playerTile, sw: screenW, sh: screenH,
			lo: plane.Coord[consts.Tile]{X: 10, Y: 14},
			hi: plane.Coord[consts.Tile]{X: 40, Y: 36},
		},
		{
			name:   "原点の近くでは負のタイルまで含む",
			center: plane.Coord[consts.Tile]{}, sw: 64, sh: 32,
			lo: plane.Coord[consts.Tile]{X: -1, Y: 0},
			hi: plane.Coord[consts.Tile]{X: 1, Y: 0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			lo, hi := tileview.NewProjector(tt.center, tt.sw, tt.sh).VisibleTiles()
			assert.Equal(t, tt.lo, lo)
			assert.Equal(t, tt.hi, hi)
		})
	}
}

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
