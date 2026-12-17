package plane

import "fmt"

// Numeric は int または float64 を基底型とする数値型を表す汎用制約
type Numeric interface {
	~int | ~float64
}

// Coord は2次元座標を表すジェネリック型
type Coord[T Numeric] struct {
	X T
	Y T
}

// String は (x,y) 形式の文字列を返す。ログや座標表示の整形を一箇所に集約する。
func (c Coord[T]) String() string {
	return fmt.Sprintf("(%v,%v)", c.X, c.Y)
}

// Add は2つの座標を成分ごとに加算した座標を返す。
func (c Coord[T]) Add(o Coord[T]) Coord[T] {
	return Coord[T]{X: c.X + o.X, Y: c.Y + o.Y}
}

// Sub は成分ごとに減算した座標を返す。
func (c Coord[T]) Sub(o Coord[T]) Coord[T] {
	return Coord[T]{X: c.X - o.X, Y: c.Y - o.Y}
}

// FloorDiv は負の被除数でも床方向へ丸める整数除算。Go の / はゼロ方向へ丸めるので負側で境界が
// 二重になるのを防ぐ。
func FloorDiv[T ~int](a, b T) T {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}
