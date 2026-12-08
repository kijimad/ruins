package uicore_test

import (
	"image"
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kijimaD/ruins/internal/widgets/uicore"
)

// colorFillCanvas は塗った矩形と色を順に記録する
type colorFillCanvas struct {
	recordCanvas
	fills []coloredRect
}

type coloredRect struct {
	r image.Rectangle
	c color.Color
}

func (c *colorFillCanvas) FillRect(r image.Rectangle, col color.Color, _ uicore.RectOptions) {
	c.fills = append(c.fills, coloredRect{r: r, c: col})
}

func TestSpinner_Draw(t *testing.T) {
	t.Parallel()

	lit := color.RGBA{R: 255, A: 255}
	dim := color.RGBA{G: 255, A: 255}
	outline := color.RGBA{B: 255, A: 255}
	s := &uicore.Spinner{Dots: 4, Lit: 5, Dot: 4, LitColor: lit, DimColor: dim, Outline: outline}
	s.Layout(image.Rect(0, 0, 20, 20))
	cv := &colorFillCanvas{}
	s.Draw(cv)

	up, right, down, left := image.Rect(8, 0, 12, 4), image.Rect(16, 8, 20, 12), image.Rect(8, 16, 12, 20), image.Rect(0, 8, 4, 12)
	assert.Equal(t, []coloredRect{
		{r: up.Inset(-1), c: outline}, {r: up, c: dim},
		{r: right.Inset(-1), c: outline}, {r: right, c: lit},
		{r: down.Inset(-1), c: outline}, {r: down, c: dim},
		{r: left.Inset(-1), c: outline}, {r: left, c: dim},
	}, cv.fills, "真上から時計回りに並べ、Lit を点の数で割った余りの点だけを明るくする")
}
