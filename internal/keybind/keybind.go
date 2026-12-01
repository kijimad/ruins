// Package keybind はキーボード入力を Action へ変換し、再生時は world の供給源へ差し替える。
// メニュー・overlay・フィールドの全文脈から使い、入力層の差し替え点を1つにする。
// menuloop は overlay を import するため overlay から menuloop は呼べない。両者より下の
// このパッケージに置くことで、循環せず入力経路を共有できる。
//
// 文脈ごとのキーは Binding の表で宣言し、変換の実行はこのパッケージが担う。
// キー読み取りが呼び出し側へ散らないので、キー→Action 対応をまとめて単体テストできる。
package keybind

import (
	"fmt"

	"github.com/kijimaD/ruins/internal/i18n"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/input"
	"github.com/kijimaD/ruins/internal/inputmapper"
	w "github.com/kijimaD/ruins/internal/world"
)

// ShiftMode は Binding が Shift 押下をどう扱うかを表す
type ShiftMode int

const (
	// ShiftAny は Shift の押下状態を問わない
	ShiftAny ShiftMode = iota
	// ShiftRequired は Shift が押されているときだけ一致する
	ShiftRequired
	// ShiftForbidden は Shift が押されていないときだけ一致する
	ShiftForbidden
)

// PressMode はキーの押下判定の種類
type PressMode int

const (
	// PressJust は押した瞬間の1フレームだけ発火する
	PressJust PressMode = iota
	// PressRepeat は押しっぱなしでリピート発火する。移動やカーソル送りに使う
	PressRepeat
)

const (
	// repeatDelay は押したフレームから最初に繰り返すまでのフレーム数。60TPS で500ミリ秒
	repeatDelay = 30
	// repeatInterval は繰り返しの間隔のフレーム数。60TPS で50ミリ秒
	repeatInterval = 3
)

// Binding は1つのキー操作と Action の対応。表の順で評価する
type Binding struct {
	Key    ebiten.Key
	Shift  ShiftMode
	Press  PressMode
	Action inputmapper.ActionID
	Label  i18n.Msgid // ヒント表示。空なら隠しキーとしてヒントに出さない
}

// MenuCommon はメニュー共通のキー束縛。画面固有の断片と MustMerge で1枚に合成して使う。
// 左右キーはページ送り、Tab キーはタブ切替に固定し、全メニューで意味を揃える。
// 長い一覧は上下でカーソルがページ境界を越えても自動でページが繰られる。
// 全行の条件が互いに素なので、行の順序に意味は無い。
// Shift+Tab は Tab の逆向きなので Label を持たせずヒントに出さない。
// Enter は Shift 無しに限り、Shift+Enter を数を選べるメニューの MenuSelectAmount へ空ける
var MenuCommon = []Binding{
	{Key: ebiten.KeyArrowLeft, Press: PressRepeat, Action: inputmapper.ActionMenuLeft, Label: "Page"},
	{Key: ebiten.KeyArrowRight, Press: PressRepeat, Action: inputmapper.ActionMenuRight, Label: "Page"},
	{Key: ebiten.KeyArrowUp, Press: PressRepeat, Action: inputmapper.ActionMenuUp, Label: "Select"},
	{Key: ebiten.KeyArrowDown, Press: PressRepeat, Action: inputmapper.ActionMenuDown, Label: "Select"},
	{Key: ebiten.KeyTab, Shift: ShiftRequired, Press: PressJust, Action: inputmapper.ActionMenuTabPrev},
	{Key: ebiten.KeyTab, Shift: ShiftForbidden, Press: PressJust, Action: inputmapper.ActionMenuTabNext, Label: "Tab"},
	{Key: ebiten.KeyEnter, Shift: ShiftForbidden, Press: PressJust, Action: inputmapper.ActionMenuSelect, Label: "Confirm"},
	{Key: ebiten.KeySlash, Shift: ShiftRequired, Press: PressJust, Action: inputmapper.ActionOpenKeyHelp, Label: "Help"},
	{Key: ebiten.KeyEscape, Press: PressJust, Action: inputmapper.ActionMenuCancel, Label: "Back"},
}

