package tileview

import (
	"math"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
)

// Projector はタイル座標を画面の座標へ写す。真上からの平行投影で、倍率は等倍に固定する
type Projector struct {
	// origin はタイル (0,0) の北西の角が来る画面の位置
	origin plane.Coord[consts.ScreenPixel]
	// sw は画面の幅。見えるタイルの範囲を求めるのに使う
	sw int
	// sh は画面の高さ
	sh int
}

// NewProjector は center のタイルの中心が画面の中心に来る投影を組む
func NewProjector(center plane.Coord[consts.Tile], sw, sh int) Projector {
	ts := consts.ScreenPixel(consts.TileSize)
	return Projector{
		origin: plane.Coord[consts.ScreenPixel]{
			X: consts.ScreenPixel(sw/2) - (consts.ScreenPixel(center.X)+0.5)*ts,
			Y: consts.ScreenPixel(sh/2) - (consts.ScreenPixel(center.Y)+0.5)*ts,
		},
		sw: sw,
		sh: sh,
	}
}

// TileCorners はタイルの四隅を返す。並びは北西・北東・南東・南西
func (p Projector) TileCorners(c plane.Coord[consts.Tile]) [4]plane.Coord[consts.ScreenPixel] {
	x, y := float64(c.X), float64(c.Y)
	return [4]plane.Coord[consts.ScreenPixel]{
		p.at(x, y),
		p.at(x+1, y),
		p.at(x+1, y+1),
		p.at(x, y+1),
	}
}

// TileCenter はタイルの中心を返す
func (p Projector) TileCenter(c plane.Coord[consts.Tile]) plane.Coord[consts.ScreenPixel] {
	return p.at(float64(c.X)+0.5, float64(c.Y)+0.5)
}

// TileTop はマスの上の辺の中点を返す。頭上に出す数字や印の基準にする
func (p Projector) TileTop(c plane.Coord[consts.Tile]) plane.Coord[consts.ScreenPixel] {
	return p.at(float64(c.X)+0.5, float64(c.Y))
}

// VisibleTiles は画面に掛かるタイルの矩形を返す。両端を含む
func (p Projector) VisibleTiles() (lo, hi plane.Coord[consts.Tile]) {
	ts := float64(consts.TileSize)
	ox, oy := float64(p.origin.X), float64(p.origin.Y)
	lo = plane.Coord[consts.Tile]{
		X: consts.Tile(math.Floor(-ox / ts)),
		Y: consts.Tile(math.Floor(-oy / ts)),
	}
	hi = plane.Coord[consts.Tile]{
		X: consts.Tile(math.Ceil((float64(p.sw)-ox)/ts)) - 1,
		Y: consts.Tile(math.Ceil((float64(p.sh)-oy)/ts)) - 1,
	}
	return lo, hi
}

// at はタイル座標で測った点を画面の座標へ写す
func (p Projector) at(x, y float64) plane.Coord[consts.ScreenPixel] {
	ts := consts.ScreenPixel(consts.TileSize)
	return plane.Coord[consts.ScreenPixel]{
		X: p.origin.X + consts.ScreenPixel(x)*ts,
		Y: p.origin.Y + consts.ScreenPixel(y)*ts,
	}
}
