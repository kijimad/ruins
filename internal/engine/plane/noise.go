package plane

import (
	"math"

	"github.com/kijimaD/ruins/internal/engine/random"
)

// ValueNoise は間隔 cell の格子点の乱数を滑らかに補間し、[0, 1) を返す。cell は正の数で渡す
func ValueNoise[T ~int](seed uint64, p Coord[T], cell T) float64 {
	cx, cy := FloorDiv(p.X, cell), FloorDiv(p.Y, cell)
	fx := smoothstep(float64(p.X-cx*cell) / float64(cell))
	fy := smoothstep(float64(p.Y-cy*cell) / float64(cell))
	corner := func(dx, dy T) float64 {
		return random.HashRoll(random.Mix2D(seed, cx+dx, cy+dy)).Float64()
	}
	top := lerp(corner(0, 0), corner(1, 0), fx)
	bottom := lerp(corner(0, 1), corner(1, 1), fx)
	return lerp(top, bottom, fy)
}

// ValueNoiseAt は格子の単位で測った位置 p の値ノイズを [0, 1) で返す。格子の間隔より細かい位置を、同じ格子の上で測るのに使う
func ValueNoiseAt(seed uint64, p Coord[float64]) float64 {
	cx, cy := math.Floor(p.X), math.Floor(p.Y)
	fx, fy := smoothstep(p.X-cx), smoothstep(p.Y-cy)
	corner := func(dx, dy int) float64 {
		return random.HashRoll(random.Mix2D(seed, int(cx)+dx, int(cy)+dy)).Float64()
	}
	top := lerp(corner(0, 0), corner(1, 0), fx)
	bottom := lerp(corner(0, 1), corner(1, 1), fx)
	return lerp(top, bottom, fy)
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func smoothstep(t float64) float64 {
	return t * t * (3 - 2*t)
}
