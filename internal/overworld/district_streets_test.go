package overworld

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/maptemplate"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStreetsOf_つなぐ並べ方は門から全ての入口へ1つの網でつながる は、実 raw の街路をつなぐ並べ方の区域を種を変えて集め、
// 北と南の門の帯と全ての区画の入口の前の帯が街路になり、街路が北の門の帯から1つの網でつながり、格子より少ない帯で済むことを固定する。
// 門の帯が街路にならなければ、区域の外の道は門で行き止まりになる
func TestStreetsOf_つなぐ並べ方は門から全ての入口へ1つの網でつながる(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	const cols consts.Chunk = 15
	var sites []districtSite
	for seed := uint64(1); seed <= 8; seed++ {
		for y := consts.Chunk(-300); y <= 0; y++ {
			for x := range cols {
				r, ok := districtAt(raws, seed, plane.Coord[consts.Chunk]{X: x, Y: y}, cols, 0, DefaultGenParams(raws).WideArea)
				if !ok || r.kind.StreetLayout == nil || *r.kind.StreetLayout != rawschema.StreetLayoutConnected || r.anchor != (plane.Coord[consts.Chunk]{X: x, Y: y}) {
					continue
				}
				sites = append(sites, r)
			}
		}
	}
	require.GreaterOrEqual(t, len(sites), 20, "前提: 街路をつなぐ並べ方の区域が十分ある")

	for _, r := range sites {
		lots := lotsOf(raws, zoneCatalogFrom(raws), r, 0, DefaultGenParams(raws).WideArea)
		s := streetsOf(r, lots)
		require.False(t, s.all)

		var missing []plane.Coord[consts.Chunk]
		for _, b := range lots {
			if !s.has(streetBand{l: b.anchor.Add(b.entrance())}) {
				missing = append(missing, b.anchor)
			}
		}
		assert.Empty(t, missing, "%s: 全ての区画の入口の前が街路", r.kind.Id)

		north, south := gateColumns(r, lots)
		start := streetBand{l: plane.Coord[consts.Chunk]{X: north - r.anchor.X}, west: true}
		require.True(t, s.has(start), "%s: 北の門の帯が街路", r.kind.Id)
		assert.True(t, s.chunkBands(start.l).northWest, "%s: 北の門の隅は区域の外へ道が続く", r.kind.Id)
		assert.True(t, s.has(streetBand{l: plane.Coord[consts.Chunk]{X: south - r.anchor.X, Y: r.h - 1}, west: true}), "%s: 南の門の帯が街路", r.kind.Id)
		reached := map[plane.Coord[consts.Chunk]]bool{}
		for _, c := range start.ends() {
			reached[c] = true
		}
		for grown := true; grown; {
			grown = false
			for b := range s.bands {
				e := b.ends()
				if reached[e[0]] != reached[e[1]] {
					reached[e[0]], reached[e[1]] = true, true
					grown = true
				}
			}
		}
		var isolated []streetBand
		for b := range s.bands {
			if !reached[b.ends()[0]] {
				isolated = append(isolated, b)
			}
		}
		assert.Empty(t, isolated, "%s: 街路は1つの網につながる", r.kind.Id)
		assert.Less(t, len(s.bands), int(2*r.w*r.h), "%s: 格子より少ない帯で済む", r.kind.Id)
	}
}

// TestStreetTerrain_北西の隅は来る帯で塗り分ける は、北西の隅のマスが、東西と南北の両方の帯が来れば来る向きで縁を塗り分けた交わりに、
// 片方だけが来ればその帯の続きに、どちらも来なければ下地になることを固定する
func TestStreetTerrain_北西の隅は来る帯で塗り分ける(t *testing.T) {
	t.Parallel()

	s := streetTiles{street: "asphalt", sidewalk: "sidewalk", sidewalkW: 2, centerLine: [numDirections]rawschema.TileId{"line_n", "line_e", "line_s", "line_w"}}
	// 隅の中の (4, 1) は、東西の帯では北から2列目の歩道、南北の帯では西から5列目の中央線に当たる
	assert.Equal(t, map[string]rawschema.TileId{
		"四方の帯":     "asphalt",
		"東と南へ曲がる角": "sidewalk",
		"東西の帯だけ":   "sidewalk",
		"南北の帯だけ":   "line_e",
		"どちらも来ない":  maptemplate.GroundTerrain,
		"帯の外の北の帯":  maptemplate.GroundTerrain,
		"北の帯が街路の所": "sidewalk",
	}, map[string]rawschema.TileId{
		"四方の帯":     streetTerrain(4, 1, s, allStreetBands),
		"東と南へ曲がる角": streetTerrain(4, 1, s, chunkStreetBands{north: true, west: true}),
		"東西の帯だけ":   streetTerrain(4, 1, s, chunkStreetBands{westNorth: true}),
		"南北の帯だけ":   streetTerrain(4, 1, s, chunkStreetBands{northWest: true}),
		"どちらも来ない":  streetTerrain(4, 1, s, chunkStreetBands{}),
		"帯の外の北の帯":  streetTerrain(15, 1, s, chunkStreetBands{west: true, westNorth: true}),
		"北の帯が街路の所": streetTerrain(15, 1, s, chunkStreetBands{north: true}),
	})
}