// MenuSelectAmount は束から動かす個数を選んで決めるキー。数を選べるメニューだけが自分の表に足す。
// MenuCommon に入れると、数を扱わないメニューにも知らない操作が届く
var MenuSelectAmount = []Binding{
	{Key: ebiten.KeyEnter, Shift: ShiftRequired, Press: PressJust, Action: inputmapper.ActionMenuSelectAmount, Label: "Choose amount"},
}

// ReadInput は1フレームぶんの入力を Action として読む。world が入力供給源を
// 持つならそこから読み、持たない本番ではキーボードから変換する。
// ここで入れ替わるのはキー入力の有無だけで、後段の DoAction 以降は本番と完全に同じ経路を通る。
// table は MustMerge 済みの1枚を渡す。実行時に表を重ねる階層は持たない
func ReadInput(world w.World, table []Binding) (inputmapper.ActionID, bool) {
	if src := world.Resources.InputSource; src != nil {
		return src()
	}
	return Convert(world.Resources.Keyboard, table)
}

// ReadKeyboard は入力供給源を見ずにキーボードから読む。
// 再生で流し込めない文字の入力と一緒に読む、決める・戻る・消す操作のためだけに使う
func ReadKeyboard(world w.World, table []Binding) (inputmapper.ActionID, bool) {
	return Convert(world.Resources.Keyboard, table)
}

// Convert はキー入力を Action に変換する。本番の入力経路。
// 結果は押している間のフレーム数だけで決まり、呼ぶ回数や順序で変わらない。
// 表の行は条件が互いに素になるよう MustMerge が検証済みなので、評価順に意味は無い
func Convert(kb input.Keyboard, table []Binding) (inputmapper.ActionID, bool) {
	shift := kb.PressDuration(ebiten.KeyShiftLeft) > 0 || kb.PressDuration(ebiten.KeyShiftRight) > 0
	for _, b := range table {
		if b.Shift == ShiftRequired && !shift {
			continue
		}
		if b.Shift == ShiftForbidden && shift {
			continue
		}
		if !pressed(kb.PressDuration(b.Key), b.Press) {
			continue
		}
		return b.Action, true
	}
	return "", false
}

// MustMerge は束縛表の断片を1枚に合成する。条件が重なる行の組があれば panic で拒否し、
// ある断片が別の断片のキーを黙って影で食う継承的な事故を構築時に締め出す。
// 検査が走るのは合成の実行時。パッケージ変数の表は起動時に、Screen の表はその画面の構築時に走る
func MustMerge(fragments ...[]Binding) []Binding {
	var table []Binding
	for _, f := range fragments {
		table = append(table, f...)
	}
	if err := validate(table); err != nil {
		panic(err)
	}
	return table
}

// validate は表の全行対で条件の重なりを検査する。同じキーで Shift 条件が交差する組は、
// どちらが発火するかが行順に依存するため拒否する。
// PressMode は検査に含めない。ShiftRequired と ShiftForbidden は同時に真になれない排他条件だが、
// PressRepeat と PressJust は押した瞬間に両方成立しうるので、キーを分ける条件として使えない。
// 同じキーを押下モードで振り分けるのでなく、キー自体を分けて設計する
func validate(table []Binding) error {
	for i, a := range table {
		for _, b := range table[i+1:] {
			if a.Key != b.Key {
				continue
			}
			shiftOverlap := a.Shift == ShiftAny || b.Shift == ShiftAny || a.Shift == b.Shift
			if !shiftOverlap {
				continue
			}
			return fmt.Errorf("keybind: overlapping bindings: %s and %s compete for key %v", a.Action, b.Action, a.Key)
		}
	}
	return nil
}

// pressed は押している間のフレーム数 d が押下モードで発火するフレームかを返す。
// PressJust は押したフレームだけなので、押したまま次の画面が開いても次の画面では発火しない
func pressed(d int, mode PressMode) bool {
	switch mode {
	case PressJust:
		return d == 1
	case PressRepeat:
		return d == 1 || d > repeatDelay && (d-1-repeatDelay)%repeatInterval == 0
	}
	panic(fmt.Sprintf("keybind: unknown press mode %d", mode))
}
