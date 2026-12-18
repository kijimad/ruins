package plane

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func blocksAt(cs ...Coord[int]) func(Coord[int]) bool {
	set := map[Coord[int]]bool{}
	for _, c := range cs {
		set[c] = true
	}
	return func(c Coord[int]) bool { return set[c] }
}

func TestLineOfSight(t *testing.T) {
	t.Parallel()

	t.Run("遮るマスがなければ見える", func(t *testing.T) {
		t.Parallel()
		assert.True(t, LineOfSight(Coord[int]{X: 0, Y: 0}, Coord[int]{X: 5, Y: 5}, blocksAt()))
	})

	t.Run("途中に遮るマスがあれば見えない", func(t *testing.T) {
		t.Parallel()
		assert.False(t, LineOfSight(Coord[int]{X: 0, Y: 0}, Coord[int]{X: 5, Y: 5}, blocksAt(Coord[int]{X: 2, Y: 2})))
	})

	t.Run("起点は遮らない", func(t *testing.T) {
		t.Parallel()
		// 通れて見通せない置物の上に立つと、起点のマスが遮るマスに載る
		blocks := blocksAt(Coord[int]{X: 0, Y: 0})
		assert.True(t, LineOfSight(Coord[int]{X: 0, Y: 0}, Coord[int]{X: 3, Y: 1}, blocks))
		assert.True(t, LineOfSight(Coord[int]{X: 0, Y: 0}, Coord[int]{X: -2, Y: 0}, blocks))
	})

	t.Run("終点は遮らない", func(t *testing.T) {
		t.Parallel()
		assert.True(t, LineOfSight(Coord[int]{X: 0, Y: 0}, Coord[int]{X: 3, Y: 3}, blocksAt(Coord[int]{X: 3, Y: 3})))
	})

	t.Run("隣のマスは間が無いので見える", func(t *testing.T) {
		t.Parallel()
		blocks := blocksAt(Coord[int]{X: 5, Y: 5}, Coord[int]{X: 6, Y: 5})
		assert.True(t, LineOfSight(Coord[int]{X: 5, Y: 5}, Coord[int]{X: 6, Y: 5}, blocks))
	})

	t.Run("始点と終点が同じなら間のマスが無いので見える", func(t *testing.T) {
		t.Parallel()
		c := Coord[int]{X: 3, Y: 3}
		assert.True(t, LineOfSight(c, c, blocksAt(c)))
	})

	t.Run("縦と横のまっすぐな線は軸の上だけを通る", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, []Coord[int]{{X: 2, Y: 1}, {X: 2, Y: 2}}, Line(Coord[int]{X: 2, Y: 0}, Coord[int]{X: 2, Y: 3}))
		assert.Equal(t, []Coord[int]{{X: 1, Y: 2}, {X: 0, Y: 2}}, Line(Coord[int]{X: 2, Y: 2}, Coord[int]{X: -1, Y: 2}))
		assert.False(t, LineOfSight(Coord[int]{X: 2, Y: 0}, Coord[int]{X: 2, Y: 3}, blocksAt(Coord[int]{X: 2, Y: 2})))
		assert.True(t, LineOfSight(Coord[int]{X: 2, Y: 0}, Coord[int]{X: 2, Y: 3}, blocksAt(Coord[int]{X: 3, Y: 2})), "軸の外のマスは見ない")
	})

	t.Run("Line の通るマスで遮る", func(t *testing.T) {
		t.Parallel()
		from, to := Coord[int]{X: 0, Y: 0}, Coord[int]{X: 7, Y: 3}
		for _, c := range Line(from, to) {
			assert.False(t, LineOfSight(from, to, blocksAt(c)), "%v で遮る", c)
		}
	})
}

func TestFieldOfView(t *testing.T) {
	t.Parallel()

	origin := Coord[int]{X: 10, Y: 10}
	all := func(Coord[int]) bool { return true }
	// 東に1マス空けた壁。壁の向こうの東の列は見えない
	blocks := blocksAt(Coord[int]{X: 12, Y: 10})

	got := map[Coord[int]]bool{}
	FieldOfView(origin, 3, all, blocks, func(c Coord[int], visible bool) {
		got[c] = visible
	})

	assert.Len(t, got, 49, "四角の7×7マスを全て調べる")
	assert.True(t, got[Coord[int]{X: 12, Y: 10}], "壁そのものは見える")
	assert.False(t, got[Coord[int]{X: 13, Y: 10}], "壁の向こうは見えない")
	assert.True(t, got[Coord[int]{X: 11, Y: 10}], "隣は見える")
	assert.True(t, got[Coord[int]{X: 7, Y: 10}], "反対側は見える")
}

func TestFieldOfView_隣のマスは遮られても見える(t *testing.T) {
	t.Parallel()

	origin := Coord[int]{X: 0, Y: 0}
	all := func(Coord[int]) bool { return true }
	everything := func(Coord[int]) bool { return true }

	visible := map[Coord[int]]bool{}
	FieldOfView(origin, 2, all, everything, func(c Coord[int], v bool) {
		if v {
			visible[c] = true
		}
	})

	assert.Len(t, visible, 9, "自分と隣の3×3だけが見える")
}

func TestFieldOfView_withinが偽のマスは渡さない(t *testing.T) {
	t.Parallel()

	origin := Coord[int]{X: 0, Y: 0}
	onlyRow := func(c Coord[int]) bool { return c.Y == 0 }

	var visited []Coord[int]
	FieldOfView(origin, 2, onlyRow, blocksAt(), func(c Coord[int], _ bool) {
		visited = append(visited, c)
	})

	assert.Equal(t, []Coord[int]{{X: -2}, {X: -1}, {X: 0}, {X: 1}, {X: 2}}, visited)
}
