package states

import (
	"fmt"
	"slices"

	"github.com/kijimaD/ruins/internal/i18n"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/overlay"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	"github.com/kijimaD/ruins/internal/widgets/uiresource"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// verbID は動詞タブ1つを識別する
type verbID string

const (
	verbExamine     verbID = "examine"     // 調べる
	verbPlace       verbID = "place"       // 置く
	verbConsume     verbID = "consume"     // 食べる。飲み物も含む
	verbRead        verbID = "read"        // 読む
	verbUse         verbID = "use"         // 使う
	verbThrow       verbID = "throw"       // 投げる
	verbDisassemble verbID = "disassemble" // 分解する
	verbWeld        verbID = "weld"        // 溶接する
)

// itemVerb は動詞タブ1つ分の定義。Accept で対象アイテムを絞り、Exec で選択アイテムへ動詞を適用する。
// Exec が nil の動詞は実行を持たず、Enter で詳細モーダルを開く。調べるがこれに当たる。
// 動詞はこの構造体を単一の真実にする。キー・アクション・表示・振る舞いを1行にまとめ、
// HandleInput のキー変換と verbByAction のアクション対応はこの一覧から導く。追加は1行で足りる。
type itemVerb struct {
	ID    verbID
	Label i18n.Msgid
	// KeyHint はタブ見出しに添える直達ショートカットの表記。大文字は Shift 併用を表す。
	// 調べる X は Shift+x、置く d は KeyD をそのまま押す
	KeyHint string
	// Key と Shift は直達ショートカットのキー。Shift は同じキーの動詞を Shift の有無で分ける。
	// Action はそのショートカットが発するアクション。ダンジョン等からの直達もこのアクションで届く
	Key    ebiten.Key
	Shift  keybind.ShiftMode
	Action inputmapper.ActionID
	Accept func(world w.World, entity ecs.Entity) bool
	Exec   func(world w.World, entity ecs.Entity) (es.Transition[w.World], error)
	// ExecUnits は束から選んだ個数で動詞を適用する。品物の場所を移す動詞だけが持ち、Shift+Enter で数を選ぶ窓を開く。
	// nil の動詞では Shift+Enter も Enter と同じに動く
	ExecUnits func(world w.World, entity ecs.Entity, count int) (es.Transition[w.World], error)
}

// verbList は表示順に並べた動詞タブの一覧。タブ順を兼ねる。内容は定数なのでパッケージ変数で1度だけ構築する。
var verbList = []itemVerb{
	{
		ID:      verbExamine,
		Label:   "Inspect",
		KeyHint: "X",
		Key:     ebiten.KeyX,
		Shift:   keybind.ShiftRequired,
		Action:  ActionVerbExamine,
		Accept:  func(_ w.World, _ ecs.Entity) bool { return true },
		Exec:    nil,
	},
	{
		ID:      verbPlace,
		Label:   "Drop",
		KeyHint: "d",
		Key:     ebiten.KeyD,
		Shift:   keybind.ShiftForbidden,
		Action:  ActionVerbPlace,
		// 装着アイテムは設備画面からのみ装着する。素で落とすと展開空間外に設備が残るので落とさせない
		Accept: func(world w.World, entity ecs.Entity) bool { return !world.Components.Deployable.Has(entity) },
		Exec: func(world w.World, entity ecs.Entity) (es.Transition[w.World], error) {
			return execPlace(world, entity, query.GetEntityCount(world, entity))
		},
		ExecUnits: execPlace,
	},
	{
		ID:      verbConsume,
		Label:   "Eat",
		KeyHint: "e",
		Key:     ebiten.KeyE,
		Action:  ActionVerbConsume,
		Accept:  activity.CanEat,
		Exec:    execEat,
	},
	{
		ID:      verbRead,
		Label:   "Read",
		KeyHint: "r",
		Key:     ebiten.KeyR,
		Action:  ActionVerbRead,
		Accept:  func(world w.World, entity ecs.Entity) bool { return world.Components.Book.Has(entity) },
		Exec:    execRead,
	},
	{
		ID:      verbUse,
		Label:   "Use",
		KeyHint: "t",
		Key:     ebiten.KeyT,
		Shift:   keybind.ShiftForbidden,
		Action:  ActionVerbUse,
		Accept:  acceptUse,
		Exec:    execUse,
	},
	{
		ID:      verbThrow,
		Label:   "Throw",
		KeyHint: "T",
		Key:     ebiten.KeyT,
		Shift:   keybind.ShiftRequired,
		Action:  ActionVerbThrow,
		Accept:  query.CanThrow,
		Exec:    execThrow,
	},
	{
		ID:      verbDisassemble,
		Label:   "Disassemble",
		KeyHint: "D",
		Key:     ebiten.KeyD,
		Shift:   keybind.ShiftRequired,
		Action:  ActionVerbDisassemble,
		Accept:  acceptDisassemble,
		Exec:    execDisassemble,
	},
	{
		ID:      verbWeld,
		Label:   "Weld",
		KeyHint: "w",
		Key:     ebiten.KeyW,
		Action:  ActionVerbWeld,
		Accept:  acceptWeld,
		Exec:    execWeld,
	},
}

// acceptWeld は溶接で直せる傷んだ部品を溶接するの対象とする。外して持ち帰った部品も、付けずに直せる
func acceptWeld(world w.World, entity ecs.Entity) bool {
	if !world.Components.VehicleFrame.Has(entity) || world.Components.VehicleFrame.Get(entity).Weld == nil {
		return false
	}
	charge := world.Components.Charge.Get(entity)
	return charge.Current < charge.Max
}

// execWeld は選択した部品を溶接し、結果をログに出してダンジョンへ戻る。判定と文言は設備の画面の溶接と同じ
func execWeld(world w.World, entity ecs.Entity) (es.Transition[w.World], error) {
	return es.Transition[w.World]{Type: es.TransPop}, weldPart(world, entity)
}

// acceptDisassemble は材質の素材に戻せるアイテムを分解するの対象とする
func acceptDisassemble(world w.World, entity ecs.Entity) bool {
	_, _, ok := query.ItemDisassemblyYield(world, entity)
	return ok
}

// execDisassemble は選択アイテムの分解を開始しダンジョンへ戻る。分解は重さに応じて複数ターンかかる
func execDisassemble(world w.World, entity ecs.Entity) (es.Transition[w.World], error) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return es.Transition[w.World]{}, err
	}
	if _, err := activity.Execute(activity.NewDisassembleActivity(entity, world), player, world); err != nil {
		return es.Transition[w.World]{}, err
	}
	return es.Transition[w.World]{Type: es.TransPop}, nil
}

