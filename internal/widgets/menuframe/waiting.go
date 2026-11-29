package menuframe

import (
	"image"
	"image/color"

	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
)

// CenteredLine は bounds の中央に1行の文字だけを置いた描画物を組む。読み込み中のような、文字だけの画面に使う
func CenteredLine(s string, face text.Face, c color.Color, bounds image.Rectangle) uicore.Drawable {
	t := newCenteredText(s, face, c)
	t.VCenter = true
	t.Layout(bounds)
	return t
}
