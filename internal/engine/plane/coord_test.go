package plane

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCoord_String(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		c    Coord[int]
		want string
	}{
		{"正の座標", Coord[int]{X: 1, Y: 2}, "(1,2)"},
		{"ゼロ", Coord[int]{X: 0, Y: 0}, "(0,0)"},
		{"負の座標", Coord[int]{X: -3, Y: -4}, "(-3,-4)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.c.String())
		})
	}
}

func TestCoord_Add(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		a    Coord[int]
		b    Coord[int]
		want Coord[int]
	}{
		{"正同士", Coord[int]{X: 1, Y: 2}, Coord[int]{X: 3, Y: 4}, Coord[int]{X: 4, Y: 6}},
		{"ゼロを足す", Coord[int]{X: 5, Y: 5}, Coord[int]{X: 0, Y: 0}, Coord[int]{X: 5, Y: 5}},
		{"負を足すと減る", Coord[int]{X: 5, Y: 5}, Coord[int]{X: -2, Y: -3}, Coord[int]{X: 3, Y: 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.a.Add(tt.b))
		})
	}
}

func TestCoord_Sub(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		a    Coord[int]
		b    Coord[int]
		want Coord[int]
	}{
		{"正同士", Coord[int]{X: 5, Y: 6}, Coord[int]{X: 3, Y: 4}, Coord[int]{X: 2, Y: 2}},
		{"ゼロを引く", Coord[int]{X: 5, Y: 5}, Coord[int]{X: 0, Y: 0}, Coord[int]{X: 5, Y: 5}},
		{"引いた結果が負になる", Coord[int]{X: 1, Y: 1}, Coord[int]{X: 3, Y: 4}, Coord[int]{X: -2, Y: -3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.a.Sub(tt.b))
		})
	}
}

func TestCoord_Add_float64座標を加算する(t *testing.T) {
	t.Parallel()

	// WorldPixel/ScreenPixel は float64 基底なので、ジェネリックが float でも動くことを確認する。
	a := Coord[float64]{X: 1.5, Y: 2.5}
	b := Coord[float64]{X: 0.5, Y: 1.0}
	assert.Equal(t, Coord[float64]{X: 2.0, Y: 3.5}, a.Add(b))
}

func TestCoord_Sub_float64座標を減算する(t *testing.T) {
	t.Parallel()

	a := Coord[float64]{X: 3.5, Y: 2.0}
	b := Coord[float64]{X: 1.0, Y: 2.5}
	assert.Equal(t, Coord[float64]{X: 2.5, Y: -0.5}, a.Sub(b))
}

func TestFloorDiv(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		a, b chunk
		want chunk
	}{
		{"正で割り切れる", 6, 3, 2},
		{"正で余りあり", 7, 3, 2},
		{"ゼロ", 0, 3, 0},
		{"負で割り切れる", -3, 3, -1},
		{"負で余りあり床方向へ", -1, 3, -1},
		{"負で余りあり床方向へ2", -4, 3, -2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, c.want, FloorDiv(c.a, c.b), "名前付きの型でも床方向へ丸める")
			assert.Equal(t, int(c.want), FloorDiv(int(c.a), int(c.b)), "int 版も同じ結果")
		})
	}
}

type chunk int
