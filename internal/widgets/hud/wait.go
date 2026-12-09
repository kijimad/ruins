package hud

import (
	"image"
	"strings"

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
	// dotStepFrames は文言の末尾の点を1つ増やす間隔。Update の回数で数える
	dotStepFrames = 20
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

// DrawBar は文言 label と割合 ratio のバーを、中心 center に描く。tick は Update の回数で、文言の末尾の点を動かす
func (wt *Wait) DrawBar(cv uicore.Canvas, label string, ratio float64, tick int64, center image.Point) {
	tw, th := uicore.MeasureText(label+"...", wt.face)
	top := center.Y - (th+waitGap+waitBarHeight)/2
	below := top + th + waitGap
	txt := wt.label(label + trailingDots(tick))
	txt.Layout(image.Rect(center.X-tw/2, top, center.X-tw/2+tw, top+th))
	bar := &uicore.Gauge{Fill: wt.gaugeFill, Ratio: ratio, FillColor: colors.White, Border: theme.HUDGaugeBorder, Radius: waitBarRadius}
	bar.Layout(image.Rect(center.X-waitBarWidth/2, below, center.X+waitBarWidth/2, below+waitBarHeight))
	uicore.NewGroup(txt, bar).Draw(cv)
}

// DrawBadge は文言 label とスピナーを、右下の隅 corner に寄せて描く。tick は Update の回数で、スピナーと文言の末尾の点を動かす
func (wt *Wait) DrawBadge(cv uicore.Canvas, label string, tick int64, corner image.Point) {
	tw, th := uicore.MeasureText(label+"...", wt.face)
	h := max(th, spinnerSize)
	bottom := corner.Y - badgeMargin
	x := corner.X - badgeMargin - tw
	txt := wt.label(label + trailingDots(tick))
	txt.Layout(image.Rect(x, bottom-h, x+tw, bottom))
	txt.VCenter = true
	sx := x - badgeMargin - spinnerSize
	sp := &uicore.Spinner{Dots: spinnerDots, Lit: int(tick / spinnerStepFrames), Dot: spinnerDot, LitColor: colors.White, DimColor: colors.Gray6, Outline: theme.HUDTextOutline}
	sp.Layout(image.Rect(sx, bottom-h, sx+spinnerSize, bottom-h+spinnerSize))
	uicore.NewGroup(sp, txt).Draw(cv)
}

// trailingDots は文言の末尾に付ける点を返す。1つから3つへ増えて1つに戻る。tick が0なら3つにし、動かさない設定でも省略だと分かる。
// 文言の位置は点が3つのときの幅で決めるので、点が増えても文言は動かない
func trailingDots(tick int64) string {
	return strings.Repeat(".", int((tick/dotStepFrames+2)%3)+1)
}

// label は縁取りした白い文言を作る
func (wt *Wait) label(value string) *uicore.Text {
	t := uicore.NewText(value, wt.face, colors.White)
	t.OutlineColor = theme.HUDTextOutline
	return t
}
