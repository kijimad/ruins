package states

import (
	"fmt"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/menuloop"
	gs "github.com/kijimaD/ruins/internal/systems"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/overlay"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	"github.com/kijimaD/ruins/internal/widgets/uiresource"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// tabID は収納メニューのタブ識別子
type tabID string

// 収納メニューのタブID。タブ定義・転送処理で参照する。定義型にして任意文字列の混入を防ぐ
const (
	tabIDRetrieve tabID = "retrieve"
	tabIDStore    tabID = "store"
)

// StorageMenuState は収納メニューのゲームステート
type StorageMenuState struct {
	es.BaseState[w.World]
	storageEntity ecs.Entity
	detail        overlay.Detail // 詳細モーダル。overlay として Screen に登録する
	amount        overlay.Amount // 束から出し入れする個数を選ぶ窓。overlay として Screen に登録する
	screen        *menuloop.Screen[w.World, StorageProps]
}

// State interface ================

var _ es.State[w.World] = &StorageMenuState{}
var _ menuloop.KeyBindings = &StorageMenuState{}

// OnStart はステートが開始される際に呼ばれる
func (st *StorageMenuState) OnStart(_ w.World) error {
	st.detail = overlay.NewEntityDetail(st.selectedEntity)
	st.screen = menuloop.NewScreen[w.World, StorageProps](st, envOf, &st.detail, &st.amount)
	return nil
}

// Update はゲームステートの更新処理を行う
func (st *StorageMenuState) Update(world w.World) (es.Transition[w.World], error) {
	// 収納の出し入れで所持品が変わると WeightDirty が立つ。再計算を回して総重量表示を更新する
	if err := runUpdaters(world, &gs.WeightDirtySystem{}); err != nil {
		return es.Transition[w.World]{}, err
	}
	return st.screen.Update(world)
}

// Draw はゲームステートの描画処理を行う
func (st *StorageMenuState) Draw(_ w.World, screen *ebiten.Image) error {
	st.screen.Draw(screen)
	return nil
}

// KeyBindings は x の詳細表示と、個数を選んで出し入れする Shift+Enter を共通入力に足す
func (st *StorageMenuState) KeyBindings() []keybind.Binding {
	return slices.Concat(detailOpenBindings, keybind.MenuSelectAmount)
}

// DoAction はActionを実行する
func (st *StorageMenuState) DoAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case ActionOpenItemDetail:
		st.detail.Open(world)
	case inputmapper.ActionMenuSelect:
		if err := st.executeTransfer(world); err != nil {
			return es.Transition[w.World]{}, err
		}
	case inputmapper.ActionMenuSelectAmount:
		if err := st.executeTransferUnits(world); err != nil {
			return es.Transition[w.World]{}, err
		}
	default:
		return es.Transition[w.World]{}, fmt.Errorf("storageMenu: unsupported action: %s", action)
	}
	return es.Transition[w.World]{Type: es.TransNone}, nil
}

// ================
// Props
// ================

// StorageProps は画面の表示 props。menuloop.Screen の型引数として渡す
type StorageProps struct {
	Tabs []storageTabData
}

type storageTabData struct {
	ID    tabID
	Label string
	Items []itemRowData
}

// Fetch は世界から表示 props を構築する。menuloop.Model の Model 部にあたる。
// 収納メニューはプレイヤーの操作でしか開かないので、プレイヤー不在は不変条件違反として返す
func (st *StorageMenuState) Fetch(world w.World) (StorageProps, error) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return StorageProps{}, err
	}
	return StorageProps{
		Tabs: []storageTabData{
			{ID: tabIDRetrieve, Label: query.T(world, "Retrieve"), Items: st.toStorageItemData(world, query.StorageStacks(world, st.storageEntity))},
			{ID: tabIDStore, Label: query.T(world, "Store"), Items: st.toStorageItemData(world, query.BackpackStacks(world, player))},
		},
	}, nil
}

// Menu は一覧の構成を返す。menuloop.Model の Menu 部にあたる
func (st *StorageMenuState) Menu(props StorageProps) menuloop.MenuConfig {
	itemCounts := make([]int, len(props.Tabs))
	for i, tab := range props.Tabs {
		itemCounts[i] = len(tab.Items)
	}
	return menuloop.MenuConfig{Key: "storage", TabCount: len(props.Tabs), ItemCounts: itemCounts, ItemsPerPage: menuloop.ItemsPerPageAuto}
}

func (st *StorageMenuState) toStorageItemData(world w.World, stacks []query.Stack) []itemRowData {
	// 1スタック1行。重量は束の総量、個数は束の大きさを出す
	items := make([]itemRowData, len(stacks))
	for i, stack := range stacks {
		rep := stack.Rep
		total := query.GetEntityWeight(world, rep) * consts.Milligram(stack.Count)
		items[i] = itemRowData{
			Entity: rep,
			Name:   query.GetEntityName(rep, world),
			Weight: total.KgString(),
			Count:  stack.Count,
		}
	}
	return items
}

// ================
// アクション実行
// ================

