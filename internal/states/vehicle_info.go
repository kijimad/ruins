package states

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

const vehicleInfoMenuKey = "vehicle_info"

// VehicleInfoState は乗り物の情報をタブで見る読み取り専用画面。
type VehicleInfoState struct {
	es.BaseState[w.World]

	vehicle ecs.Entity
	screen  *menuloop.Screen[w.World, VehicleInfoProps]
}

// VehicleInfoProps は情報画面の表示 props
type VehicleInfoProps struct {
	Tabs []statsTab
}

var _ es.State[w.World] = &VehicleInfoState{}

// NewVehicleInfoState は乗り物の情報画面を作る
func NewVehicleInfoState(vehicle ecs.Entity) (es.State[w.World], error) {
	return &VehicleInfoState{vehicle: vehicle}, nil
}

// OnStart は Screen を組む。overlay は持たない読み取り専用画面
func (st *VehicleInfoState) OnStart(_ w.World) error {
	st.screen = menuloop.NewScreen[w.World, VehicleInfoProps](st, envOf)
	return nil
}

// Update はステートの更新を Screen へ委譲する
func (st *VehicleInfoState) Update(world w.World) (es.Transition[w.World], error) {
	return st.screen.Update(world)
}

// Draw はステートの描画を Screen へ委譲する
func (st *VehicleInfoState) Draw(_ w.World, screen *ebiten.Image) error {
	st.screen.Draw(screen)
	return nil
}

// DoAction は読み取り専用なので閉じる操作だけ扱う
func (st *VehicleInfoState) DoAction(_ w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case inputmapper.ActionMenuSelect:
		return es.Transition[w.World]{Type: es.TransNone}, nil
	default:
		return es.Transition[w.World]{}, fmt.Errorf("vehicleInfo: unsupported action: %s", action)
	}
}

// Fetch は表示するタブを組む。いまは基本タブだけ
func (st *VehicleInfoState) Fetch(world w.World) (VehicleInfoProps, error) {
	return VehicleInfoProps{Tabs: []statsTab{
		{Label: query.T(world, "Basic"), Items: vehicleInfoItems(world, st.vehicle)},
	}}, nil
}

// Menu はタブ構成を返す。見出し行が無いのでスキップは不要
func (st *VehicleInfoState) Menu(props VehicleInfoProps) menuloop.MenuConfig {
	itemCounts := menuloop.ItemCounts(props.Tabs)
	return menuloop.MenuConfig{Key: vehicleInfoMenuKey, TabCount: len(props.Tabs), ItemCounts: itemCounts, ItemsPerPage: menuloop.ItemsPerPageAutoHeader}
}

// ViewUI はタブ帯つきの情報表を組む
func (st *VehicleInfoState) ViewUI(world w.World, env menuloop.Env, props VehicleInfoProps, cursor menuloop.Selection) uicore.Drawable {
	res := env.Frame.UI
	labels := menuloop.TabLabels(props.Tabs)
	tabIndex := cursor.TabIndex
	if tabIndex >= len(props.Tabs) {
		tabIndex = 0
	}
	content, pager := buildStatsTableUI(world, props.Tabs[tabIndex].Items, cursor, res)
	return menuframe.TabScreen(env.Frame, query.T(world, "Vehicle info"), labels, tabIndex, content, keybind.HelpHint(env.Translate), pager)
}

// vehicleInfoItems は乗り物の基本情報を表の行に組む。死んだ乗り物には空を返す
func vehicleInfoItems(world w.World, vehicle ecs.Entity) []statusItemData {
	if !world.ECS.Alive(vehicle) {
		return nil
	}
	lo, hi := query.BodyBounds(world, vehicle)
	var rider consts.Milligram
	if player, err := query.GetPlayerEntity(world); err == nil {
		rider = query.RiderWeight(world, player)
	}
	weight := query.VehicleWeight(world, vehicle) + rider
	items := []statusItemData{
		{Label: query.T(world, "Body size"), Value: fmt.Sprintf("%dx%d", hi.X-lo.X+1, hi.Y-lo.Y+1)},
		{Label: query.T(world, "Total weight"), Value: weight.KgString()},
	}
	for _, st := range query.DriveStats(world, vehicle, rider) {
		items = append(items, statusItemData{Label: query.T(world, raw.VehicleStatName(world.Resources.RawMaster, st.Stat)), Value: fmt.Sprintf("%d/%d", st.Have, st.Need)})
	}
	if world.Components.EnergyStore.Has(vehicle) {
		items = append(items, statusItemData{Label: query.T(world, "Fuel"), Value: vehicleFuelText(world, vehicle)})
	}
	return items
}

// vehicleFuelText は乗り物にためた熱量を現在値と上限で整形する。
func vehicleFuelText(world w.World, vehicle ecs.Entity) string {
	capacity, _ := query.EnergyCapacity(world, vehicle)
	return fmt.Sprintf("%s / %d", query.VehicleFuelTotal(world, vehicle).String(), capacity)
}
