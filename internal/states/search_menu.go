package states

import (
	"fmt"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/hooks"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
)

const (
	// searchMenuKey は検索メニューのカーソルの状態を store に置くキー
	searchMenuKey = "search"
	// searchQueryMaxLength は検索の文字列の最大の文字数
	searchQueryMaxLength = 40
)

// actionSelectStay は検索メニューで、選んだ項目を実行し、画面を閉じずに留まる操作
const actionSelectStay inputmapper.ActionID = "menu_select_stay"

// searchReservedChars は検索の文字に入れない文字の集合。ヘルプを開くキーが打つ ? は、どの画面でもヘルプの意味に予約する
const searchReservedChars = "?"

// searchKeys は検索メニューの操作のキー束縛。文字になるキーは検索の文字に回すので、文字にならないキーと、
// どの画面でもヘルプを開く ? だけを使う
var searchKeys = keybind.MustMerge([]keybind.Binding{
	{Key: ebiten.KeyArrowLeft, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuLeft, Label: "Page"},
	{Key: ebiten.KeyArrowRight, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuRight, Label: "Page"},
	{Key: ebiten.KeyArrowUp, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuUp, Label: "Select"},
	{Key: ebiten.KeyArrowDown, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuDown, Label: "Select"},
	{Key: ebiten.KeyEnter, Shift: keybind.ShiftForbidden, Press: keybind.PressJust, Action: inputmapper.ActionMenuSelect, Label: "Confirm"},
	{Key: ebiten.KeyEnter, Shift: keybind.ShiftRequired, Press: keybind.PressJust, Action: actionSelectStay, Label: "Confirm and stay"},
	{Key: ebiten.KeySlash, Shift: keybind.ShiftRequired, Press: keybind.PressJust, Action: inputmapper.ActionOpenKeyHelp, Label: "Help"},
	{Key: ebiten.KeyEscape, Press: keybind.PressJust, Action: inputmapper.ActionMenuCancel, Label: "Back"},
})

// searchProps は検索メニューの表示スナップショット。関数を持つ選択肢は state に置き、ここには表示する値だけを置く
type searchProps struct {
	Query    string
	Labels   []string
	Headers  []bool
	Indents  []int
	Disabled []bool
}

// SearchMenuState は打った文字で選択肢を絞り込み、選んで実行する画面。
//
// 文字になるキーは検索の文字に回し、操作は searchKeys の文字にならないキーで行う。こうして文字の入力と操作のキーが
// 重ならないようにする。どの画面でもヘルプを開く ? だけは例外で、検索の文字に入れない。
// 文字は名前入力と同じく ebiten.AppendInputChars を直に読むので、再生では流し込めない
type SearchMenuState struct {
	es.BaseState[w.World]

	provide  func(world w.World) []Choice
	query    string
	matches  []Choice
	mount    *hooks.Mount[searchProps]
	body     uicore.Drawable
	pageSize int
}

var _ es.State[w.World] = &SearchMenuState{}

// NewSearchMenu は選択肢を返す provide を受け取り検索メニューを作る。選択肢は毎フレーム provide で解決する。
// 絞り込んだ一覧はラベルだけを描き、Value と Choice.Indent は使わない。字下げは見出しの下にあるかで決める
func NewSearchMenu(provide func(world w.World) []Choice) *SearchMenuState {
	return &SearchMenuState{provide: provide}
}

// OnStart はステートが開始される際に呼ばれる
func (st *SearchMenuState) OnStart(world w.World) error {
	st.mount = hooks.NewMount[searchProps]()
	st.pageSize = menuframe.ListCapacity(frameOf(world), false, true)
	return nil
}

