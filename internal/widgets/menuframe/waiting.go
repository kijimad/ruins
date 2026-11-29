package menuframe

import (
	"image"
	"image/color"

	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
)

// 待ちの画面のスピナーの寸法。画面はこれらを知らない
const (
	waitingSpinnerSize    = 40
	waitingSpinnerDots    = 8
	waitingSpinnerDotSize = 6
	waitingSpinnerGap     = 12
)

// WaitingScreen は bounds の中央に、1行の文字とその下で回るスピナーを置いた待ちの画面を組む。
// step はスピナーの一番明るい点の位置で、呼ぶ側が進める
func WaitingScreen(label string, step int, face text.Face, c color.RGBA, bounds image.Rectangle) uicore.Drawable {
	lh := uicore.LineHeight(face)
	top := bounds.Min.Y + (bounds.Dy()-lh-waitingSpinnerGap-waitingSpinnerSize)/2
	t := newCenteredText(label, face, c)
	t.Layout(image.Rect(bounds.Min.X, top, bounds.Max.X, top+lh))
	cx := (bounds.Min.X + bounds.Max.X) / 2
	sy := top + lh + waitingSpinnerGap
	s := &uicore.Spinner{Step: step, Dots: waitingSpinnerDots, DotSize: waitingSpinnerDotSize, Color: c}
	s.Layout(image.Rect(cx-waitingSpinnerSize/2, sy, cx+waitingSpinnerSize/2, sy+waitingSpinnerSize))
	return uicore.NewGroup(t, s)
}
