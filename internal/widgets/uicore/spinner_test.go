package uicore_test

import (
	"image"
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/kijimaD/ruins/internal/widgets/uicore"
)

// colorCanvas は塗った矩形と色を記録する Canvas
type colorCanvas struct {
	recordCanvas
	colors []color.Color
}

func (c *colorCanvas) FillRect(r image.Rectangle, col color.Color, opts uicore.RectOptions) {
	c.recordCanvas.FillRect(r, col, opts)
	c.colors = append(c.colors, col)
}

func TestSpinner_点を真上から時計回りに並べ後ろの点ほど暗く描く(t *testing.T) {
	t.Parallel()
	s := &uicore.Spinner{Step: 1, Dots: 4, DotSize: 2, Color: color.RGBA{R: 200, G: 200, B: 200, A: 200}}
	s.Layout(image.Rect(0, 0, 20, 20))
	cv := &colorCanvas{}

	s.Draw(cv)

	assert.Equal(t, []image.Rectangle{
		image.Rect(9, 0, 11, 2),   // 真上
		image.Rect(18, 9, 20, 11), // 右。Step 1 なのでここが一番明るい
		image.Rect(9, 18, 11, 20), // 真下
		image.Rect(0, 9, 2, 11),   // 左
	}, cv.fills)
	assert.Equal(t, []color.Color{
		color.RGBA{R: 150, G: 150, B: 150, A: 150},
		color.RGBA{R: 200, G: 200, B: 200, A: 200},
		color.RGBA{R: 50, G: 50, B: 50, A: 50},
		color.RGBA{R: 100, G: 100, B: 100, A: 100},
	}, cv.colors, "一番明るい点から回る向きの後ろへ順に暗くなる")
}

func TestSpinner_点が無ければ何も描かない(t *testing.T) {
	t.Parallel()
	s := &uicore.Spinner{Dots: 0, DotSize: 2}
	s.Layout(image.Rect(0, 0, 20, 20))
	cv := &colorCanvas{}

	s.Draw(cv)

	assert.Empty(t, cv.fills)
}
