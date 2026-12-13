package states

import (
	"fmt"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/overlay"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// FeedFuelMenuState は給油メニュー。持ち物の燃料をくべ先 FuelSink へくべる。
// くべても閉じず、続けて足せる。
type FeedFuelMenuState struct {
	es.BaseState[w.World]
	sink   FuelSink
	detail overlay.Detail
	screen *menuloop.Screen[w.World, FeedFuelProps]
}

// FuelSink は給油メニューのくべ先。一覧に出す燃料と選んでくべる燃料は同じ accepts で決める。
// done が真を返せば、くべた後にメニューを閉じる
type FuelSink struct {
	title   func(world w.World) string
	accepts func(world w.World, fuel ecs.Entity) bool
	gain    func(world w.World, fuel ecs.Entity) string
	feed    func(world w.World, fuel ecs.Entity) error
	done    func(world w.World) bool
}

// StoreFillSink はためる物 store を入れる先にする。熱をためる物は燃やせる物を何でも受けて熱量を足し、
// 油と電気をためる物は同じ種別の入れ物から移す。上限まで満ちたらメニューを閉じる。
// メニューを開いている間はターンが進まないので、くべるたびに store の状態を確かめ直さない
func StoreFillSink(world w.World, store ecs.Entity) FuelSink {
	heat := world.Components.EnergyStore.Get(store).Kind == rawschema.EnergyKindHeat
	return FuelSink{
		title: func(world w.World) string {
			return query.T(world, "Fill %s (%s)", query.GetEntityName(store, world), energyText(world, store))
		},
		accepts: func(world w.World, fuel ecs.Entity) bool {
			if heat {
				return fuel != store && query.IsCombustible(world, fuel)
			}
			return query.IsEnergyContainer(world, fuel) && world.Components.EnergyStore.Get(fuel).Kind == world.Components.EnergyStore.Get(store).Kind &&
				world.Components.EnergyStore.Get(fuel).Amount > 0
		},
		gain: func(world w.World, fuel ecs.Entity) string {
			if heat {
				return query.HeatContent(world, fuel).String()
			}
			return consts.Minutes(int(query.TransferableEnergy(world, fuel, store))).Turns().String()
		},
		feed: func(world w.World, fuel ecs.Entity) error {
			var filled bool
			if heat {
				filled = lifecycle.AddFuel(world, store, fuel)
			} else {
				filled = lifecycle.TransferEnergy(world, fuel, store) > 0
			}
			if !filled {
				gamelog.New(query.GetGameLog(world)).
					Markup(query.T(world, "It is already full.")).
					Log()
			}
			return nil
		},
		done: func(world w.World) bool {
			space, bounded := query.EnergySpace(world, store)
			return bounded && space <= 0
		},
	}
}

// StoreDrainSink は油か電気をためる物 store から抜いて入れる、同じ種別の空きのある入れ物を並べる。
// store が尽きるか、抜く先が無くなったらメニューを閉じる
func StoreDrainSink(_ w.World, store ecs.Entity) FuelSink {
	var sink FuelSink
	sink = FuelSink{
		title: func(world w.World) string {
			return query.T(world, "Drain %s", query.GetEntityName(store, world))
		},
		accepts: func(world w.World, container ecs.Entity) bool {
			return query.IsEnergyContainer(world, container) && query.TransferableEnergy(world, store, container) > 0
		},
		gain: func(world w.World, container ecs.Entity) string {
			return consts.Minutes(int(query.TransferableEnergy(world, store, container))).Turns().String()
		},
		feed: func(world w.World, container ecs.Entity) error {
			if lifecycle.TransferEnergy(world, store, container) <= 0 {
				return nil
			}
			gamelog.New(query.GetGameLog(world)).
				Markup(query.T(world, "Drained %s into %s.",
					gamelog.Tag("item", query.GetEntityName(store, world)),
					gamelog.Tag("item", query.GetEntityName(container, world)))).
				Log()
			return nil
		},
		done: func(world w.World) bool {
			return world.Components.EnergyStore.Get(store).Amount <= 0 || !carriesAccepted(world, sink)
		},
	}
	return sink
}

// energyText はためた量を、上限があれば上限と並べて整形する
func energyText(world w.World, store ecs.Entity) string {
	amount := world.Components.EnergyStore.Get(store).Amount
	if capacity, ok := query.EnergyCapacity(world, store); ok {
		return fmt.Sprintf("%d/%d", amount, capacity)
	}
	return strconv.Itoa(int(amount))
}

var _ es.State[w.World] = &FeedFuelMenuState{}
var _ menuloop.KeyBindings = &FeedFuelMenuState{}

// FeedFuelProps は給油メニューの表示 props
type FeedFuelProps struct {
	Title string
	Rows  []feedFuelRow
}

// feedFuelRow は給油一覧の1行。燃料スタックの代表と個数、1つくべると増える量の表示を持つ
type feedFuelRow struct {
	Entity ecs.Entity
	Count  int
	Gain   string
}

// OnStart はステートが開始される際に呼ばれる
func (st *FeedFuelMenuState) OnStart(_ w.World) error {
	st.detail = overlay.NewEntityDetail(st.selectedEntity)
	st.screen = menuloop.NewScreen[w.World, FeedFuelProps](st, envOf, &st.detail)
	return nil
}

// Update はゲームステートの更新処理を行う
func (st *FeedFuelMenuState) Update(world w.World) (es.Transition[w.World], error) {
	return st.screen.Update(world)
}

// Draw はゲームステートの描画処理を行う
func (st *FeedFuelMenuState) Draw(_ w.World, screen *ebiten.Image) error {
	st.screen.Draw(screen)
	return nil
}

// KeyBindings は x の詳細表示を共通入力に足す
func (st *FeedFuelMenuState) KeyBindings() []keybind.Binding {
	return detailOpenBindings
}

// DoAction はActionを実行する。選択で1つくべてメニューに留まり、続けて足せる
func (st *FeedFuelMenuState) DoAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case ActionOpenItemDetail:
		st.detail.Open(world)
	case inputmapper.ActionMenuSelect:
		// 走査時の代表は消費されるので、次フレームの Fetch が新しい代表で一覧を組み直す
		if entity, ok := st.selectedEntity(); ok && world.ECS.Alive(entity) && st.sink.accepts(world, entity) {
			if err := st.sink.feed(world, entity); err != nil {
				return es.Transition[w.World]{}, err
			}
			if st.sink.done != nil && st.sink.done(world) {
				return es.Transition[w.World]{Type: es.TransPop}, nil
			}
		}
	default:
		return es.Transition[w.World]{}, fmt.Errorf("feedFuelMenu: unsupported action: %s", action)
	}
	return es.Transition[w.World]{Type: es.TransNone}, nil
}

