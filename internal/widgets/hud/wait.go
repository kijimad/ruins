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
	// badgeMargin はセーブ中のような小さい待ちの表示と画面の右端、文字とスピナーのあいだの画素
	badgeMargin = 16
)

// WaitProgress は待ちの進み具合の出し方。進み具合を数えられる待ちは WaitBar、数えられない待ちは WaitSpinner
type WaitProgress interface {
	isWaitProgress()
}

// WaitBar は進み具合を 0 から 1 の Ratio で数えられる待ち。バーで出す
type WaitBar struct {
	Ratio float64
}

// WaitSpinner は進み具合を数えられない待ち。回るスピナーで出す
type WaitSpinner struct{}

func (WaitBar) isWaitProgress()     {}
func (WaitSpinner) isWaitProgress() {}

// Wait は待ちの表示を描く。文言の下か横に、進み具合をバーかスピナーで出す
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

// DrawPanel は文言 label を上端 top で横の中央 centerX に描き、その下に進み具合を描く。phase はスピナーの明るい点の番号
func (wt *Wait) DrawPanel(cv uicore.Canvas, label string, progress WaitProgress, phase, centerX, top int) {
	tw, th := uicore.MeasureText(label, wt.face)
	OutlinedText(cv, label, wt.face, image.Pt(centerX-tw/2, top), colors.White, theme.HUDTextOutline)
	below := top + th + waitGap
	var w uicore.Widget
	switch p := progress.(type) {
	case WaitBar:
		w = &uicore.Gauge{Fill: wt.gaugeFill, Ratio: p.Ratio, FillColor: colors.White, Border: theme.HUDGaugeBorder, Radius: waitBarRadius}
		w.Layout(image.Rect(centerX-waitBarWidth/2, below, centerX+waitBarWidth/2, below+waitBarHeight))
	case WaitSpinner:
		w = wt.spinner(phase)
		w.Layout(image.Rect(centerX-spinnerSize/2, below, centerX+spinnerSize/2, below+spinnerSize))
	}
	w.Draw(cv)
}

// DrawBadge は文言 label を右端 right に寄せて上端 top に描き、その左にスピナーを描く。作業と並んで進む待ちを、
// 中央の待ちの表示と分けて小さく出すのに使う
func (wt *Wait) DrawBadge(cv uicore.Canvas, label string, phase, right, top int) {
	tw, th := uicore.MeasureText(label, wt.face)
	x := right - badgeMargin - tw
	OutlinedText(cv, label, wt.face, image.Pt(x, top), colors.White, theme.HUDTextOutline)
	s := wt.spinner(phase)
	cx := x - badgeMargin - spinnerSize/2
	cy := top + th/2
	s.Layout(image.Rect(cx-spinnerSize/2, cy-spinnerSize/2, cx+spinnerSize/2, cy+spinnerSize/2))
	s.Draw(cv)
}

func (wt *Wait) spinner(phase int) *uicore.Spinner {
	return &uicore.Spinner{Dots: spinnerDots, Lit: phase, Dot: spinnerDot, LitColor: colors.White, DimColor: colors.Gray6, Outline: theme.HUDTextOutline}
}