// execPlace は選択アイテムの束から count 個をプレイヤーの足元に置いてダンジョンへ戻る。置く位置は指定しない
func execPlace(world w.World, entity ecs.Entity, count int) (es.Transition[w.World], error) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return es.Transition[w.World]{}, err
	}
	dest := gc.GridElement{Coord: world.Components.GridElement.Get(player).Coord}
	if _, err := activity.Execute(activity.NewDropActivity(entity, dest, count), player, world); err != nil {
		return es.Transition[w.World]{}, err
	}
	return es.Transition[w.World]{Type: es.TransPop}, nil
}

// execThrow は持ち物画面を、選択アイテムを投げる敵を狙う画面に切り替える。投げても取り消しても、持ち物画面を開いた元の画面へ戻る
func execThrow(world w.World, entity ecs.Entity) (es.Transition[w.World], error) {
	attack, ok := query.ThrowAttackOf(world, entity)
	if !ok {
		return es.Transition[w.World]{}, fmt.Errorf("item cannot be thrown: %v", entity)
	}
	return es.Transition[w.World]{Type: es.TransSwitch, NewStateFuncs: []es.StateFactory[w.World]{
		func() (es.State[w.World], error) {
			return NewTargetingState(throwMode{item: entity, attack: attack}), nil
		},
	}}, nil
}

