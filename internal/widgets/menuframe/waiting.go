package menuframe

import (
	"image"
	"image/color"
	"strings"

	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
)

// WaitingLine は bounds の中央に、label の後ろへ dots 個の点を足した1行を置く。待っている間に点の数を変えて動きを見せる。
// 点の無い label の幅で左端を決めるので、点が増えても label は動かない
func WaitingLine(label string, dots int, face text.Face, c color.Color, bounds image.Rectangle) uicore.Drawable {
	lh := uicore.LineHeight(face)
	x := bounds.Min.X + (bounds.Dx()-uicore.MeasureTextWidth(label, face))/2
	y := bounds.Min.Y + (bounds.Dy()-lh)/2
	t := uicore.NewText(label+strings.Repeat(".", dots), face, c)
	t.Layout(image.Rect(x, y, bounds.Max.X, y+lh))
	return t
}
