package overworld

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestRoadCrossings_曲がり角は両方の帯の位置を持つ は、南北の辺と東西の辺が曲がり角で重なるとき、
// 重なるマスだけが両方の帯を横切る位置を持ち、ほかのマスは片方の位置だけを持つことを固定する
func TestRoadCrossings_曲がり角は両方の帯の位置を持つ(t *testing.T) {
	t.Parallel()

	segs := []roadSeg{
		span(orientVertical, 10, 0, 12),
		span(orientHorizontal, 12, 10, 20),
	}
	got := roadCrossings(segs, 10)
	at := func(x, y consts.Tile) streetCross { return got[consts.Coord[consts.Tile]{X: x, Y: y}] }

	assert.Equal(t, map[string]streetCross{
		"南北の帯の西の端":     {acrossEW: -1, acrossNS: 0},
		"南北の帯の東の端":     {acrossEW: -1, acrossNS: 9},
		"曲がり角の中心":      {acrossEW: 5, acrossNS: 5},
		"曲がり角の北の端":     {acrossEW: 0, acrossNS: 5},
		"東西の帯だけの所の南の端": {acrossEW: 9, acrossNS: -1},
	}, map[string]streetCross{
		"南北の帯の西の端":     at(5, 0),
		"南北の帯の東の端":     at(14, 0),
		"曲がり角の中心":      at(10, 12),
		"曲がり角の北の端":     at(10, 7),
		"東西の帯だけの所の南の端": at(20, 16),
	})
}

// TestRoadFeature_主要道路と脇道の交差点は主要道路のまま残る は、主要道路と脇道の両方が通るチャンクで、
// 主要道路の帯の全てのマスが主要道路のタイルのまま残り、脇道の砂利で上書きされないことを固定する
func TestRoadFeature_主要道路と脇道の交差点は主要道路のまま残る(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	const cols consts.Chunk = 15
	var seed uint64
	var c consts.Coord[consts.Chunk]
	found := false
	for s := uint64(0); s < 50 && !found; s++ {
		for y := consts.Chunk(-40); y <= 0 && !found; y++ {
			for x := range cols {
				ports, ok := roadAt(raws, s, consts.Coord[consts.Chunk]{X: x, Y: y}, cols, 0)
				if !ok {
					continue
				}
				var main, side bool
				for _, p := range ports {
					main = main || p.class == roadMain
					side = side || p.class == roadSide
				}
				if main && side {
					seed, c, found = s, consts.Coord[consts.Chunk]{X: x, Y: y}, true
					break
				}
			}
		}
	}
	require.True(t, found, "前提: 主要道路と脇道の両方が通るチャンクがある")

	world := testutil.InitTestWorld(t)
	g := newDirtChunk(t, world)
	require.NoError(t, roadFeature{}.place(world, seed, c, cols, g))

	classed, ok, err := roadSegsAt(raws, seed, c, cols, 0, g.chunkW, g.chunkH)
	require.NoError(t, err)
	require.True(t, ok)
	var main classedSegs
	for i := range classed {
		if classed[i].spec.width == consts.Tile(raws.Road.Width) {
			main = classed[i]
		}
	}
	require.NotEmpty(t, main.segs, "前提: 主要道路の辺がある")
	lo := consts.Coord[consts.Tile]{X: c.X.Tiles(g.chunkW), Y: c.Y.Tiles(g.chunkH)}
	tiles := g.tiles.get()
	var gravel []consts.Coord[consts.Tile]
	for p := range roadCrossings(main.segs, main.spec.width) {
		local := p.Sub(lo)
		if local.X < 0 || local.X >= g.chunkW || local.Y < 0 || local.Y >= g.chunkH {
			continue
		}
		if tileIDAt(world, tiles, local) == raws.SideRoad.Tile {
			gravel = append(gravel, local)
		}
	}
	assert.Empty(t, gravel, "主要道路の帯に脇道の砂利が残らない")
}