// Fetch は世界から表示 props を構築する
func (st *FeedFuelMenuState) Fetch(world w.World) (FeedFuelProps, error) {
	title := st.sink.title(world)
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return FeedFuelProps{Title: title}, err
	}
	var rows []feedFuelRow
	for _, stack := range query.BackpackStacks(world, player) {
		if !st.sink.accepts(world, stack.Rep) {
			continue
		}
		rows = append(rows, feedFuelRow{
			Entity: stack.Rep,
			Count:  stack.Count,
			Gain:   st.sink.gain(world, stack.Rep),
		})
	}
	return FeedFuelProps{Title: title, Rows: rows}, nil
}

// Menu は単一リストの構成を返す
func (st *FeedFuelMenuState) Menu(props FeedFuelProps) menuloop.MenuConfig {
	return menuloop.MenuConfig{Key: "feedfuel", TabCount: 1, ItemCounts: []int{len(props.Rows)}, ItemsPerPage: menuloop.ItemsPerPageAuto}
}

// ViewUI は燃料一覧を収納やインベントリと同じ item-row 形式で組む。
// アイコン・名前の共通先頭に、右寄せの増える量の列を足す
func (st *FeedFuelMenuState) ViewUI(world w.World, env menuloop.Env, props FeedFuelProps, cursor menuloop.Selection) uicore.Drawable {
	res := env.Frame.UI
	cols := itemMenuColumns(styled.Num())
	rows := make([]menuframe.Row, len(props.Rows))
	for i, r := range props.Rows {
		rows[i] = itemMenuRow(world, r.Entity, r.Count, r.Gain)
	}
	perPage := menuframe.ListCapacity(env.Frame, false, true)
	list, pager := menuframe.RenderList(cursor.ItemIndex, rows, cols, menuframe.ListOpts{EmptyText: query.T(world, "No fuel to add"), ItemsPerPage: perPage}, res)
	return menuframe.PanelScreen(env.Frame, props.Title, list, keybind.HelpHint(env.Translate), pager)
}

// selectedEntity は現在カーソルが当たっている燃料の代表エンティティを返す
func (st *FeedFuelMenuState) selectedEntity() (ecs.Entity, bool) {
	props := st.screen.Props()
	cursor := st.screen.Selection()
	if cursor.ItemIndex < 0 || cursor.ItemIndex >= len(props.Rows) {
		return ecs.Entity{}, false
	}
	return props.Rows[cursor.ItemIndex].Entity, true
}
