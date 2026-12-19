package systems

import (
	"image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// idlePhaseStep は entity の ID 1つあたりにずらす揺れの位相のフレーム数。素数にして、周期の約数と揃わないようにする
const idlePhaseStep = 37

// idleOffset は回数 tick の揺れを、右へずらす dx、上へずらす dy、中ほどより上を下げる sink の画素で返す。
// 揺れは回数0で0になり、最大の幅へ届いて0へ戻る
func idleOffset(m gc.IdleMotion, tick int64) (dx, dy, sink int) {
	if m.Period <= 0 {
		return 0, 0, 0
	}
	pos := tick % int64(m.Period)
	if pos < 0 {
		pos += int64(m.Period)
	}
	var v float64
	switch m.Wave {
	case rawschema.IdleWaveSmooth:
		v = (1 - math.Cos(2*math.Pi*float64(pos)/float64(m.Period))) / 2
	case rawschema.IdleWaveStep:
		if pos*2 >= int64(m.Period) {
			v = 1
		}
	}
	scale := func(n int) int { return int(math.Round(v * float64(n))) }
	return scale(m.ShiftX), scale(m.ShiftY), scale(m.Sink)
}

// appendIdle は d を揺れの分だけずらして積む。ずらしは絵の画素の整数で掛け、引き伸ばさない。
// sink があれば絵を上下2枚に分け、中ほどの行より上の矩形を sink 画素下げ、下の矩形は上から sink 行を削って元の位置に置く。
// どの行も一度しか写らず、絵は足元を動かさずに sink 画素だけ縦に縮む
func appendIdle(draws []spriteDraw, d spriteDraw, dx, dy, sink int) []spriteDraw {
	h := d.src.Dy()
	mid := h / 2
	sink = min(sink, h-mid)
	shifted := func(src image.Rectangle, x, y int) spriteDraw {
		s := d
		s.src = src
		var g ebiten.GeoM
		g.Translate(float64(x), float64(y))
		g.Concat(d.geo)
		s.geo = g
		return s
	}
	if sink == 0 {
		return append(draws, shifted(d.src, dx, -dy))
	}
	upper := image.Rect(d.src.Min.X, d.src.Min.Y, d.src.Max.X, d.src.Min.Y+mid)
	lower := image.Rect(d.src.Min.X, d.src.Min.Y+mid+sink, d.src.Max.X, d.src.Max.Y)
	return append(draws, shifted(upper, dx, sink-dy), shifted(lower, dx, mid+sink-dy))
}

// appendMoving は形の無い物の d を積む。IdleMotion を持ち死んでいない物は、今の Update の回数 now の待機の揺れを足す。
// アニメーションを止める設定では揺らさない。全員が同じ拍で揺れないよう、ID から位相をずらす
func appendMoving(world w.World, draws []spriteDraw, e ecs.Entity, d spriteDraw, now int64) []spriteDraw {
	if world.Resources.Config.DisableAnimation || !world.Components.IdleMotion.Has(e) || world.Components.Dead.Has(e) {
		return append(draws, d)
	}
	dx, dy, sink := idleOffset(*world.Components.IdleMotion.Get(e), now+int64(e.ID())*idlePhaseStep)
	return appendIdle(draws, d, dx, dy, sink)
}
