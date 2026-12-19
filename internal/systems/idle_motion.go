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

// idleTick は e の揺れを求める回数を返す。動かすなら ok=true。アニメーションを止める設定では動かさない。
// 全員が同じ拍で揺れないよう、ID から位相をずらす
func idleTick(world w.World, e ecs.Entity) (int64, bool) {
	if world.Resources.Config.DisableAnimation {
		return 0, false
	}
	return ebiten.Tick() + int64(e.ID())*idlePhaseStep, true
}

// idleOffset は回数 tick の揺れを、右へずらす dx、上へずらす dy、中ほどより上を持ち上げる swell の画素で返す。
// 揺れは回数0で0になり、最大の幅へ届いて0へ戻る
func idleOffset(m gc.IdleMotion, tick int64) (dx, dy, swell int) {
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
	return scale(m.ShiftX), scale(m.ShiftY), scale(m.Swell)
}

// appendIdle は d を揺れの分だけずらして積む。ずらしは絵の画素の整数で掛け、引き伸ばさない。
// swell があれば絵を上下2枚に分け、中ほどの行から swell 行を含む上の矩形を swell 画素持ち上げる。
// 持ち上げた隙間には上の矩形に含めた行が入るので、絵は足元を動かさずに swell 画素だけ縦に伸びる
func appendIdle(draws []spriteDraw, d spriteDraw, dx, dy, swell int) []spriteDraw {
	h := d.src.Dy()
	mid := h / 2
	swell = min(swell, h-mid)
	shifted := func(src image.Rectangle, x, y int) spriteDraw {
		s := d
		s.src = src
		var g ebiten.GeoM
		g.Translate(float64(x), float64(y))
		g.Concat(d.geo)
		s.geo = g
		return s
	}
	if swell == 0 {
		return append(draws, shifted(d.src, dx, -dy))
	}
	upper := image.Rect(d.src.Min.X, d.src.Min.Y, d.src.Max.X, d.src.Min.Y+mid+swell)
	lower := image.Rect(d.src.Min.X, d.src.Min.Y+mid, d.src.Max.X, d.src.Max.Y)
	return append(draws, shifted(upper, dx, -dy-swell), shifted(lower, dx, mid-dy))
}

// appendMoving は形の無い物の d を積む。IdleMotion を持ち死んでいない物は待機の揺れを足す
func appendMoving(world w.World, draws []spriteDraw, e ecs.Entity, d spriteDraw) []spriteDraw {
	if !world.Components.IdleMotion.Has(e) || world.Components.Dead.Has(e) {
		return append(draws, d)
	}
	tick, ok := idleTick(world, e)
	if !ok {
		return append(draws, d)
	}
	dx, dy, swell := idleOffset(*world.Components.IdleMotion.Get(e), tick)
	return appendIdle(draws, d, dx, dy, swell)
}
