package overworld

import (
	"math"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
)

// valueNoise は絶対タイル座標 p の値ノイズを [0, 1) で返す。間隔 cell の格子点の乱数を滑らかに補間する
func valueNoise(seed uint64, p plane.Coord[consts.Tile], cell consts.Tile) float64 {
	cx, cy := plane.FloorDiv(p.X, cell), plane.FloorDiv(p.Y, cell)
	fx := smoothstep(float64(p.X-cx*cell) / float64(cell))
	fy := smoothstep(float64(p.Y-cy*cell) / float64(cell))
	corner := func(dx, dy consts.Tile) float64 {
		return random.HashRoll(random.Mix2D(seed, cx+dx, cy+dy)).Float64()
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

// noiseAt は格子の単位で測った位置 (x, y) の値ノイズを [0, 1) で返す。格子点の乱数を滑らかに補間する。
// チャンクの真ん中とタイルのように細かさの違う位置を、同じ格子の上で測るのに使う
func noiseAt(seed uint64, x, y float64) float64 {
	cx, cy := math.Floor(x), math.Floor(y)
	fx, fy := smoothstep(x-cx), smoothstep(y-cy)
	corner := func(dx, dy int) float64 {
		return random.HashRoll(random.Mix2D(seed, int(cx)+dx, int(cy)+dy)).Float64()
	}
	top := lerp(corner(0, 0), corner(1, 0), fx)
	bottom := lerp(corner(0, 1), corner(1, 1), fx)
	return lerp(top, bottom, fy)
}
