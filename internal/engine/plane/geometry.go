package plane

import "math"

// Distance は2点間のユークリッド距離を返す
func Distance(x0, y0, x1, y1 float64) float64 {
	dx := x0 - x1
	dy := y0 - y1
	return math.Sqrt(dx*dx + dy*dy)
}

// IsAdjacent は2点が隣接しているかを判定する。チェビシェフ距離が1以下で同一座標でない場合にtrueを返す
func IsAdjacent[T Numeric](a, b Coord[T]) bool {
	dx := Abs(a.X - b.X)
	dy := Abs(a.Y - b.Y)
	if dx == 0 && dy == 0 {
		return false
	}
	return dx <= 1 && dy <= 1
}

// Line はブレゼンハムの線で2点間の座標列を返す。始点と終点は含まない
func Line[T ~int](from, to Coord[T]) []Coord[T] {
	var points []Coord[T]
	// 遮らないと答えて間のマスを全て集める
	LineOfSight(from, to, func(c Coord[T]) bool {
		points = append(points, c)
		return false
	})
	return points
}

// Chebyshev は2点間のチェビシェフ距離を返す。距離はタイル数などの int
func Chebyshev[T Numeric](a, b Coord[T]) int {
	dx := Abs(a.X - b.X)
	dy := Abs(a.Y - b.Y)
	if dx > dy {
		return int(dx)
	}
	return int(dy)
}

// WithinRect は center から見て coord が縦横別の半径 ext の矩形に入るかを返す。境界を含む。
func WithinRect[T Numeric](coord, center, ext Coord[T]) bool {
	return Abs(coord.X-center.X) <= ext.X && Abs(coord.Y-center.Y) <= ext.Y
}

// Abs は絶対値を返す。基底が int か float64 の名前付きの型でも使える
func Abs[T Numeric](x T) T {
	if x < 0 {
		return -x
	}
	return x
}