// acceptUse は使うの効果を持つ物と、スイッチを持つ物を使うの対象とする。車載の設備は車体に置いて隣から点け消しする
func acceptUse(world w.World, entity ecs.Entity) bool {
	return activity.CanUse(world, entity) || (world.Components.Switch.Has(entity) && !world.Components.Deployable.Has(entity))
}

// execUse は使うの動詞を実行しダンジョンへ戻る。スイッチを持つ物は点け消しし、ほかは使うの効果を適用する
func execUse(world w.World, entity ecs.Entity) (es.Transition[w.World], error) {
	if world.Components.Switch.Has(entity) {
		return execItemActivity(world, activity.NewToggleActivity(entity))
	}
	return execItemActivity(world, activity.NewUseItemActivity(entity))
}

// execEat は選択アイテムを食べダンジョンへ戻る
func execEat(world w.World, entity ecs.Entity) (es.Transition[w.World], error) {
	return execItemActivity(world, activity.NewEatItemActivity(entity))
}

// execItemActivity はプレイヤーにアイテムのアクティビティを実行させダンジョンへ戻る
func execItemActivity(world w.World, act *gc.Activity) (es.Transition[w.World], error) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return es.Transition[w.World]{}, err
	}
	if _, err := activity.Execute(act, player, world); err != nil {
		return es.Transition[w.World]{}, err
	}
	return es.Transition[w.World]{Type: es.TransPop}, nil
}

// execRead は選択した本の読書を開始しダンジョンへ戻る。読了は複数ターンにわたりダンジョンの進行が駆動する。
func execRead(world w.World, entity ecs.Entity) (es.Transition[w.World], error) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return es.Transition[w.World]{}, err
	}
	act := activity.NewReadActivity(entity, world)
	if _, err := activity.Execute(act, player, world); err != nil {
		// Execute が返すエラーはシステムの致命エラーだけ。最上位まで伝播させる。
		// スキル不足や周囲の敵などのユーザー起因の失敗は Execute が gamelog へ出したうえで
		// err=nil を返すため、ここには来ず通常どおり閉じる
		return es.Transition[w.World]{}, err
	}
	return es.Transition[w.World]{Type: es.TransPop}, nil
}

// verbByAction はダンジョン等からの直達アクションを対応する動詞へ対応づける。verbList から導く
func verbByAction(action inputmapper.ActionID) (verbID, bool) {
	for _, v := range verbList {
		if v.Action == action {
			return v.ID, true
		}
	}
	return "", false
}

// verbTabIndex は動詞のタブ位置を返す
func verbTabIndex(id verbID) int {
	for i, v := range verbList {
		if v.ID == id {
			return i
		}
	}
	return 0
}

const itemActionMenuKey = "item_action"

// ItemActionState は動詞タブ画面のステート。上部の動詞タブを切り替え、その動詞に使えるアイテムだけを
// 名前のみで一覧する。Enter で即実行しダンジョンへ戻る。x で選択中アイテムの詳細モーダルを開く。
type ItemActionState struct {
	es.BaseState[w.World]

	initialVerb verbID         // 開いた直後に表示する動詞タブ
	detail      overlay.Detail // 詳細モーダル。overlay として Screen に登録する
	amount      overlay.Amount // 束から動かす個数を選ぶ窓。overlay として Screen に登録する
	screen      *menuloop.Screen[w.World, ItemActionProps]
}

var _ es.State[w.World] = &ItemActionState{}
var _ menuloop.KeyBindings = &ItemActionState{}

// NewItemActionState は動詞タブ画面を initial のタブで開くファクトリを返す
func NewItemActionState(initial verbID) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return &ItemActionState{initialVerb: initial}, nil
	}
}

// OnStart はステートが開始される際に呼ばれる
func (st *ItemActionState) OnStart(_ w.World) error {
	st.detail = overlay.NewEntityDetail(st.selectedEntity)
	st.screen = menuloop.NewScreen[w.World, ItemActionProps](st, envOf, &st.detail, &st.amount)
	return nil
}