// Update は操作と文字の入力を読み、絞り込んだ選択肢で画面を組み直す
func (st *SearchMenuState) Update(world w.World) (es.Transition[w.World], error) {
	// 操作は文字より先に読む。選ぶ行を、前のフレームに画面に見えていた一覧から決めるため
	if action, ok := keybind.ReadInput(world.Resources.Input, searchKeys); ok && !st.mount.DispatchNav(action) {
		tr, err := st.DoAction(world, action)
		if err != nil || tr.Type != es.TransNone {
			return tr, err
		}
	}
	st.query, _ = readTextInput(world, st.query, searchQueryMaxLength, searchReservedChars)
	queryChanged := st.query != st.mount.GetProps().Query

	st.matches = filterChoices(st.provide(world), st.query)
	props := searchProps{Query: st.query, Labels: make([]string, len(st.matches)), Headers: make([]bool, len(st.matches)), Indents: make([]int, len(st.matches)), Disabled: make([]bool, len(st.matches))}
	skips := make([]bool, len(st.matches))
	underHeader := false
	for i, c := range st.matches {
		props.Labels[i] = c.Label
		props.Headers[i] = c.Header
		props.Disabled[i] = c.Disabled
		skips[i] = c.Header || c.Disabled
		if c.Header {
			underHeader = true
		} else if underHeader {
			props.Indents[i] = 1
		}
	}
	st.mount.SetProps(props)
	cfg := hooks.TabMenuConfig{TabCount: 1, ItemCounts: []int{len(st.matches)}, ItemsPerPage: st.pageSize, Skips: [][]bool{skips}}
	if queryChanged {
		hooks.SetTab(st.mount.Store(), searchMenuKey, cfg, 0)
	}
	hooks.UseTabMenu(st.mount.Store(), searchMenuKey, cfg)

	if st.mount.Update() || st.body == nil {
		st.body = st.view(world, props)
	}
	return st.ConsumeTransition(), nil
}

// Draw は保持中の画面を描く
func (st *SearchMenuState) Draw(_ w.World, screen *ebiten.Image) error {
	if st.body != nil {
		st.body.Draw(uicore.NewEbitenCanvas(screen))
	}
	return nil
}

// DoAction は Action を実行する。選択でカーソルの行の Run を呼び、その遷移を返す
func (st *SearchMenuState) DoAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel:
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case inputmapper.ActionOpenKeyHelp:
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{menuloop.NewKeyHelpState(searchKeys, envOf)}}, nil
	case inputmapper.ActionMenuSelect:
		return st.runCursor(world)
	case actionSelectStay:
		// 閉じる遷移だけを打ち消す。別の画面へ進む遷移はそのまま進む。未処理のステート遷移の求めがあれば、
		// 閉じないと求めが処理されず、次の求めが重なってエラーになるので閉じる
		tr, err := st.runCursor(world)
		if err == nil && tr.Type == es.TransPop && !lifecycle.HasStateChangeRequest(world) {
			tr = es.Transition[w.World]{Type: es.TransNone}
		}
		return tr, err
	default:
		return es.Transition[w.World]{}, fmt.Errorf("searchMenu: unsupported action: %s", action)
	}
}

// runCursor はカーソルの行の Run を呼び、その遷移を返す。使えない行や一致が無い時は何もしない
func (st *SearchMenuState) runCursor(world w.World) (es.Transition[w.World], error) {
	i := st.cursor()
	if i < 0 || i >= len(st.matches) || st.matches[i].Header || st.matches[i].Disabled || st.matches[i].Run == nil {
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	return st.matches[i].Run(world)
}

// cursor は画面に見えているカーソルの行を返す
func (st *SearchMenuState) cursor() int {
	ms, _ := hooks.GetState[hooks.TabMenuState](st.mount, searchMenuKey)
	return ms.ItemIndex
}

// view は検索の文字列をプロンプトとキャレットで挟んで題にし、絞り込んだ選択肢を一覧にして組む
func (st *SearchMenuState) view(world w.World, props searchProps) uicore.Drawable {
	f := frameOf(world)
	res := f.UI
	rows := make([]menuframe.Row, len(props.Labels))
	for i, label := range props.Labels {
		rows[i] = menuframe.Row{Cells: styled.TextCells(label), Header: props.Headers[i], Indent: props.Indents[i], Disabled: props.Disabled[i]}
	}
	opts := menuframe.ListOpts{ItemsPerPage: st.pageSize, EmptyText: query.T(world, "No matches")}
	list, pager := menuframe.RenderList(st.cursor(), rows, styled.Cols(styled.Name()), opts, res)
	title := "> " + props.Query + "|"
	return menuframe.PanelScreen(f, title, list, keybind.HelpHint(query.Translator(world)), pager)
}

// filterChoices は q を空白で区切った語を、大文字と小文字を区別せず全て含むラベルの選択肢を返す。
// 見出しは次の見出しまでの選択肢をまとめ、その中に残る選択肢がある時だけ返す
func filterChoices(choices []Choice, q string) []Choice {
	words := strings.Fields(strings.ToLower(q))
	out := make([]Choice, 0, len(choices))
	header := -1
	for i, c := range choices {
		if c.Header {
			header = i
			continue
		}
		label := strings.ToLower(c.Label)
		matched := true
		for _, word := range words {
			if !strings.Contains(label, word) {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		if header >= 0 {
			out = append(out, choices[header])
			header = -1
		}
		out = append(out, c)
	}
	return out
}
