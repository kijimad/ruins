package overworld

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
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
	at := func(x, y consts.Tile) streetCross { return got[plane.Coord[consts.Tile]{X: x, Y: y}] }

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

// TestRoadFeature_狭い道は広い道の車道を残し歩道を抜けてつながる は、種類の違う2つの道が通るチャンクで、
// 広い道の帯のうち狭い道の帯と重なる歩道と植え込みだけが狭い道のタイルになり、残りは広い道のタイルのまま残ることを固定する。
// 広い道の歩道が狭い道の口を塞がない
func TestRoadFeature_狭い道は広い道の車道を残し歩道を抜けてつながる(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	const cols consts.Chunk = 15
	var seed uint64
	var c plane.Coord[consts.Chunk]
	found := false
	for s := uint64(0); s < 50 && !found; s++ {
		for y := consts.Chunk(-40); y <= 0 && !found; y++ {
			for x := range cols {
				ports, ok := roadAt(raws, s, plane.Coord[consts.Chunk]{X: x, Y: y}, cols, 0, DefaultGenParams(raws).WideArea)
				if !ok {
					continue
				}
				roads := map[rawschema.RoadId]bool{}
				for _, p := range ports {
					roads[p.road] = true
				}
				if len(roads) >= 2 {
					seed, c, found = s, plane.Coord[consts.Chunk]{X: x, Y: y}, true
					break
				}
			}
		}
	}
	require.True(t, found, "前提: 種類の違う2つの道が通るチャンクがある")

	world := testutil.InitTestWorld(t)
	g := newDirtChunk(t, world)
	require.NoError(t, roadFeature{}.place(world, seed, c, cols, g, DefaultGenParams(raws)))

	classed, ok, err := roadSegsAt(raws, seed, c, cols, 0, g.chunkW, g.chunkH, DefaultGenParams(raws).WideArea)
	require.NoError(t, err)
	require.True(t, ok)
	require.Len(t, classed, 2)
	wide, narrow := classed[0], classed[1]
	require.Greater(t, wide.spec.width, narrow.spec.width, "前提: 広い道が先に並ぶ")
	lo := plane.Coord[consts.Tile]{X: c.X.Tiles(g.chunkW), Y: c.Y.Tiles(g.chunkH)}
	narrowBand := roadCrossings(narrow.segs, narrow.spec.width)
	edgeTiles := map[rawschema.TileId]bool{wide.spec.tiles.sidewalk: true, wide.spec.tiles.verge: true}
	tiles := g.tiles.get()
	want, got := map[plane.Coord[consts.Tile]]rawschema.TileId{}, map[plane.Coord[consts.Tile]]rawschema.TileId{}
	opened := 0
	for p, cross := range roadCrossings(wide.segs, wide.spec.width) {
		local := p.Sub(lo)
		if local.X < 0 || local.X >= g.chunkW || local.Y < 0 || local.Y >= g.chunkH {
			continue
		}
		w := crossTerrain(cross, wide.spec.width, wide.spec.tiles)
		if _, in := narrowBand[p]; in && edgeTiles[w] {
			w = narrow.spec.tiles.street
			opened++
		}
		want[local], got[local] = w, tileIDAt(world, tiles, local)
	}
	require.Positive(t, opened, "前提: 狭い道が広い道の歩道を抜ける")
	assert.Equal(t, want, got)
}

// TestRoadCrossings_チャンクの縁にかかる交わりは出入り口の側へ道が続く は、門の通りに寄せた出入り口から真ん中へ折れる道で、
// 交わりの四角がチャンクの西の縁にかかるとき、西の出入り口があれば縁を車道で抜け、無ければ歩道で閉じることを固定する
func TestRoadCrossings_チャンクの縁にかかる交わりは出入り口の側へ道が続く(t *testing.T) {
	t.Parallel()

	const side consts.Tile = 30
	c := plane.Coord[consts.Chunk]{}
	s := streetTiles{street: "asphalt", sidewalk: "sidewalk", sidewalkW: 2}
	edge := func(ports []lanedPort) rawschema.TileId {
		segs := roadChunkSegs(c, ports, roadHub(ports, side, side), 10, side, side)
		return crossTerrain(roadCrossings(segs, 10)[plane.Coord[consts.Tile]{X: 0, Y: side / 2}], 10, s)
	}
	assert.Equal(t, map[string]rawschema.TileId{
		"西の出入り口がある": "asphalt",
		"西の出入り口が無い": "sidewalk",
	}, map[string]rawschema.TileId{
		"西の出入り口がある": edge([]lanedPort{{dir: RoadS, at: urbanStreetW / 2}, {dir: RoadW, at: side / 2}}),
		"西の出入り口が無い": edge([]lanedPort{{dir: RoadS, at: urbanStreetW / 2}, {dir: RoadE, at: side / 2}}),
	})
}
