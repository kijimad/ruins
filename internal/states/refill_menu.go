package states

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/overlay"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// RefillMenuState は補充メニュー。満たすタブと抜くタブに、手が届くためる物を並べ、選ぶと燃料を選ぶ給油メニューを開く
type RefillMenuState struct {
	es.BaseState[w.World]
	detail overlay.Detail
	screen *menuloop.Screen[w.World, RefillProps]
}

var _ es.State[w.World] = &RefillMenuState{}
var _ menuloop.KeyBindings = &RefillMenuState{}

// NewRefillMenuState は補充メニューを作る
func NewRefillMenuState() (es.State[w.World], error) {
	return &RefillMenuState{}, nil
}

// RefillProps は補充メニューの表示 props
type RefillProps struct {
	Tabs []refillTab
}

// refillTab は補充メニューの1タブの表示。props は前の値と DeepEqual で比べて描き直すかを決めるので、値だけを持つ
type refillTab struct {
	Label string
	Rows  []refillRow
}

// refillTabSpec は補充メニューの1タブの振る舞い。タブの番号で引く
type refillTabSpec struct {
	// label はタブの見出しを返す
	label func(world w.World) string
	// lists はその物をこのタブに並べるかを返す。並べても移せない物は、選べない行として出す
	lists func(world w.World, store ecs.Entity) bool
	// sinkOf は物を選んだときに開く給油メニューのくべ先を作る
	sinkOf func(world w.World, store ecs.Entity) FuelSink
	// movable はその物の側で移せる量があるかを返す
	movable func(world w.World, store ecs.Entity) bool
}

var refillTabSpecs = []refillTabSpec{
	{
		label:  func(world w.World) string { return query.T(world, "Fill") },
		lists:  func(w.World, ecs.Entity) bool { return true },
		sinkOf: StoreFillSink,
		movable: func(world w.World, store ecs.Entity) bool {
			space, bounded := query.EnergySpace(world, store)
			return !bounded || space > 0
		},
	},
	{
		label: func(world w.World) string { return query.T(world, "Drain") },
		// 熱は抜けないので、熱をためる物は並べない
		lists: func(world w.World, store ecs.Entity) bool {
			return world.Components.EnergyStore.Get(store).Kind != rawschema.EnergyKindHeat
		},
		sinkOf: StoreDrainSink,
		movable: func(world w.World, store ecs.Entity) bool {
			return world.Components.EnergyStore.Get(store).Amount > 0
		},
	},
}

// refillRow は補充メニューの1行。選べない行は無効の色で描き、カーソルを止めない
type refillRow struct {
	Entity   ecs.Entity
	Disabled bool
}

// OnStart はステートが開始される際に呼ばれる
func (st *RefillMenuState) OnStart(_ w.World) error {
	st.detail = overlay.NewEntityDetail(st.selectedEntity)
	st.screen = menuloop.NewScreen[w.World, RefillProps](st, envOf, &st.detail)
	return nil
}

// Update はゲームステートの更新処理を行う
func (st *RefillMenuState) Update(world w.World) (es.Transition[w.World], error) {
	return st.screen.Update(world)
}

// Draw はゲームステートの描画処理を行う
func (st *RefillMenuState) Draw(_ w.World, screen *ebiten.Image) error {
	st.screen.Draw(screen)
	return nil
}

// KeyBindings は x の詳細表示を共通入力に足す
func (st *RefillMenuState) KeyBindings() []keybind.Binding {
	return detailOpenBindings
}

// DoAction はActionを実行する。選んだ灯りのくべ先で給油メニューを開く
func (st *RefillMenuState) DoAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case ActionOpenItemDetail:
		st.detail.Open(world)
	case inputmapper.ActionMenuSelect:
		tabIndex, row, ok := st.selected()
		if !ok || row.Disabled {
			return es.Transition[w.World]{Type: es.TransNone}, nil
		}
		sink := refillTabSpecs[tabIndex].sinkOf(world, row.Entity)
		return es.Transition[w.World]{Type: es.TransPush, NewStateFuncs: []es.StateFactory[w.World]{func() (es.State[w.World], error) {
			return NewFeedFuelMenuState(sink)
		}}}, nil
	default:
		return es.Transition[w.World]{}, fmt.Errorf("refillMenu: unsupported action: %s", action)
	}
	return es.Transition[w.World]{Type: es.TransNone}, nil
}

// Fetch は世界から表示 props を構築する
func (st *RefillMenuState) Fetch(world w.World) (RefillProps, error) {
	stores := refillTargets(world)
	tabs := make([]refillTab, len(refillTabSpecs))
	for i, spec := range refillTabSpecs {
		tabs[i].Label = spec.label(world)
		for _, store := range stores {
			if !spec.lists(world, store) {
				continue
			}
			tabs[i].Rows = append(tabs[i].Rows, refillRow{Entity: store, Disabled: !spec.selectable(world, store)})
		}
	}
	return RefillProps{Tabs: tabs}, nil
}

