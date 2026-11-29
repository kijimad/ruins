package menuframe

import (
	"image"
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
)

// textCanvas は描いた文字と位置を記録する Canvas
type textCanvas struct {
	gaugeCanvas
	texts []string
	pos   []image.Point
}

func (c *textCanvas) DrawText(p image.Point, s string, _ text.Face, _ color.Color) {
	c.texts = append(c.texts, s)
	c.pos = append(c.pos, p)
}

func TestWaitingLine_右下の隅に置き点が増えても文字の左端は動かない(t *testing.T) {
	t.Parallel()
	face := testutil.InitTestWorld(t, testutil.WithUI()).Resources.UIResources.Text.BodyFace
	cv := &textCanvas{}

	for dots := range 4 {
		WaitingLine("Loading", dots, 3, face, theme.TextPrimary, image.Rect(0, 0, 960, 720)).Draw(cv)
	}

	// 点が3個のときに、右の余白と下の余白がそろう
	left := 960 - waitingMargin - uicore.MeasureTextWidth("Loading...", face)
	top := 720 - waitingMargin - uicore.LineHeight(face)
	assert.Equal(t, []string{"Loading", "Loading.", "Loading..", "Loading..."}, cv.texts)
	assert.Equal(t, []image.Point{{left, top}, {left, top}, {left, top}, {left, top}}, cv.pos)
}
