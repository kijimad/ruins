package states

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/resources"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/overlay"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// PickupMenuState は足元と周囲8タイルの品物と収納を並べる拾うメニュー。
// 品物の行は Enter で束を丸ごと、Shift+Enter で数を選んで拾い、収納の行は選ぶと探すか開く
type PickupMenuState struct {
	es.BaseState[w.World]
	amount overlay.Amount // 束から拾う個数を選ぶ窓。overlay として Screen に登録する
	screen *menuloop.Screen[PickupProps]
}

// PickupProps は拾うメニューの表示スナップショット
type PickupProps struct {
	Rows []InteractionAction
}

var _ es.State[w.World] = &PickupMenuState{}
var _ menuloop.KeyBindings = &PickupMenuState{}

// OnStart はステートが開始される際に呼ばれる
func (st *PickupMenuState) OnStart(_ w.World) error {
	st.screen = menuloop.NewScreen[PickupProps](st, &st.amount)
	return nil
}

// Update はゲームステートの更新処理を行う
func (st *PickupMenuState) Update(world w.World) (es.Transition[w.World], error) {
	return st.screen.Update(world)
}

// Draw はゲームステートの描画処理を行う
func (st *PickupMenuState) Draw(_ w.World, screen *ebiten.Image) error {
	st.screen.Draw(screen)
	return nil
}

// KeyBindings は個数を選んで拾う Shift+Enter を共通入力に足す
func (st *PickupMenuState) KeyBindings() []keybind.Binding {
	return keybind.MenuSelectAmount
}

// DoAction は Action を実行する
func (st *PickupMenuState) DoAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case inputmapper.ActionMenuSelect:
		row, ok := st.selectedRow()
		if !ok {
			return es.Transition[w.World]{Type: es.TransNone}, nil
		}
		return pickup(world, row)
	case inputmapper.ActionMenuSelectAmount:
		row, ok := st.selectedRow()
		if !ok {
			return es.Transition[w.World]{Type: es.TransNone}, nil
		}
		// 収納の行と1個だけの束は選ぶ数が無いので、Enter と同じに動く
		limit := query.GetEntityCount(world, row.Target)
		if row.Interaction != gc.InteractionItem || limit < 2 {
			return pickup(world, row)
		}
		st.amount.Open(limit, nil, func(world w.World, count int) error {
			tr, err := pickupUnits(world, row, count)
			if err != nil {
				return err
			}
			st.SetTransition(tr)
			return nil
		})
		return es.Transition[w.World]{Type: es.TransNone}, nil
	default:
		return es.Transition[w.World]{}, fmt.Errorf("pickupMenu: unsupported action: %s", action)
	}
}

// selectedRow はカーソルが当たっている行を返す
func (st *PickupMenuState) selectedRow() (InteractionAction, bool) {
	rows := st.screen.Props().Rows
	i := st.screen.Selection().ItemIndex
	if i < 0 || i >= len(rows) {
		return InteractionAction{}, false
	}
	return rows[i], true
}

// Fetch は近くの拾える物を行にする
func (st *PickupMenuState) Fetch(world w.World) (PickupProps, error) {
	return PickupProps{Rows: nearbyPickupActions(world)}, nil
}

// Menu は単一タブの一覧として構成を返す
func (st *PickupMenuState) Menu(props PickupProps) menuloop.MenuConfig {
	return menuloop.MenuConfig{Key: "pickup", TabCount: 1, ItemCounts: []int{len(props.Rows)}, ItemsPerPage: menuloop.ItemsPerPageAuto}
}

// ViewUI は行の一覧を中央パネルに uicore のツリーで組んで返す
func (st *PickupMenuState) ViewUI(world w.World, props PickupProps, cursor menuloop.Selection, res resources.UIResources) uicore.Drawable {
	rows := make([]menuframe.Row, len(props.Rows))
	for i, a := range props.Rows {
		rows[i] = menuframe.Row{Cells: styled.TextCells(a.Label)}
	}
	perPage := menuframe.ListCapacity(world, false, true)
	list, pager := menuframe.RenderList(cursor.ItemIndex, rows, styled.Cols(styled.Name()), menuframe.ListOpts{ItemsPerPage: perPage}, res)
	return menuframe.PanelScreen(world, res, "", list, keybind.HelpHint(world), pager)
}

// pickup は行を実行する。品物なら束を丸ごと拾い、収納なら探すか開く。
// 収納を探し始めたか開いたならメニューを閉じ、開く要求が拾うメニューごと開き直す。敵が近くて探せなければ一覧に残す
func pickup(world w.World, row InteractionAction) (es.Transition[w.World], error) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return es.Transition[w.World]{}, err
	}
	result, err := activity.ExecuteInteraction(player, row.Target, row.Interaction, world)
	if err != nil {
		return es.Transition[w.World]{}, err
	}
	if row.Interaction == gc.InteractionStorage {
		if result != nil && result.Success {
			return es.Transition[w.World]{Type: es.TransPop}, nil
		}
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	return afterPickup(world), nil
}

// pickupUnits は品物の行の束から count 個を拾う
func pickupUnits(world w.World, row InteractionAction, count int) (es.Transition[w.World], error) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return es.Transition[w.World]{}, err
	}
	if _, err := activity.Execute(activity.NewPickupStackActivity(world, row.Target, count), player, world); err != nil {
		return es.Transition[w.World]{}, err
	}
	return afterPickup(world), nil
}

// afterPickup は拾ったあとの拾うメニューの遷移を返す。近くに拾う物が残っていればメニューに留まり、無ければ閉じる
func afterPickup(world w.World) es.Transition[w.World] {
	if len(nearbyPickupActions(world)) == 0 {
		return es.Transition[w.World]{Type: es.TransPop}
	}
	return es.Transition[w.World]{Type: es.TransNone}
}