// Update はステートの更新処理
func (st *ItemActionState) Update(world w.World) (es.Transition[w.World], error) {
	return st.screen.Update(world)
}

// Draw はステートの描画処理
func (st *ItemActionState) Draw(_ w.World, screen *ebiten.Image) error {
	st.screen.Draw(screen)
	return nil
}

// itemActionBindings は詳細モーダルの x と動詞ショートカットの束縛表。verbList から導くので
// 動詞の追加で列挙は要らない。Shift 無しの x は動詞でなく詳細モーダルを開く。
// Shift+x の調べるとキーを共有するので、詳細の束縛を先頭に置く。verbList は定数なので1度だけ組む
var itemActionBindings = func() []keybind.Binding {
	bindings := slices.Concat(detailOpenBindings, keybind.MenuSelectAmount)
	for _, v := range verbList {
		bindings = append(bindings, keybind.Binding{Key: v.Key, Shift: v.Shift, Action: v.Action})
	}
	return bindings
}()

// KeyBindings は動詞タブへの直達キーを共通入力に足す
func (st *ItemActionState) KeyBindings() []keybind.Binding {
	return itemActionBindings
}

// DoAction は Action を実行する
func (st *ItemActionState) DoAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case ActionOpenItemDetail:
		st.detail.Open(world)
		return es.Transition[w.World]{Type: es.TransNone}, nil
	case inputmapper.ActionMenuSelect:
		return st.executeSelected(world)
	case inputmapper.ActionMenuSelectAmount:
		return st.executeSelectedUnits(world)
	default:
		// 動詞の直達キーは対応タブへジャンプする。verbList から導くので動詞追加で列挙は要らない
		if v, ok := verbByAction(action); ok {
			st.jumpToTab(v)
			return es.Transition[w.World]{Type: es.TransNone}, nil
		}
		return es.Transition[w.World]{}, fmt.Errorf("unknown action: %s", action)
	}
}

// Fetch は世界から表示 props を構築する。menuloop.Model の Model 部にあたる。
// アイテムメニューはプレイヤーの操作でしか開かないので、プレイヤー不在は不変条件違反として返す
func (st *ItemActionState) Fetch(world w.World) (ItemActionProps, error) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return ItemActionProps{}, err
	}
	backpack := query.BackpackStacks(world, player)

	vs := verbList
	tabs := make([]verbTabData, len(vs))
	for i, verb := range vs {
		items := make([]itemRowData, 0, len(backpack))
		for _, stack := range backpack {
			if !verb.Accept(world, stack.Rep) {
				continue
			}
			items = append(items, newItemActionEntry(world, stack))
		}
		tabs[i] = verbTabData{ID: verb.ID, Label: query.T(world, verb.Label), Key: verb.KeyHint, Items: items}
	}
	return ItemActionProps{Tabs: tabs}, nil
}

// Menu は一覧の構成を返す。menuloop.Model の Menu 部にあたる
func (st *ItemActionState) Menu(props ItemActionProps) menuloop.MenuConfig {
	itemCounts := menuloop.ItemCounts(props.Tabs)
	return menuloop.MenuConfig{Key: itemActionMenuKey, TabCount: len(props.Tabs), ItemCounts: itemCounts, ItemsPerPage: menuloop.ItemsPerPageAuto, InitialTab: verbTabIndex(st.initialVerb)}
}

// ViewUI は動詞タブとアイコン付きアイテム一覧を組む。
func (st *ItemActionState) ViewUI(world w.World, env menuloop.Env, props ItemActionProps, cursor menuloop.Selection) uicore.Drawable {
	res := env.Frame.UI
	labels := make([]string, len(props.Tabs))
	for i, tab := range props.Tabs {
		if tab.Key != "" {
			labels[i] = fmt.Sprintf("%s(%s)", tab.Label, tab.Key)
		} else {
			labels[i] = tab.Label
		}
	}
	content, pager := st.buildItemListUI(world, props, cursor.TabIndex, cursor.ItemIndex, cursor.PageSize, res)
	return menuframe.TabScreen(env.Frame, "", labels, cursor.TabIndex, content, keybind.HelpHint(env.Translate), pager)
}

