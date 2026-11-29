package menuframe

import (
	"image"
	"image/color"
	"strings"

	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
)

// waitingMargin は待ちの1行を置く、画面の右下の隅からの余白
const waitingMargin = theme.Space6

// WaitingLine は bounds の右下の隅に、label の後ろへ dots 個の点を足した1行を置く。待っている間に点の数を変えて動きを見せる。
// 点が maxDots 個のときの幅で左端を決めるので、点が増えても label は動かず、点は右へ伸びる
func WaitingLine(label string, dots, maxDots int, face text.Face, c color.Color, bounds image.Rectangle) uicore.Drawable {
	lh := uicore.LineHeight(face)
	x := bounds.Max.X - waitingMargin - uicore.MeasureTextWidth(label+strings.Repeat(".", maxDots), face)
	y := bounds.Max.Y - waitingMargin - lh
	t := uicore.NewText(label+strings.Repeat(".", dots), face, c)
	t.Layout(image.Rect(x, y, bounds.Max.X, y+lh))
	return t
}
