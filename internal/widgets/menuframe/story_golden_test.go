package menuframe

import (
	"image"
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/vrt"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	"github.com/kijimaD/ruins/internal/widgets/uiresource"
	w "github.com/kijimaD/ruins/internal/world"
)

// 部品カタログ。Storybook のように部品単体を固定入力で実描画し、見た目を部品の粒度で
// golden に固定する。画面全体の golden より、崩れたとき原因の部品を直接特定できる。
// 分子(フッタ行・タブ帯・一覧行)から有機体(入力欄・パネル・画面枠)までを覆う。

// storyIcon はカタログ用の決定的なアイコン。スプライト読み込みに依存せず単色で作る。
func storyIcon() *ebiten.Image {
	img := ebiten.NewImage(16, 16)
	img.Fill(color.RGBA{R: 200, G: 170, B: 60, A: 255})
	return img
}

// storyRows はカタログ用の一覧。見出し・選択中・非選択・アイコン・右寄せ数値を1組に収める。
func storyRows(res uiresource.UIResources) []uicore.Drawable {
	cols := styled.Cols(styled.Icon(), styled.Name(), styled.Num())
	rows := []Row{
		{Cells: styled.TextCells("Weapons", "", ""), Header: true},
		{Cells: []styled.Cell{styled.IconCell(storyIcon()), styled.TextCell("Long Sword"), styled.TextCell("1.20kg")}},
		{Cells: []styled.Cell{styled.IconCell(storyIcon()), styled.TextCell("Short Bow"), styled.TextCell("0.80kg")}},
	}
	items, _ := RenderList(1, rows, cols, ListOpts{}, res)
	return items
}

// drawStory は widget 群を縦に積んで実描画し、golden と比較する。
func drawStory(t *testing.T, name string, size image.Point, rowH int, ws []uicore.Drawable) {
	t.Helper()
	items := make([]uicore.FlexItem, len(ws))
	for i, wgt := range uicore.Placeable(ws) {
		items[i] = uicore.FlexItem{W: wgt, Height: rowH}
	}
	uicore.FlexColumn(image.Rect(0, 0, size.X, size.Y), items)
	vrt.DrawFrame(size.X, size.Y, func(screen *ebiten.Image) {
		cv := uicore.NewEbitenCanvas(screen)
		for _, wgt := range ws {
			wgt.Draw(cv)
		}
	}).AssertGolden(t, name)
}

// drawWidget は配置済みの widget を1枚だけ実描画し、golden と比較する。
func drawWidget(t *testing.T, name string, size image.Point, wgt uicore.Widget) {
	t.Helper()
	vrt.DrawFrame(size.X, size.Y, func(screen *ebiten.Image) {
		wgt.Draw(uicore.NewEbitenCanvas(screen))
	}).AssertGolden(t, name)
}

func TestGolden_Story_FooterRow(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	res := world.Resources.UIResources
	row := footerRow("? Help", "", res)
	row.Layout(image.Rect(0, 0, 360, theme.MenuTabRowH))
	drawWidget(t, "TestGolden_Story_FooterRow", image.Pt(360, theme.MenuTabRowH), row)
}

func TestGolden_Story_FooterRowWithPager(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	res := world.Resources.UIResources
	row := footerRow("? Help", "3/7", res)
	row.Layout(image.Rect(0, 0, 360, theme.MenuTabRowH))
	drawWidget(t, "TestGolden_Story_FooterRowWithPager", image.Pt(360, theme.MenuTabRowH), row)
}

func TestGolden_Story_TabBar(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	res := world.Resources.UIResources
	bar := tabBar([]string{"Equipment", "Skills", "Health"}, 1, 360, res.Text.BodyFace, res.SelectionBar)
	bar.Layout(image.Rect(0, 0, 360, theme.MenuTabRowH))
	drawWidget(t, "TestGolden_Story_TabBar", image.Pt(360, theme.MenuTabRowH), bar)
}

func TestGolden_Story_ListRows(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	res := world.Resources.UIResources
	drawStory(t, "TestGolden_Story_ListRows", image.Pt(300, theme.MenuTabRowH*3), theme.MenuTabRowH, storyRows(res))
}

func TestGolden_Story_InputBox(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	res := world.Resources.UIResources
	body := uicore.NewText("Ash|", res.Text.BodyFace, theme.TextPrimary)
	body.VCenter = true
	box := InputBox(res, body)
	box.Layout(image.Rect(0, 0, 320, 44))
	drawWidget(t, "TestGolden_Story_InputBox", image.Pt(320, 44), box)
}

func TestGolden_Story_PanelBox(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	res := world.Resources.UIResources
	box := PanelBox(res,
		uicore.NewText("Vitality 10", res.Text.BodyFace, theme.TextPrimary),
		uicore.NewText("Strength 12", res.Text.BodyFace, theme.TextPrimary),
	)
	box.Layout(image.Rect(0, 0, 200, theme.MenuPanelRowH*2+theme.MenuPad*2))
	drawWidget(t, "TestGolden_Story_PanelBox", image.Pt(200, theme.MenuPanelRowH*2+theme.MenuPad*2), box)
}

func TestGolden_Story_PanelScreen(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	res := world.Resources.UIResources
	screenW, screenH := storyScreenSize(world)
	panel := PanelScreen(Frame{UI: res, Size: image.Pt(world.Resources.ScreenDimensions.Width, world.Resources.ScreenDimensions.Height), MessageAreaHeight: 140}, "Settings", storyRows(res), "? Help", "2/5")
	drawWidget(t, "TestGolden_Story_PanelScreen", image.Pt(screenW, screenH), panel)
}

func TestGolden_Story_PanelScreenDense(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	res := world.Resources.UIResources
	screenW, screenH := storyScreenSize(world)
	panel := PanelScreenDense(Frame{UI: res, Size: image.Pt(world.Resources.ScreenDimensions.Width, world.Resources.ScreenDimensions.Height), MessageAreaHeight: 140}, "Key bindings", storyRows(res), "", "")
	drawWidget(t, "TestGolden_Story_PanelScreenDense", image.Pt(screenW, screenH), panel)
}

func TestGolden_Story_TabScreen(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	res := world.Resources.UIResources
	screenW, screenH := storyScreenSize(world)
	screen := TabScreen(Frame{UI: res, Size: image.Pt(world.Resources.ScreenDimensions.Width, world.Resources.ScreenDimensions.Height), MessageAreaHeight: 140}, "Ash", []string{"Equipment", "Skills", "Health"}, 1, storyRows(res), "? Help", "1/2")
	drawWidget(t, "TestGolden_Story_TabScreen", image.Pt(screenW, screenH), screen)
}

// storyScreenSize は画面枠の部品が配置される論理画面の大きさを返す。
func storyScreenSize(world w.World) (width, height int) {
	return world.Resources.ScreenDimensions.Width, world.Resources.ScreenDimensions.Height
}
