package tileview_test

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/tileview"
	"github.com/stretchr/testify/assert"
)

// 投影テストの条件。ゴールデンと同じ画面寸法とタイル位置にそろえる
const (
	screenW = 960
	screenH = 720
)

var playerTile = plane.Coord[consts.Tile]{X: 25, Y: 25}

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
