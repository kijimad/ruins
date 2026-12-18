package plane

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDistanceMap(t *testing.T) {
	t.Parallel()
	at := func(x, y int) Coord[tile] {
		return Coord[tile]{X: tile(x), Y: tile(y)}
	}
	wall := func(m *DistanceMap[tile], cs ...Coord[tile]) {
		for _, c := range cs {
			m.Block(c)
		}
	}

	t.Run("空いた通路は1マスごとに1遠くなる", func(t *testing.T) {
		t.Parallel()
		m := &DistanceMap[tile]{}
		m.Reset(4, 1)
		m.Spread([]Coord[tile]{at(0, 0)})
		got := make([]int32, 0, 4)
		for x := range 4 {
			d, ok := m.Dist(at(x, 0))
			require.True(t, ok)
			got = append(got, d)
		}
		assert.Equal(t, []int32{0, 1, 2, 3}, got)
	})

	t.Run("縦横の隣がどちらも塞がった角は斜めに抜けない", func(t *testing.T) {
		t.Parallel()
		m := &DistanceMap[tile]{}
		m.Reset(2, 2)
		wall(m, at(1, 0), at(0, 1))
		m.Spread([]Coord[tile]{at(0, 0)})
		_, ok := m.Dist(at(1, 1))
		assert.False(t, ok)
	})

	t.Run("Steps は角の向こうの的へ斜めに抜けない", func(t *testing.T) {
		t.Parallel()
		m := &DistanceMap[tile]{}
		m.Reset(3, 3)
		wall(m, at(1, 0), at(0, 1))
		m.Spread([]Coord[tile]{at(0, 0), at(2, 2)})
		assert.Equal(t, []Coord[tile]{at(2, 2)}, m.Steps(at(1, 1), nil), "角の向こうの (0,0) でなく、斜めに抜けられる (2,2) へ進む")
	})

	t.Run("Steps は自分のマスの重さを数えずに比べ、遠ざかる隣を入れない", func(t *testing.T) {
		t.Parallel()
		m := &DistanceMap[tile]{}
		m.Reset(5, 3)
		m.SetCost(at(2, 1), obstacleCost)
		m.Spread([]Coord[tile]{at(0, 1)})
		assert.Equal(t, []Coord[tile]{at(1, 1), at(1, 0), at(1, 2)}, m.Steps(at(2, 1), nil), "横と後ろの列は、重さ5の自分のマスより近くても下る隣に入れない")
	})

	t.Run("Steps は細い通路では一番小さい隣の1つだけを返す", func(t *testing.T) {
		t.Parallel()
		m := &DistanceMap[tile]{}
		m.Reset(5, 1)
		m.SetCost(at(1, 0), obstacleCost)
		m.Spread([]Coord[tile]{at(0, 0)})
		assert.Equal(t, []Coord[tile]{at(1, 0)}, m.Steps(at(2, 0), nil), "塞がれていても替わりの隣は無く、呼ぶ側は待つ")
	})

	t.Run("的が無ければどのマスにも届かない", func(t *testing.T) {
		t.Parallel()
		m := &DistanceMap[tile]{}
		m.Reset(3, 1)
		m.Spread(nil)
		_, ok := m.Dist(at(1, 0))
		assert.False(t, ok)
	})

	t.Run("地図の外の的は無視し、地図の中の的からの距離だけが広がる", func(t *testing.T) {
		t.Parallel()
		m := &DistanceMap[tile]{}
		m.Reset(3, 1)
		m.Spread([]Coord[tile]{at(0, 0), at(5, 0)})
		got := make([]int32, 0, 3)
		for x := range 3 {
			d, ok := m.Dist(at(x, 0))
			require.True(t, ok)
			got = append(got, d)
		}
		assert.Equal(t, []int32{0, 1, 2}, got, "地図の外の的を加えても地図の中からの距離は変わらない")
	})

	t.Run("Steps は届かないマスからは空を返す", func(t *testing.T) {
		t.Parallel()
		m := &DistanceMap[tile]{}
		m.Reset(3, 1)
		wall(m, at(1, 0))
		m.Spread([]Coord[tile]{at(0, 0)})
		_, ok := m.Dist(at(2, 0))
		require.False(t, ok, "壁の先は届かない")
		assert.Empty(t, m.Steps(at(2, 0), []Coord[tile]{at(0, 0)}), "届かないマスに立っていても進む先は無く、buf の前の中身も残さない")
	})

	t.Run("Steps は距離が一番小さい隣を全て向きの順に返す", func(t *testing.T) {
		t.Parallel()
		m := &DistanceMap[tile]{}
		m.Reset(5, 5)
		m.Spread([]Coord[tile]{at(0, 0)})
		assert.Equal(t, []Coord[tile]{at(2, 1), at(2, 0), at(2, 2)}, m.Steps(at(3, 1), nil))
		assert.Empty(t, m.Steps(at(0, 0), nil), "的の上では進む先が無い")
	})

	t.Run("Reset は前の地図の距離と重みを消す", func(t *testing.T) {
		t.Parallel()
		m := &DistanceMap[tile]{}
		m.Reset(3, 1)
		wall(m, at(1, 0))
		m.Spread([]Coord[tile]{at(0, 0)})
		m.Reset(3, 1)
		_, ok := m.Dist(at(0, 0))
		assert.False(t, ok, "広げる前は届かない")
		m.Spread([]Coord[tile]{at(0, 0)})
		d, ok := m.Dist(at(2, 0))
		require.True(t, ok)
		assert.Equal(t, int32(2), d, "前の壁は残らない")
	})
}

// obstacleCost は塞ぐ物のあるマスの重み
const obstacleCost = 5

func TestDistanceMap_障害物の有無が変わっても使い回した地図は作り直した地図と同じ距離になる(t *testing.T) {
	t.Parallel()

	const size = 6
	build := func(m *DistanceMap[tile], obstacle bool) {
		m.Reset(size, size)
		m.Block(Coord[tile]{X: 2, Y: 1})
		if obstacle {
			m.SetCost(Coord[tile]{X: 2, Y: 2}, obstacleCost)
			m.SetCost(Coord[tile]{X: 3, Y: 4}, obstacleCost)
		}
		m.Spread([]Coord[tile]{{X: 0, Y: 0}})
	}
	dists := func(m *DistanceMap[tile]) []int32 {
		out := make([]int32, 0, size*size)
		for y := range tile(size) {
			for x := range tile(size) {
				d, _ := m.Dist(Coord[tile]{X: x, Y: y})
				out = append(out, d)
			}
		}
		return out
	}

	reused := &DistanceMap[tile]{}
	for _, obstacle := range []bool{true, false, true, false} {
		fresh := &DistanceMap[tile]{}
		build(fresh, obstacle)
		build(reused, obstacle)
		assert.Equal(t, dists(fresh), dists(reused), "障害物=%v", obstacle)
	}
}

func TestDistanceMap_SetCost_1未満の重みはpanicする(t *testing.T) {
	t.Parallel()

	m := &DistanceMap[tile]{}
	m.Reset(2, 2)
	assert.Panics(t, func() { m.SetCost(Coord[tile]{X: 0, Y: 0}, 0) })
	assert.Panics(t, func() { m.SetCost(Coord[tile]{X: 0, Y: 0}, -1) })
}
