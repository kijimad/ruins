package menuframe

import (
	"image"
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/theme"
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

func TestWaitingLine_点が増えても文字の左端は動かない(t *testing.T) {
	t.Parallel()
	face := testutil.InitTestWorld(t, testutil.WithUI()).Resources.UIResources.Text.BodyFace
	cv := &textCanvas{}

	for dots := range 4 {
		WaitingLine("Loading", dots, face, theme.TextPrimary, image.Rect(0, 0, 960, 720)).Draw(cv)
	}

	assert.Equal(t, []string{"Loading", "Loading.", "Loading..", "Loading..."}, cv.texts)
	assert.Equal(t, []image.Point{cv.pos[0], cv.pos[0], cv.pos[0], cv.pos[0]}, cv.pos)
}
