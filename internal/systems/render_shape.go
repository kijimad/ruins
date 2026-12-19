package systems

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// linkedAt は画面に掛かるマスのうち、linked の置物がある座標の集合を返す
func linkedAt(world w.World, view spriteView) map[plane.Coord[consts.Tile]]bool {
	linked := map[plane.Coord[consts.Tile]]bool{}
	q := query.ActiveFilter2[gc.SpriteRender, gc.GridElement](world).Without(ecs.C[gc.Tile]()).Query()
	for q.Next() {
		c := world.Components.GridElement.Get(q.Entity()).Coord
		if view.contains(c) && world.Components.SpriteRender.Get(q.Entity()).Shape == rawschema.Linked {
			linked[c] = true
		}
	}
	return linked
}

// linkedSpan はマスの中で板が占める範囲。絵も同じ割合で切り出す
type linkedSpan struct {
	// northSouth は板が北から南へ伸びるか。偽なら西から東へ伸びる
	northSouth bool
	// from は板の始まり。マスの北か西の端を0、反対の端を1とする割合
	from float64
	// to は板の終わり。from と同じ割合で測る
	to float64
}

// linkedSpans はマス c の格子の板を返す。東西と南北の両方につなぐ隣 linked があれば、隣のある方向へだけ中心から端まで伸ばす。
// 片方の軸だけなら、その軸に沿ってマスの端から端まで渡す。隣が無ければ東西に渡す
func linkedSpans(c plane.Coord[consts.Tile], linked func(plane.Coord[consts.Tile]) bool) []linkedSpan {
	east, west := linked(c.Add(consts.East.Delta())), linked(c.Add(consts.West.Delta()))
	north, south := linked(c.Add(consts.North.Delta())), linked(c.Add(consts.South.Delta()))
	ew, ns := east || west, north || south
	switch {
	case ew && ns:
		var spans []linkedSpan
		if west {
			spans = append(spans, linkedSpan{from: 0, to: 0.5})
		}
		if east {
			spans = append(spans, linkedSpan{from: 0.5, to: 1})
		}
		if north {
			spans = append(spans, linkedSpan{northSouth: true, from: 0, to: 0.5})
		}
		if south {
			spans = append(spans, linkedSpan{northSouth: true, from: 0.5, to: 1})
		}
		return spans
	case ns:
		return []linkedSpan{{northSouth: true, from: 0, to: 1}}
	default:
		return []linkedSpan{{from: 0, to: 1}}
	}
}

// linkedSpanSprite は格子の板1枚の絵の矩形と写し方を返す。矩形 b の絵の横の from から to までを切り出し、
// 南北の板は90度回して縦に並べる
func linkedSpanSprite(b image.Rectangle, c plane.Coord[consts.Tile], s linkedSpan) (image.Rectangle, ebiten.GeoM) {
	x0 := b.Min.X + int(math.Round(float64(b.Dx())*s.from))
	x1 := b.Min.X + int(math.Round(float64(b.Dx())*s.to))
	sub := image.Rect(x0, b.Min.Y, x1, b.Max.Y)
	if !s.northSouth {
		return sub, fitRect(x1-x0, b.Dy(), float64(c.X)+s.from, float64(c.Y), s.to-s.from, 1)
	}
	var g ebiten.GeoM
	g.Scale(1/float64(x1-x0), 1/float64(b.Dy()))
	g.Translate(-0.5, -0.5)
	g.Rotate(math.Pi / 2)
	g.Scale(1, s.to-s.from)
	g.Translate(float64(c.X)+0.5, float64(c.Y)+(s.from+s.to)/2)
	return sub, g
}

// insetThickness は開いた扉の板の厚み。単位はタイル
const insetThickness = 0.2

// openInsetGap は開いた扉の板と脇の壁のあいだ。単位はタイル
const openInsetGap = 0.08

// connections は壁にはめる置物が、北・東・南・西の隣とつながるか
type connections struct {
	// north は北の隣とつながるか
	north bool
	// east は東の隣とつながるか
	east bool
	// south は南の隣とつながるか
	south bool
	// west は西の隣とつながるか
	west bool
}

// alongX は、つながりから壁にはめる置物が東西に並ぶかを返す。東西のどちらかとつながるか、どの向きともつながらなければ東西に並べる
func (c connections) alongX() bool {
	return c.west || c.east || (!c.north && !c.south)
}

// insetConnections は c の置物が、隣の壁 walls とつながるかを返す
func insetConnections(walls map[plane.Coord[consts.Tile]]bool, c plane.Coord[consts.Tile]) connections {
	at := func(dx, dy consts.Tile) bool {
		return walls[c.Add(plane.Coord[consts.Tile]{X: dx, Y: dy})]
	}
	return connections{north: at(0, -1), east: at(1, 0), south: at(0, 1), west: at(-1, 0)}
}

// openInsetGeoM は開いた扉の絵を、開口部と直角に立てた細い板としてつながる壁の脇へ寄せて写す。
// 東西に並ぶ扉は絵を90度回して縦の板にし、東だけとつながるとき東、それ以外は西の脇へ寄せる。
// 南北に並ぶ扉は横の板にし、南だけとつながるとき南、それ以外は北の脇へ寄せる
func openInsetGeoM(w, h int, c plane.Coord[consts.Tile], conn connections) ebiten.GeoM {
	var g ebiten.GeoM
	g.Scale(1/float64(w), 1/float64(h))
	g.Translate(-0.5, -0.5)
	near := openInsetGap + insetThickness/2
	if conn.alongX() {
		g.Rotate(math.Pi / 2)
		g.Scale(insetThickness, 1)
		x := near
		if conn.east && !conn.west {
			x = 1 - near
		}
		g.Translate(float64(c.X)+x, float64(c.Y)+0.5)
		return g
	}
	g.Scale(1, insetThickness)
	y := near
	if conn.south && !conn.north {
		y = 1 - near
	}
	g.Translate(float64(c.X)+0.5, float64(c.Y)+y)
	return g
}
