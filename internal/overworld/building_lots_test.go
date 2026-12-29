package overworld

import (
	"cmp"
	"maps"
	"slices"
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
)

// rowsDistrict は南の端から rows 行を lots で絞った層が占め、残りの行を全てに建てる層が占める区域を返す
func rowsDistrict(rows, lots int) *rawschema.District {
	return &rawschema.District{
		Pattern: rawschema.DistrictPatternRows,
		Layers:  []rawschema.DistrictLayer{{Rows: new(rows), Lots: new(lots)}, {}},
	}
}

// sortedChunks は集合の真の座標を行優先で並べて返す
func sortedChunks(set map[plane.Coord[consts.Chunk]]bool) []plane.Coord[consts.Chunk] {
	keys := slices.Collect(maps.Keys(set))
	slices.SortFunc(keys, func(a, b plane.Coord[consts.Chunk]) int {
		return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X))
	})
	return keys
}

func TestBuildSet(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		site districtSite
		want []plane.Coord[consts.Chunk]
	}{
		{
			name: "数を絞った層は南の辺の中央の門に一番近いチャンクにだけ建て、絞らない層は全てに建てる",
			site: districtSite{kind: rowsDistrict(1, 1), w: 3, h: 2},
			want: []plane.Coord[consts.Chunk]{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 2, Y: 0}, {X: 1, Y: 1}},
		},
		{
			name: "門からの近さは横のずれと北への深さの和で測り、隅を最後に回す",
			site: districtSite{kind: rowsDistrict(2, 4), w: 3, h: 2},
			want: []plane.Coord[consts.Chunk]{{X: 1, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 2, Y: 1}},
		},
		{
			name: "層のチャンクより多い数を書いても層の全てに建てるだけで溢れない",
			site: districtSite{kind: rowsDistrict(1, 5), w: 3, h: 2},
			want: []plane.Coord[consts.Chunk]{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 2, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 2, Y: 1}},
		},
		{
			name: "数を絞った層が2つあれば層ごとに数だけ選ぶ",
			site: districtSite{kind: &rawschema.District{
				Pattern: rawschema.DistrictPatternRows,
				Layers:  []rawschema.DistrictLayer{{Rows: new(1), Lots: new(1)}, {Lots: new(1)}},
			}, w: 3, h: 3},
			want: []plane.Coord[consts.Chunk]{{X: 1, Y: 1}, {X: 1, Y: 2}},
		},
		{
			name: "数0の層には1つも建てない",
			site: districtSite{kind: rowsDistrict(1, 0), w: 3, h: 2},
			want: []plane.Coord[consts.Chunk]{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 2, Y: 0}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, sortedChunks(tt.site.buildSet()))
		})
	}
}

func TestBuildSet_門から同じ近さのチャンクは区域のseedで選び分ける(t *testing.T) {
	t.Parallel()

	gate := plane.Coord[consts.Chunk]{X: 2, Y: 0}
	tied := []plane.Coord[consts.Chunk]{{X: 1, Y: 0}, {X: 3, Y: 0}}
	picked := map[plane.Coord[consts.Chunk]]bool{}
	for seed := range uint64(32) {
		r := districtSite{kind: rowsDistrict(1, 2), w: 5, h: 1, seed: seed}
		got := sortedChunks(r.buildSet())
		assert.Len(t, got, 2, "seed %d", seed)
		assert.Contains(t, got, gate, "門の真上は近さで必ず選ぶ。seed %d", seed)
		for _, c := range got {
			if c != gate {
				assert.Contains(t, tied, c, "門の隣の2つの片方を選ぶ。seed %d", seed)
				picked[c] = true
			}
		}
	}
	assert.Len(t, picked, 2, "seed によって門の隣のどちらも選ばれる")
}

func TestBuilds_選ばれなかったチャンクには建てない(t *testing.T) {
	t.Parallel()

	r := districtSite{kind: rowsDistrict(1, 1), w: 3, h: 1}
	assert.True(t, r.builds(plane.Coord[consts.Chunk]{X: 1, Y: 0}))
	assert.False(t, r.builds(plane.Coord[consts.Chunk]{X: 0, Y: 0}))
	assert.False(t, r.builds(plane.Coord[consts.Chunk]{X: 2, Y: 0}))
}
