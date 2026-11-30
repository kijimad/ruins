package states

import (
	"fmt"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/messagedata"
	"github.com/kijimaD/ruins/internal/resources"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/overlay"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
)

// Choice は選択メニューの1項目。Run が選択時の実行で、戻り値のステート遷移で
// 画面を閉じる、別画面へ進む、などを表す。Header が真の行はカーソルが止まらない見出し
type Choice struct {
	Label string
	// Value はラベルに添える値。右寄せ列で描く。空なら列を作らない
	Value string
	Run   func(world w.World) (es.Transition[w.World], error)
	// Amount は束から個数を選べる行だけが持つ。nil の行では Shift+Enter も Enter と同じに動く
	Amount *ChoiceAmount
	Header bool
	// Indent は menuframe.Row.Indent へ渡す字下げの段数
	Indent int
	// Disabled が真の項目は淡色で出し、カーソルは止まらず選べない。状態で使えない項目を消さずに見せる
	Disabled bool
}

// ChoiceProps は選択メニューの表示スナップショット
type ChoiceProps struct {
	Title   string
	Choices []Choice
}

// ChoiceAmount は選択肢の行で束から個数を選ぶための組。Limit が2以上なら Shift+Enter で Title の数を選ぶ窓を開き、
// 選んだ数で Run を呼ぶ
type ChoiceAmount struct {
	Title string
	Limit int
	Run   func(world w.World, count int) (es.Transition[w.World], error)
}

// ChoiceMenuState は本文と選択肢だけの単純メニュー。ダンジョンメニュー・
// 交流メニュー・言語選択のように「選んで実行する」画面を1つの実装で担う。
// 選択肢は provide で毎フレーム解決するため、静的な画面は固定の選択肢を返せばよい
type ChoiceMenuState struct {
	es.BaseState[w.World]
	provide func(world w.World) (title string, choices []Choice)
	amount  overlay.Amount // 束から動かす個数を選ぶ窓。overlay として Screen に登録する
	// keys は Screen を組む時に足す入力。開いた時に2個以上から個数を選べる行があれば Shift+Enter を足す
	keys   []keybind.Binding
	screen *menuloop.Screen[ChoiceProps]
}

var _ es.State[w.World] = &ChoiceMenuState{}
var _ menuloop.KeyBindings = &ChoiceMenuState{}

// NewChoiceMenu は選択肢を返す provide を受け取り選択メニューを作る
func NewChoiceMenu(provide func(world w.World) (string, []Choice)) *ChoiceMenuState {
	return &ChoiceMenuState{provide: provide}
}

// OnStart はステートが開始される際に呼ばれる
func (st *ChoiceMenuState) OnStart(world w.World) error {
	if _, choices := st.provide(world); slices.ContainsFunc(choices, func(c Choice) bool { return c.Amount != nil && c.Amount.Limit >= 2 }) {
		st.keys = keybind.MenuSelectAmount
	}
	st.screen = menuloop.NewScreen[ChoiceProps](st, &st.amount)
	return nil
}

// KeyBindings は共通入力に足す入力を返す。個数を選べる行の無いメニューでは、ヘルプに効かない操作を出さないよう何も足さない
func (st *ChoiceMenuState) KeyBindings() []keybind.Binding {
	return st.keys
}

// Update はゲームステートの更新処理を行う
func (st *ChoiceMenuState) Update(world w.World) (es.Transition[w.World], error) {
	return st.screen.Update(world)
}

// Draw はゲームステートの描画処理を行う
func (st *ChoiceMenuState) Draw(_ w.World, screen *ebiten.Image) error {
	st.screen.Draw(screen)
	return nil
}

// DoAction は Action を実行する。選択で現在行の Run を呼び、その遷移を返す
func (st *ChoiceMenuState) DoAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case inputmapper.ActionMenuSelect:
		c, ok := st.selectedChoice()
		if !ok || c.Run == nil {
			return es.Transition[w.World]{Type: es.TransNone}, nil
		}
		return c.Run(world)
	case inputmapper.ActionMenuSelectAmount:
		c, ok := st.selectedChoice()
		if !ok {
			return es.Transition[w.World]{Type: es.TransNone}, nil
		}
		if c.Amount == nil || c.Amount.Limit < 2 {
			if c.Run == nil {
				return es.Transition[w.World]{Type: es.TransNone}, nil
			}
			return c.Run(world)
		}
		st.amount.Open(c.Amount.Title, c.Amount.Limit, nil, func(world w.World, count int) error {
			tr, err := c.Amount.Run(world, count)
			if err != nil {
				return err
			}
			st.SetTransition(tr)
			return nil
		})
		return es.Transition[w.World]{Type: es.TransNone}, nil
	default:
		return es.Transition[w.World]{}, fmt.Errorf("choiceMenu: unsupported action: %s", action)
	}
}

