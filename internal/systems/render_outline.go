package systems

import (
	"github.com/hajimehoshi/ebiten/v2"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// outlined は e を外枠で囲うかを返す。手を出せる物として、ターンで動き死んでいない物と、床にある拾える物を囲う
func outlined(world w.World, e ecs.Entity) bool {
	return (world.Components.TurnBased.Has(e) && !world.Components.Dead.Has(e)) || query.IsPickable(e, world)
}

// outlineOffsets は外枠を描くために形の面をずらす向き。絵の画素で上下左右に1つずつ
var outlineOffsets = [4][2]float64{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}

// appendOutline は d の絵の形に沿った1画素の白い外枠を積む。silhouette は d の絵と同じ並びで形だけを白で抜いた画像で、
// これを上下左右へ1画素ずらして外枠の段に描き、上の段に描く元の絵が内側を覆う。乗算色は d と同じにして、光に合わせて暗くする。
// 外枠の段は立つ物の段より下なので、隣のマスの物の絵には重ならず、同じマスに置かれた物にはその部分を覆われる
func appendOutline(draws []spriteDraw, d spriteDraw, silhouette *ebiten.Image) []spriteDraw {
	if silhouette == nil {
		return draws
	}
	for _, o := range outlineOffsets {
		s := d
		s.atlas = silhouette
		s.layer = drawLayerOutline
		var g ebiten.GeoM
		g.Translate(o[0], o[1])
		g.Concat(d.geo)
		s.geo = g
		draws = append(draws, s)
	}
	return draws
}
