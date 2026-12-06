package overworld

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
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
		"曲がり角の中心":      {acrossEW: 5, acrossNS: 5, open: [numDirections]bool{dirNorth: true, dirEast: true}},
		"曲がり角の北の端":     {acrossEW: 0, acrossNS: 5, open: [numDirections]bool{dirNorth: true, dirEast: true}},
		"東西の帯だけの所の南の端": {acrossEW: 9, acrossNS: -1},
	}, map[string]streetCross{
		"南北の帯の西の端":     at(5, 0),
		"南北の帯の東の端":     at(14, 0),
		"曲がり角の中心":      at(10, 12),
		"曲がり角の北の端":     at(10, 7),
		"東西の帯だけの所の南の端": at(20, 16),
	})
}

// TestRoadFeature_広い道と狭い道の交差点は広い道のまま残る は、種類の違う2つの道が通るチャンクで、
// 広い道の帯の全てのマスが広い道のタイルのまま残り、狭い道のタイルで上書きされないことを固定する
func TestRoadFeature_広い道と狭い道の交差点は広い道のまま残る(t *testing.T) {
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
				roads := map[rawschema.EntityID]bool{}
				for _, p := range ports {
					roads[p.road] = true
				}
				if len(roads) >= 2 {
					seed, c, found = s, consts.Coord[consts.Chunk]{X: x, Y: y}, true
					break
				}
			}
		}
	}
	require.True(t, found, "前提: 種類の違う2つの道が通るチャンクがある")

	world := testutil.InitTestWorld(t)
	g := newDirtChunk(t, world)
	require.NoError(t, roadFeature{}.place(world, seed, c, cols, g))

	classed, ok, err := roadSegsAt(raws, seed, c, cols, 0, g.chunkW, g.chunkH)
	require.NoError(t, err)
	require.True(t, ok)
	require.Len(t, classed, 2)
	wide, narrow := classed[0], classed[1]
	require.Greater(t, wide.spec.width, narrow.spec.width, "前提: 広い道が先に並ぶ")
	lo := consts.Coord[consts.Tile]{X: c.X.Tiles(g.chunkW), Y: c.Y.Tiles(g.chunkH)}
	tiles := g.tiles.get()
	var overwritten []consts.Coord[consts.Tile]
	for p := range roadCrossings(wide.segs, wide.spec.width) {
		local := p.Sub(lo)
		if local.X < 0 || local.X >= g.chunkW || local.Y < 0 || local.Y >= g.chunkH {
			continue
		}
		if tileIDAt(world, tiles, local) == narrow.spec.tiles.street {
			overwritten = append(overwritten, local)
		}
	}
	assert.Empty(t, overwritten, "広い道の帯に狭い道のタイルが残らない")
}
