package consts_test

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/stretchr/testify/assert"
)

func TestTileCenterToWorld(t *testing.T) {
	t.Parallel()

	// タイル中心へ半タイル分ずらした位置になる
	half := consts.TileSize / 2
	tests := []struct {
		name string
		grid plane.Coord[consts.Tile]
		want plane.Coord[consts.WorldPixel]
	}{
		{"原点タイル", plane.Coord[consts.Tile]{X: 0, Y: 0}, plane.Coord[consts.WorldPixel]{X: half, Y: half}},
		{"1マス目", plane.Coord[consts.Tile]{X: 1, Y: 1}, plane.Coord[consts.WorldPixel]{X: consts.TileSize + half, Y: consts.TileSize + half}},
		{"XとYが異なる", plane.Coord[consts.Tile]{X: 2, Y: 0}, plane.Coord[consts.WorldPixel]{X: 2*consts.TileSize + half, Y: half}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, consts.TileCenterToWorld(tt.grid))
		})
	}
}

// TestBandOriginY は northIndex と帯高から帯の絶対原点 Y を固定する。北は -Y なので負へ伸びる。
func TestBandOriginY(t *testing.T) {
	t.Parallel()

	assert.Equal(t, consts.AbsTileY(0), consts.BandOriginY(0, 100), "northIndex=0 は原点0")
	assert.Equal(t, consts.AbsTileY(-300), consts.BandOriginY(3, 100), "北は -Y なので -northIndex*chunkH")
}

// TestFloorDiv は負の被除数でも床方向へ連続することを固定する。Go の / はゼロ方向へ丸めるため、
// 負側で境界が二重にならないことを検証する。query の int と overworld の Chunk が同じ1関数を共有する。
func TestCardinal_Delta_隣のマスへのずれを返す(t *testing.T) {
	t.Parallel()

	assert.Equal(t, []plane.Coord[consts.Tile]{{X: 0, Y: -1}, {X: 1, Y: 0}, {X: 0, Y: 1}, {X: -1, Y: 0}},
		[]plane.Coord[consts.Tile]{consts.North.Delta(), consts.East.Delta(), consts.South.Delta(), consts.West.Delta()})
}

func TestCardinal_Delta_未知の向きはpanicする(t *testing.T) {
	t.Parallel()

	assert.Panics(t, func() { consts.Cardinal(99).Delta() }, "東西南北以外の値はpanicする")
}