// selectable は store をこのタブで選べるかを返す。store の側で移せる量があり、持ち物に sinkOf が受ける物があるとき選べる
func (spec refillTabSpec) selectable(world w.World, store ecs.Entity) bool {
	return spec.movable(world, store) && carriesAccepted(world, spec.sinkOf(world, store))
}

// Menu はタブごとの一覧の構成を返す。選べない行はカーソルを飛ばす
func (st *RefillMenuState) Menu(props RefillProps) menuloop.MenuConfig {
	counts := make([]int, len(props.Tabs))
	skips := make([][]bool, len(props.Tabs))
	for i, tab := range props.Tabs {
		counts[i] = len(tab.Rows)
		skips[i] = make([]bool, len(tab.Rows))
		for j, row := range tab.Rows {
			skips[i][j] = row.Disabled
		}
	}
	return menuloop.MenuConfig{Key: "refill", TabCount: len(props.Tabs), ItemCounts: counts, ItemsPerPage: menuloop.ItemsPerPageAuto, Skips: skips}
}

// ViewUI はタブと、アイコンとゲージ付きの灯りの一覧を組む
func (st *RefillMenuState) ViewUI(world w.World, env menuloop.Env, props RefillProps, cursor menuloop.Selection) uicore.Drawable {
	res := env.Frame.UI
	labels := make([]string, len(props.Tabs))
	for i, tab := range props.Tabs {
		labels[i] = tab.Label
	}
	var content []uicore.Drawable
	var pager string
	if cursor.TabIndex < len(props.Tabs) {
		tab := props.Tabs[cursor.TabIndex]
		rows := make([]menuframe.Row, len(tab.Rows))
		for i, r := range tab.Rows {
			rows[i] = itemMenuRow(world, r.Entity, 1)
			rows[i].Disabled = r.Disabled
		}
		content, pager = menuframe.RenderList(cursor.ItemIndex, rows, itemMenuColumns(), menuframe.ListOpts{EmptyText: query.T(world, "Nothing to refill"), ItemsPerPage: cursor.PageSize}, res)
	}
	return menuframe.TabScreen(env.Frame, "", labels, cursor.TabIndex, content, keybind.HelpHint(env.Translate), pager)
}

// selected は現在カーソルが当たっているタブの番号と行を返す
func (st *RefillMenuState) selected() (int, refillRow, bool) {
	props := st.screen.Props()
	cursor := st.screen.Selection()
	if cursor.TabIndex >= len(props.Tabs) {
		return 0, refillRow{}, false
	}
	rows := props.Tabs[cursor.TabIndex].Rows
	if cursor.ItemIndex < 0 || cursor.ItemIndex >= len(rows) {
		return 0, refillRow{}, false
	}
	return cursor.TabIndex, rows[cursor.ItemIndex], true
}

// selectedEntity は現在カーソルが当たっている灯りを返す
func (st *RefillMenuState) selectedEntity() (ecs.Entity, bool) {
	_, row, ok := st.selected()
	return row.Entity, ok
}

// carriesAccepted はプレイヤーの持ち物に sink が受ける物があるかを返す
func carriesAccepted(world w.World, sink FuelSink) bool {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return false
	}
	for _, stack := range query.BackpackStacks(world, player) {
		if sink.accepts(world, stack.Rep) {
			return true
		}
	}
	return false
}

// refillTargetKey は持っているかとマスと束のキーの組。同じ所にある同じ物の行を1つにまとめる
type refillTargetKey struct {
	carried bool
	coord   consts.Coord[consts.Tile]
	stack   query.StackKey
}

// refillTargets はプレイヤーの手が届くためる物のうち、入れ物でない物を満タンの物も含めて返す。
// 持っている灯り、足元か隣に置いてある炉や灯り、キューブが並ぶ。運転している間に使えない物は並べない。
// 同じ所にある同じ物は、先に見つけた1つだけを並べる
func refillTargets(world w.World) []ecs.Entity {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return nil
	}
	seen := map[refillTargetKey]bool{}
	var targets []ecs.Entity
	q := query.ActiveFilter1[gc.EnergyStore](world).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		e := q.Entity()
		if query.IsEnergyContainer(world, e) || !query.InReach(world, player, e) || query.BlockedWhileDriving(world, e) {
			continue
		}
		if stack, ok := query.StackKeyOf(world, e); ok {
			key := refillTargetKey{carried: query.CarriedBy(world, e, player), stack: stack}
			if world.Components.GridElement.Has(e) {
				key.coord = world.Components.GridElement.Get(e).Coord
			}
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		targets = append(targets, e)
	}
	return query.SortEntities(world, targets)
}
