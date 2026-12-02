package menuloop

import (
	"github.com/hajimehoshi/ebiten/v2"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	"github.com/kijimaD/ruins/internal/widgets/uiresource"
)

// KeyHelpState は現在の文脈のキー束縛一覧を表示するステート。? でどの画面からも開ける。
// 表示は開いた画面の束縛表から導出するので、キーを変えれば一覧が追随する。
// メニュー画面では Screen の入力ゲートが ActionOpenKeyHelp を吸ってこれを push し、
// メニュー外の画面は自分の DoAction から push する。
// 入力元は OnStart で Env から1度だけ読んで持つ。一覧を開いている間に入力元は替わらないので、
// テストでも開いた後に差し替えない
type KeyHelpState[W any] struct {
	es.BaseState[W]
	table []keybind.Binding
	env   func(W) Env
	input keybind.Input
	body  uicore.Drawable
}

var _ es.State[struct{}] = &KeyHelpState[struct{}]{}

// NewKeyHelpState は合成済みの表のキー一覧を表示するヘルプのファクトリを返す。
// env はワールドから Env を作る関数で、OnStart で1度だけ呼ぶ
func NewKeyHelpState[W any](table []keybind.Binding, env func(W) Env) es.StateFactory[W] {
	return func() (es.State[W], error) {
		return &KeyHelpState[W]{table: table, env: env}, nil
	}
}

// keyHelpBindings はヘルプ画面自身の束縛表。Esc か開いたときと同じ ? で閉じる
var keyHelpBindings = []keybind.Binding{
	{Key: ebiten.KeyEscape, Action: inputmapper.ActionCloseMenu, Label: "Back"},
	{Key: ebiten.KeySlash, Shift: keybind.ShiftRequired, Action: inputmapper.ActionCloseMenu},
}

// OnStart は一覧の UI を組む。束縛表は state の寿命の間変わらないので1度だけ組めばよい。
// キーは1粒ずつ描き、箱を持たないグリフには白い箱を敷いて、全キーを白背景に黒グリフの
// キーキャップで統一する。枠・行高・余白・行の意匠は menuframe の部品の既定に従う
func (st *KeyHelpState[W]) OnStart(world W) error {
	env := st.env(world)
	st.input = env.Input
	res := env.Frame.UI
	tr := env.Translate
	entries := keybind.HintEntries(tr, st.table)
	// 開いた画面の表に Esc の表示行が無ければ、ヘルプ自身の閉じ方を末尾に足す。
	// メニューは共通表の Back 行が既にあり、ダンジョンのような表には無いので補う
	if !hasEscapeLabel(st.table) {
		entries = append(entries, keybind.HintEntries(tr, keyHelpBindings)...)
	}

	rows := make([]menuframe.Row, len(entries))
	for i, e := range entries {
		rows[i] = menuframe.Row{Cells: []styled.Cell{
			styled.IconCell(renderKeycaps(e.Tokens, res)),
			styled.TextCell(e.Label),
		}}
	}
	// カーソルは持たないので負のインデックスを渡す
	list, pager := menuframe.RenderList(-1, rows, styled.Cols(styled.Fit(), styled.Desc()), menuframe.ListOpts{}, res)
	st.body = menuframe.PanelScreenDense(env.Frame, env.KeyHelpTitle, list, "", pager)
	return nil
}

func hasEscapeLabel(table []keybind.Binding) bool {
	for _, b := range table {
		if b.Key == ebiten.KeyEscape && b.Label != "" {
			return true
		}
	}
	return false
}

// renderKeycaps はキーの粒の並びを1枚の画像へ描く。全トークンへ一律に角丸の箱を敷き、
// 中の表記を黒で描いてキーキャップに見せる。中身は全てアイコンフォントのグリフなので、
// face 1つで描ける。
// widget の入れ子で組むと preferred 幅の計算で潰れるため、画像にして寸法を確定させる
func renderKeycaps(tokens []string, res uiresource.UIResources) *ebiten.Image {
	// 箱の高さは一覧アイコンの正方と同じにして、行内の見た目の粒を揃える
	const height = theme.MenuIconW
	// 箱内の左右余白とチップ間の間隔は最小間隔で統一する
	const chipPad = theme.Space2
	// 角丸の半径。キーキャップの箱の意匠
	const radius = 4

	type keycap struct {
		text string
		face text.Face
		w    int
		h    int
	}
	caps := make([]keycap, 0, len(tokens))
	total := 0
	face := res.Text.KeycapFace
	for i, tok := range tokens {
		w, h := uicore.MeasureText(tok, face)
		cw := w + chipPad*2
		caps = append(caps, keycap{text: tok, face: face, w: cw, h: h})
		total += cw
		if i > 0 {
			total += theme.Space2
		}
	}
	if total <= 0 {
		total = 1
	}

	img := ebiten.NewImage(total, height)
	x := 0
	for i, c := range caps {
		if i > 0 {
			x += theme.Space2
		}
		fillRoundedRect(img, float32(x), 0, float32(c.w), height, radius)
		op := &text.DrawOptions{}
		op.GeoM.Translate(float64(x+chipPad), float64(height-c.h)/2)
		op.ColorScale.ScaleWithColor(theme.ScreenBackground)
		text.Draw(img, c.text, c.face, op)
		x += c.w
	}
	return img
}

// fillRoundedRect は角丸の塗り矩形を描く。キーキャップの箱に使う
func fillRoundedRect(dst *ebiten.Image, x, y, w, h, r float32) {
	var p vector.Path
	p.MoveTo(x+r, y)
	p.LineTo(x+w-r, y)
	p.ArcTo(x+w, y, x+w, y+r, r)
	p.LineTo(x+w, y+h-r)
	p.ArcTo(x+w, y+h, x+w-r, y+h, r)
	p.LineTo(x+r, y+h)
	p.ArcTo(x, y+h, x, y+h-r, r)
	p.LineTo(x, y+r)
	p.ArcTo(x, y, x+r, y, r)
	p.Close()
	op := &vector.DrawPathOptions{AntiAlias: true}
	op.ColorScale.ScaleWithColor(theme.TextPrimary)
	vector.FillPath(dst, &p, nil, op)
}

// Update は閉じる入力だけを読む。ヘルプ表示中は時間を進めない
func (st *KeyHelpState[W]) Update(_ W) (es.Transition[W], error) {
	if action, ok := keybind.ReadInput(st.input, keyHelpBindings); ok && action == inputmapper.ActionCloseMenu {
		return es.Transition[W]{Type: es.TransPop}, nil
	}
	return st.ConsumeTransition(), nil
}

// Draw は保持中の一覧を描く
func (st *KeyHelpState[W]) Draw(_ W, screen *ebiten.Image) error {
	st.body.Draw(uicore.NewEbitenCanvas(screen))
	return nil
}
