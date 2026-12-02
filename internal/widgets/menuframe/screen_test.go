package menuframe

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"

	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uiresource"
)

func TestPanelInner_内側余白ぶん矩形を縮める(t *testing.T) {
	t.Parallel()

	rect := image.Rect(0, 0, 100, 60)

	inner := PanelInner(rect)

	want := image.Rect(theme.MenuPad, theme.MenuPad, 100-theme.MenuPad, 60-theme.MenuPad)
	assert.Equal(t, want, inner)
}

func TestImagePanel_画像をパネル内側へ配置する(t *testing.T) {
	t.Parallel()

	res := uiresource.UIResources{Text: &uiresource.TextResources{}}
	img := ebiten.NewImage(10, 10)
	rect := image.Rect(0, 0, 100, 60)

	panel := ImagePanel(res, rect, img, "")

	assert.Len(t, panel.Children(), 3, "背景と画像とフッタの3つを子に持つ")
}
