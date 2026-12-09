package hud

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/kijimaD/ruins/internal/colors"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
)

const (
	// waitBarWidth と waitBarHeight と waitBarRadius は進み具合のバーの大きさと角丸
	waitBarWidth  = 160
	waitBarHeight = 8
	waitBarRadius = 2
	// waitGap は文言とバーかスピナーのあいだの画素
	waitGap = 6
	// spinnerDots と spinnerSize と spinnerDot はスピナーの点の数と、点を並べる正方形の一辺と、点の一辺
	spinnerDots = 8
	spinnerSize = 26
	spinnerDot  = 4
	// spinnerStepFrames はスピナーの明るい点を1つ進める間隔。Update の回数で数える
	spinnerStepFrames = 6
	// badgeMargin は隅の待ちの表示と画面の端、文字とスピナーのあいだの画素
	badgeMargin = theme.Space5
)

// Wait は待ちの表示を描く。進み具合を数えられる待ちは中央にバーで、数えられない保存や読み込みは右下の隅にスピナーで出す
type Wait struct {
	face      text.Face
	gaugeFill *ebiten.Image
}

// NewWait は待ちの表示を作る。gaugeFill は HUD のゲージと同じ塗りの画像
func NewWait(face text.Face, gaugeFill *ebiten.Image) *Wait {
	return &Wait{face: face, gaugeFill: gaugeFill}
}

// SpinnerPhase はスピナーの明るい点の番号を、Update の回数 tick から返す。描くフレームの速さに依らない
func SpinnerPhase(tick int64) int {
	return int(tick / spinnerStepFrames)
}

// DrawBar は文言 label と、割合 ratio のバーを、窓を作らず中心 center に直に描く。後ろの画面は塗らずに残す
func (wt *Wait) DrawBar(cv uicore.Canvas, label string, ratio float64, center image.Point) {
	tw, th := uicore.MeasureText(label, wt.face)
	top := center.Y - (th+waitGap+waitBarHeight)/2
	below := top + th + waitGap
	txt := wt.label(label)
	txt.Layout(image.Rect(center.X-tw/2, top, center.X-tw/2+tw, top+th))
	bar := &uicore.Gauge{Fill: wt.gaugeFill, Ratio: ratio, FillColor: colors.White, Border: theme.HUDGaugeBorder, Radius: waitBarRadius}
	bar.Layout(image.Rect(center.X-waitBarWidth/2, below, center.X+waitBarWidth/2, below+waitBarHeight))
	uicore.NewGroup(txt, bar).Draw(cv)
}

// DrawBadge は文言 label とスピナーを、窓を作らず画面の右下の隅 corner に寄せて直に描く。保存や読み込みのような
// 副次の待ちを、手前の画面の邪魔をせずに出す。phase はスピナーの明るい点の番号
func (wt *Wait) DrawBadge(cv uicore.Canvas, label string, phase int, corner image.Point) {
	tw, th := uicore.MeasureText(label, wt.face)
	h := max(th, spinnerSize)
	bottom := corner.Y - badgeMargin
	x := corner.X - badgeMargin - tw
	txt := wt.label(label)
	txt.Layout(image.Rect(x, bottom-h, x+tw, bottom))
	txt.VCenter = true
	sx := x - badgeMargin - spinnerSize
	sp := &uicore.Spinner{Dots: spinnerDots, Lit: phase, Dot: spinnerDot, LitColor: colors.White, DimColor: colors.Gray6, Outline: theme.HUDTextOutline}
	sp.Layout(image.Rect(sx, bottom-h, sx+spinnerSize, bottom-h+spinnerSize))
	uicore.NewGroup(sp, txt).Draw(cv)
}

// label は縁取りした白い文言を作る
func (wt *Wait) label(value string) *uicore.Text {
	t := uicore.NewText(value, wt.face, colors.White)
	t.OutlineColor = theme.HUDTextOutline
	return t
}
