package plane

import (
	"testing"

	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/stretchr/testify/assert"
)

func TestValueNoise_格子点では格子点の乱数を返す(t *testing.T) {
	t.Parallel()

	for _, p := range []Coord[int]{{X: 0, Y: 0}, {X: 12, Y: -6}, {X: -18, Y: 30}} {
		want := random.HashRoll(random.Mix2D(7, FloorDiv(p.X, 6), FloorDiv(p.Y, 6))).Float64()
		assert.InDelta(t, want, ValueNoise(7, p, 6), 0, "%v", p)
	}
}

func TestValueNoise_格子の間を滑らかにつなぐ(t *testing.T) {
	t.Parallel()

	for x := -20; x < 20; x++ {
		a := ValueNoise(3, Coord[int]{X: x, Y: 5}, 8)
		b := ValueNoise(3, Coord[int]{X: x + 1, Y: 5}, 8)
		assert.GreaterOrEqual(t, a, 0.0)
		assert.Less(t, a, 1.0)
		assert.Less(t, Abs(a-b), 0.3, "隣のマスで値が跳ばない x=%d", x)
	}
}

func TestValueNoiseAt_格子点では格子点の乱数を返す(t *testing.T) {
	t.Parallel()

	want := random.HashRoll(random.Mix2D(9, 2, -3)).Float64()
	assert.InDelta(t, want, ValueNoiseAt(9, Coord[float64]{X: 2, Y: -3}), 0)
}
