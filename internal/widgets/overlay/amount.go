package overlay

import (
	"fmt"
	"image"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
)

var (
	_ Layer          = (*Amount)(nil)
	_ ScreenRenderer = (*Amount)(nil)
)

// amountStepLarge は上下で増減する個数の幅。amountKeys のラベルと合わせる
const amountStepLarge = 10

// amountKeys は窓で読むキー。Enter は Shift を問わず、窓を開いた Shift+Enter のままでも決められる
var amountKeys = keybind.MustMerge([]keybind.Binding{
	{Key: ebiten.KeyArrowLeft, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuLeft, Label: "Decrease by 1"},
	{Key: ebiten.KeyArrowRight, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuRight, Label: "Increase by 1"},
	{Key: ebiten.KeyArrowDown, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuDown, Label: "Decrease by 10"},
	{Key: ebiten.KeyArrowUp, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuUp, Label: "Increase by 10"},
	{Key: ebiten.KeyEnter, Press: keybind.PressJust, Action: inputmapper.ActionMenuSelect, Label: "Confirm"},
	{Key: ebiten.KeySlash, Shift: keybind.ShiftRequired, Press: keybind.PressJust, Action: inputmapper.ActionOpenKeyHelp, Label: "Help"},
	{Key: ebiten.KeyEscape, Press: keybind.PressJust, Action: inputmapper.ActionMenuCancel, Label: "Back"},
})

// Amount は束から動かす個数を選ぶ小窓。開いたときは上限の limit 個を選んでいて、
// 左右で1ずつ、上下で amountStepLarge ずつ増減する。Enter で confirm を呼んで閉じ、Esc で何もせず閉じる。
// 何を動かすかと上限は呼び出し側が決め、この窓は数を選ぶことだけを担う
type Amount struct {
	active  bool
	count   int
	limit   int
	note    func(world w.World, count int) string
	confirm func(world w.World, count int) error
}

// Open は個数を1から limit の範囲で選ぶ窓を、limit 個を選んだ状態で開く。limit が1未満なら開かない。
// note は選んだ数に応じて添える一行を返す。値段などに使い、nil なら出さない
func (a *Amount) Open(limit int, note func(world w.World, count int) string, confirm func(world w.World, count int) error) {
	if limit < 1 {
		return
	}
	*a = Amount{active: true, count: limit, limit: limit, note: note, confirm: confirm}
}

// Active は窓を表示中かを返す
func (a *Amount) Active() bool { return a.active }

// KeyBindings は窓で読むキーを返す
func (a *Amount) KeyBindings() []keybind.Binding { return amountKeys }

// HandleAction は表示中に読んだ操作を処理する。決めたときは confirm のエラーを返す
func (a *Amount) HandleAction(world w.World, action inputmapper.ActionID) error {
	if !a.active {
		return nil
	}
	switch action {
	case inputmapper.ActionMenuCancel:
		a.active = false
	case inputmapper.ActionMenuSelect:
		a.active = false
		return a.confirm(world, a.count)
	case inputmapper.ActionMenuLeft:
		a.add(-1)
	case inputmapper.ActionMenuRight:
		a.add(1)
	case inputmapper.ActionMenuDown:
		a.add(-amountStepLarge)
	case inputmapper.ActionMenuUp:
		a.add(amountStepLarge)
	default:
		// 数を選ぶ窓は増減と決める・やめるだけを扱う
	}
	return nil
}

// add は個数を delta だけ増減し、1から limit の範囲に収める
func (a *Amount) add(delta int) {
	a.count = min(max(a.count+delta, 1), a.limit)
}

// RenderOverlay は窓を rect の中央に組んで返す
func (a *Amount) RenderOverlay(world w.World, rect image.Rectangle) uicore.Drawable {
	if !a.active {
		return nil
	}
	res := world.Resources.UIResources
	smallH := uicore.LineHeight(res.Text.SmallFace)

	// 数は見出しの大きさで中央に出す
	count := uicore.NewText(fmt.Sprintf("< %d / %d >", a.count, a.limit), res.Text.TitleFontFace, theme.TextPrimary)
	count.Align = uicore.AlignCenter
	items := []uicore.Widget{count}
	heights := []int{uicore.LineHeight(res.Text.TitleFontFace)}
	if a.note != nil {
		note := uicore.NewText(a.note(world, a.count), res.Text.SmallFace, theme.TextSecondary)
		note.Align = uicore.AlignCenter
		items = append(items, note)
		heights = append(heights, smallH)
	}
	// 足元はほかのメニューと同じく、キー一覧ヘルプへの入口だけを出す
	items = append(items, uicore.NewText(keybind.HelpHint(world), res.Text.SmallFace, theme.TextSecondary))
	heights = append(heights, smallH)

	pad := theme.Space7
	width := rect.Dx() / 2
	height := pad * 2
	for _, h := range heights {
		height += h
	}
	center := image.Pt(rect.Min.X+rect.Dx()/2, rect.Min.Y+rect.Dy()/2)
	box := image.Rect(center.X-width/2, center.Y-height/2, center.X+width/2, center.Y+height/2)

	panel := uicore.Column(heights, items...).SetPadding(pad)
	panel.SetStyle(uicore.BoxStyle{Fill: theme.PanelBackground, Border: theme.PanelHighlight, BorderWidth: 1, Radius: theme.CornerRadius})
	panel.Layout(box)
	return panel
}