// selectedRow は現在カーソルが当たっているタブと行を返す
func (st *StorageMenuState) selectedRow() (tabID, itemRowData, bool) {
	props := st.screen.Props()
	cursor := st.screen.Selection()
	if cursor.TabIndex >= len(props.Tabs) {
		return "", itemRowData{}, false
	}
	tab := props.Tabs[cursor.TabIndex]
	if cursor.ItemIndex >= len(tab.Items) {
		return "", itemRowData{}, false
	}
	return tab.ID, tab.Items[cursor.ItemIndex], true
}

// executeTransfer は選択中の束を丸ごと出し入れする。入れる側は束が丸ごと入らなければ何もしない
func (st *StorageMenuState) executeTransfer(world w.World) error {
	id, row, ok := st.selectedRow()
	if !ok {
		return nil
	}
	if id == tabIDStore {
		if fits := query.StorableCount(world, st.storageEntity, query.StackMembers(world, row.Entity)); fits < row.Count {
			logStoreShortfall(world, fits)
			return nil
		}
	}
	return st.transfer(world, id, row.Entity, row.Count)
}

// logStoreShortfall は束が収納に入りきらないことをログに出す。fits は入る個数で、0なら1個も入らないと出す
func logStoreShortfall(world w.World, fits int) {
	msg := query.T(world, "Not all of it fits in the storage.")
	if fits < 1 {
		msg = query.T(world, "There is no room in the storage.")
	}
	gamelog.New(query.GetGameLog(world)).Markup(msg).Log()
}

// executeTransferUnits は選択中の束から出し入れする個数を選ぶ窓を開く。入れる側の上限は収納に入りきる数にする。
// 1個しか動かせないときは選ぶものが無いので、そのまま動かす
func (st *StorageMenuState) executeTransferUnits(world w.World) error {
	id, row, ok := st.selectedRow()
	if !ok {
		return nil
	}
	limit := row.Count
	if id == tabIDStore {
		limit = query.StorableCount(world, st.storageEntity, query.StackMembers(world, row.Entity))
		if limit < 1 {
			logStoreShortfall(world, limit)
			return nil
		}
	}
	if limit == 1 {
		return st.transfer(world, id, row.Entity, 1)
	}
	st.amount.Open(limit, nil, func(world w.World, count int) error {
		return st.transfer(world, id, row.Entity, count)
	})
	return nil
}

// transfer は rep の束から count 個を、取り出すタブならバックパックへ、入れるタブなら収納へ移す。容量判定は呼び出し側が済ませる
func (st *StorageMenuState) transfer(world w.World, id tabID, rep ecs.Entity, count int) error {
	switch id {
	case tabIDRetrieve:
		playerEntity, err := query.GetPlayerEntity(world)
		if err != nil {
			return err
		}
		if _, err := lifecycle.MoveUnitsToBackpack(world, rep, count, playerEntity); err != nil {
			return err
		}
	case tabIDStore:
		if _, err := lifecycle.MoveUnitsToStorage(world, rep, count, st.storageEntity); err != nil {
			return err
		}
	}
	return nil
}

// ================
// View
// ================

// ViewUI はカテゴリタブとアイコン付きアイテム一覧を組む。
// 詳細モーダルは ScreenRenderer として Screen が本体の上へ重ねる。
func (st *StorageMenuState) ViewUI(world w.World, env menuloop.Env, props StorageProps, cursor menuloop.Selection) uicore.Drawable {
	res := env.Frame.UI
	labels := make([]string, len(props.Tabs))
	for i, tab := range props.Tabs {
		labels[i] = tab.Label
	}
	content, pager := st.buildActiveListUI(world, props, cursor.TabIndex, cursor.ItemIndex, cursor.PageSize, res)
	return menuframe.TabScreen(env.Frame, "", labels, cursor.TabIndex, content, keybind.HelpHint(query.Translator(world)), pager)
}

// buildActiveListUI は行列とフッタ右端のページ表示を返す。
func (st *StorageMenuState) buildActiveListUI(world w.World, props StorageProps, tabIndex, itemIndex, perPage int, res uiresource.UIResources) ([]uicore.Drawable, string) {
	if tabIndex >= len(props.Tabs) {
		return nil, ""
	}
	currentTab := props.Tabs[tabIndex]
	cols := itemMenuColumns(styled.Num())
	rows := make([]menuframe.Row, len(currentTab.Items))
	for i, it := range currentTab.Items {
		rows[i] = itemMenuRow(world, it.Entity, it.Count, it.Weight)
	}
	return menuframe.RenderList(itemIndex, rows, cols, menuframe.ListOpts{EmptyText: query.T(world, "No items"), ItemsPerPage: perPage}, res)
}

// selectedEntity は現在カーソルが当たっているアイテムのエンティティを返す
func (st *StorageMenuState) selectedEntity() (ecs.Entity, bool) {
	props := st.screen.Props()
	cursor := st.screen.Selection()
	if cursor.TabIndex >= len(props.Tabs) {
		return ecs.Entity{}, false
	}
	items := props.Tabs[cursor.TabIndex].Items
	if cursor.ItemIndex >= len(items) {
		return ecs.Entity{}, false
	}
	return items[cursor.ItemIndex].Entity, true
}
