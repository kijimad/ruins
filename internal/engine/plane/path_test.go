package plane

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFindPath(t *testing.T) {
	t.Parallel()

	// 3×3 の中央の列を、下の段だけ空けて塞ぐ
	walls := map[Coord[int]]bool{{X: 1, Y: 0}: true, {X: 1, Y: 1}: true}
	walkable := func(c Coord[int]) bool {
		return c.X >= 0 && c.Y >= 0 && c.X < 3 && c.Y < 3 && !walls[c]
	}

	t.Run("回り道を始点と終点を含めて返す", func(t *testing.T) {
		t.Parallel()
		got := FindPath(Coord[int]{X: 0, Y: 0}, Coord[int]{X: 2, Y: 0}, walkable)
		assert.Equal(t, []Coord[int]{
			{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 0, Y: 2}, {X: 1, Y: 2}, {X: 2, Y: 2}, {X: 2, Y: 1}, {X: 2, Y: 0},
		}, got)
	})

	t.Run("始点と終点が同じなら1マスの道", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, []Coord[int]{{X: 0, Y: 0}}, FindPath(Coord[int]{}, Coord[int]{}, walkable))
	})

	t.Run("終点が通れなければ nil", func(t *testing.T) {
		t.Parallel()
		assert.Nil(t, FindPath(Coord[int]{X: 0, Y: 0}, Coord[int]{X: 1, Y: 0}, walkable))
	})

	t.Run("届かなければ nil", func(t *testing.T) {
		t.Parallel()
		closed := func(c Coord[int]) bool { return walkable(c) && c.Y < 2 }
		assert.Nil(t, FindPath(Coord[int]{X: 0, Y: 0}, Coord[int]{X: 2, Y: 0}, closed))
	})
}