// ================
// Props
// ================

// ItemActionProps は画面の表示 props。menuloop.Screen の型引数として渡す
type ItemActionProps struct {
	Tabs []verbTabData
}

type verbTabData struct {
	menuloop.Tab[itemRowData]

	ID  verbID
	Key string // タブ見出しに添える直達ショートカット表記
}

func (st *ItemActionState) jumpToTab(target verbID) {
	st.screen.SetTab(verbTabIndex(target))
}

func newItemActionEntry(world w.World, stack query.Stack) itemRowData {
	// 1行は1スタックなので、重量は個数分の合計にして行内の粒度を名前の個数と揃える。
	// 1個分の値は詳細モーダルが受け持つ
	total := query.GetEntityWeight(world, stack.Rep) * consts.Milligram(stack.Count)
	entry := itemRowData{
		Entity: stack.Rep,
		Name:   query.GetEntityName(stack.Rep, world),
		Weight: total.KgString(),
		Count:  stack.Count,
	}
	if world.Components.Description.Has(stack.Rep) {
		entry.Desc = query.T(world, world.Components.Description.Get(stack.Rep).Description)
	}
	return entry
}

// ================
// View
// ================

// executeSelected は選択中アイテムへ現在の動詞を適用する。Exec を持たない調べるは詳細モーダルを開く
func (st *ItemActionState) executeSelected(world w.World) (es.Transition[w.World], error) {
	cursor := st.screen.Selection()
	vs := verbList
	if cursor.TabIndex >= len(vs) {
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	verb := vs[cursor.TabIndex]
	if verb.Exec == nil {
		st.detail.Open(world)
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}

	entity, ok := st.selectedEntity()
	if !ok {
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	return verb.Exec(world, entity)
}

// executeSelectedUnits は選択中の束から動かす個数を選ぶ窓を開き、選んだ数で現在の動詞を適用する。
// 数を選べない動詞と1個だけの束は、選ぶものが無いので executeSelected と同じに動く
func (st *ItemActionState) executeSelectedUnits(world w.World) (es.Transition[w.World], error) {
	cursor := st.screen.Selection()
	props := st.screen.Props()
	if cursor.TabIndex >= len(verbList) || cursor.ItemIndex >= len(props.Tabs[cursor.TabIndex].Items) {
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	verb := verbList[cursor.TabIndex]
	row := props.Tabs[cursor.TabIndex].Items[cursor.ItemIndex]
	if verb.ExecUnits == nil || row.Count < 2 {
		return st.executeSelected(world)
	}
	st.amount.Open(row.Count, nil, func(world w.World, count int) error {
		tr, err := verb.ExecUnits(world, row.Entity, count)
		if err != nil {
			return err
		}
		st.SetTransition(tr)
		return nil
	})
	return es.Transition[w.World]{Type: es.TransNone}, nil
}

// buildItemListUI は行列とフッタ右端のページ表示を返す。
func (st *ItemActionState) buildItemListUI(world w.World, props ItemActionProps, tabIndex, itemIndex, perPage int, res uiresource.UIResources) ([]uicore.Drawable, string) {
	if tabIndex >= len(props.Tabs) {
		return nil, ""
	}
	items := props.Tabs[tabIndex].Items
	cols := itemMenuColumns(styled.Num())
	rows := make([]menuframe.Row, len(items))
	for i, it := range items {
		rows[i] = itemMenuRow(world, it.Entity, it.Count, it.Weight)
	}
	return menuframe.RenderList(itemIndex, rows, cols, menuframe.ListOpts{EmptyText: query.T(world, "No matching items"), ItemsPerPage: perPage}, res)
}

// selectedEntity は現在カーソルが当たっているアイテムのエンティティを返す
func (st *ItemActionState) selectedEntity() (ecs.Entity, bool) {
	row, ok := menuloop.SelectedItem(st.screen.Props().Tabs, st.screen.Selection())
	if !ok {
		return gc.InvalidEntity, false
	}
	return row.Entity, true
}