// selectedChoice はカーソルが当たっている、選べる行を返す。見出しと選べない行は ok=false
func (st *ChoiceMenuState) selectedChoice() (Choice, bool) {
	choices := st.screen.Props().Choices
	i := st.screen.Selection().ItemIndex
	if i < 0 || i >= len(choices) || choices[i].Header || choices[i].Disabled {
		return Choice{}, false
	}
	return choices[i], true
}

// Fetch は現在の選択肢を表示スナップショットへ射影する
func (st *ChoiceMenuState) Fetch(world w.World) (ChoiceProps, error) {
	title, choices := st.provide(world)
	return ChoiceProps{Title: title, Choices: choices}, nil
}

// Menu は単一タブの選択リストとして構成を返す。見出し行はカーソルを飛ばし、多い画面はページ送りする
func (st *ChoiceMenuState) Menu(props ChoiceProps) menuloop.MenuConfig {
	skips := make([]bool, len(props.Choices))
	for i, c := range props.Choices {
		skips[i] = c.Header || c.Disabled
	}
	return menuloop.MenuConfig{Key: "choice", TabCount: 1, ItemCounts: []int{len(props.Choices)}, ItemsPerPage: menuloop.ItemsPerPageAuto, Skips: [][]bool{skips}}
}

// ViewUI は選択肢の一覧を中央パネルに uicore のツリーで組んで返す。
// Screen はこれを EbitenCanvas で本体として描く。
func (st *ChoiceMenuState) ViewUI(world w.World, props ChoiceProps, cursor menuloop.Selection, res resources.UIResources) uicore.Drawable {
	// いずれかが Value を持つなら右寄せ列を足し、全行を2セルで揃える
	hasValue := false
	for _, c := range props.Choices {
		if c.Value != "" {
			hasValue = true
			break
		}
	}
	cols := styled.Cols(styled.Name())
	if hasValue {
		cols = styled.Cols(styled.Name(), styled.Num())
	}
	rows := make([]menuframe.Row, len(props.Choices))
	for i, c := range props.Choices {
		cells := styled.TextCells(c.Label)
		if hasValue {
			cells = styled.TextCells(c.Label, c.Value)
		}
		rows[i] = menuframe.Row{Cells: cells, Header: c.Header, Indent: c.Indent, Disabled: c.Disabled}
	}
	perPage := menuframe.ListCapacity(world, false, true)
	// ページ表示はフッタ行の右端に出す。1ページのメニューは内容を上端から並べる。
	list, pager := menuframe.RenderList(cursor.ItemIndex, rows, cols, menuframe.ListOpts{ItemsPerPage: perPage}, res)
	return menuframe.PanelScreen(world, res, props.Title, list, keybind.HelpHint(world), pager)
}

// pushChoice は指定ファクトリの state を push する Choice.Run を返す。選択メニューの共通部品
func pushChoice(factory es.StateFactory[w.World]) func(w.World) (es.Transition[w.World], error) {
	return func(_ w.World) (es.Transition[w.World], error) {
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{factory}}, nil
	}
}

// popAfter は fn を実行して閉じる Choice.Run を返す
func popAfter(fn func(w.World) error) func(w.World) (es.Transition[w.World], error) {
	return func(world w.World) (es.Transition[w.World], error) {
		if err := fn(world); err != nil {
			return es.Transition[w.World]{}, err
		}
		return es.Transition[w.World]{Type: es.TransPop}, nil
	}
}

// stayAfter は fn を実行してメニューに留まる Choice.Run を返す。敵やPropの連続スポーンに使う。
// ステート遷移を求める fn には使わない。求めはメニューを閉じてから処理されるので、続けて求めるとエラーになる
func stayAfter(fn func(w.World) error) func(w.World) (es.Transition[w.World], error) {
	return func(world w.World) (es.Transition[w.World], error) {
		return es.Transition[w.World]{Type: es.TransNone}, fn(world)
	}
}

// pushMessage は指定メッセージ画面を push する Choice.Run を返す
func pushMessage(md *messagedata.MessageData) func(w.World) (es.Transition[w.World], error) {
	return pushChoice(func() (es.State[w.World], error) { return NewMessageState(md) })
}
