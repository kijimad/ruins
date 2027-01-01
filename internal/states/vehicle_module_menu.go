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
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/overlay"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// VehicleModuleMenuState は乗り物のモジュールスロット一覧。装備画面のスロット一覧と同型で、
// 装着中のモジュールと空きスロットを consts.VehicleModuleSlots 個並べる。スロットを選ぶと候補選択へ進む。
type VehicleModuleMenuState struct {
	es.BaseState[w.World]

	vehicle ecs.Entity
	screen  *menuloop.Screen[w.World, VehicleModuleMenuProps]
}

var _ es.State[w.World] = &VehicleModuleMenuState{}

// VehicleModuleMenuProps はスロット一覧の表示 props
type VehicleModuleMenuProps struct {
	Slots []ecs.Entity // 長さ consts.VehicleModuleSlots。各スロットの装着モジュール。空きは gc.InvalidEntity
}

// NewVehicleModuleMenuState は乗り物のモジュールスロット一覧を開くファクトリを返す
func NewVehicleModuleMenuState(vehicle ecs.Entity) (es.State[w.World], error) {
	return &VehicleModuleMenuState{vehicle: vehicle}, nil
}

// OnStart はステートが開始される際に呼ばれる
func (st *VehicleModuleMenuState) OnStart(_ w.World) error {
	st.screen = menuloop.NewScreen[w.World, VehicleModuleMenuProps](st, envOf)
	return nil
}

// Update はゲームステートの更新処理を行う
func (st *VehicleModuleMenuState) Update(world w.World) (es.Transition[w.World], error) {
	return st.screen.Update(world)
}

// Draw はゲームステートの描画処理を行う
func (st *VehicleModuleMenuState) Draw(_ w.World, screen *ebiten.Image) error {
	st.screen.Draw(screen)
	return nil
}

// Fetch は世界から表示 props を構築する。装着モジュールを保存スロット番号どおりに並べる
func (st *VehicleModuleMenuState) Fetch(world w.World) (VehicleModuleMenuProps, error) {
	slots := make([]ecs.Entity, consts.VehicleModuleSlots)
	for i := range slots {
		slots[i] = gc.InvalidEntity
	}
	for _, m := range query.GetVehicleModules(world, st.vehicle) {
		s := world.Components.LocationInstalled.Get(m).Slot
		// 範囲外・スロット重複は握りつぶさず error で返して早期に検知する。片方を黙って捨てると不整合を隠す
		if s < 0 || s >= consts.VehicleModuleSlots {
			return VehicleModuleMenuProps{}, fmt.Errorf("vehicle module: slot %d out of range [0,%d)", s, consts.VehicleModuleSlots)
		}
		if slots[s] != gc.InvalidEntity {
			return VehicleModuleMenuProps{}, fmt.Errorf("vehicle module: duplicate slot %d", s)
		}
		slots[s] = m
	}
	return VehicleModuleMenuProps{Slots: slots}, nil
}

// Menu はスロット数ぶんの単一リストを返す。装着中と空きを合わせて常に上限ぶん並べる
func (st *VehicleModuleMenuState) Menu(_ VehicleModuleMenuProps) menuloop.MenuConfig {
	return menuloop.MenuConfig{Key: "vehicle_module", TabCount: 1, ItemCounts: []int{consts.VehicleModuleSlots}, ItemsPerPage: menuloop.ItemsPerPageAuto}
}

// ViewUI はスロット一覧を中央パネルへ組む
func (st *VehicleModuleMenuState) ViewUI(world w.World, env menuloop.Env, props VehicleModuleMenuProps, cursor menuloop.Selection) uicore.Drawable {
	res := env.Frame.UI
	// スロット名を左、アイコンとアイテム名を右へ寄せる。間の伸縮スペーサで両者を離す
	cols := styled.Cols(styled.Fit(), styled.Name(), styled.Icon(), styled.Fit())
	rows := make([]menuframe.Row, consts.VehicleModuleSlots)
	for i := range rows {
		label := query.T(world, "Slot %d", i+1)
		var icon *ebiten.Image
		name := query.T(world, "(empty)")
		if props.Slots[i] != gc.InvalidEntity {
			icon = menuIcon(world, props.Slots[i])
			name = query.GetEntityName(props.Slots[i], world)
		}
		rows[i] = menuframe.Row{Cells: []styled.Cell{styled.TextCell(label), styled.TextCell(""), styled.IconCell(icon), styled.TextCell(name)}}
	}
	list, pager := menuframe.RenderList(cursor.ItemIndex, rows, cols, menuframe.ListOpts{}, res)
	return menuframe.PanelScreen(env.Frame, query.T(world, "Module"), list, keybind.HelpHint(env.Translate), pager)
}

// DoAction はActionを実行する。スロットを選ぶと候補選択へ進む
func (st *VehicleModuleMenuState) DoAction(_ w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case inputmapper.ActionMenuSelect:
		// menuloop が ItemCounts=VehicleModuleSlots でカーソルを範囲内に保つので slots[idx] は安全
		slots := st.screen.Props().Slots
		idx := st.screen.Selection().ItemIndex
		var current *ecs.Entity
		if slots[idx] != gc.InvalidEntity {
			m := slots[idx]
			current = &m
		}
		return es.Transition[w.World]{
			Type:          es.TransPush,
			NewStateFuncs: []es.StateFactory[w.World]{newVehicleModuleSelectState(st.vehicle, idx, current)},
		}, nil
	default:
		return es.Transition[w.World]{}, fmt.Errorf("vehicleModuleMenu: unsupported action: %s", action)
	}
}

// VehicleModuleSelectState はスロット1つのモジュールを選ぶメニュー。装備の EquipSelectState と同型で、
// 装着済みなら先頭に「外す」が並ぶ。x で装着中と候補の詳細を見比べる。
type VehicleModuleSelectState struct {
	es.BaseState[w.World]

	vehicle   ecs.Entity
	slot      int         // 編集対象のスロット番号
	installed *ecs.Entity // このスロットの装着中モジュール。空きなら nil
	detail    overlay.Detail
	screen    *menuloop.Screen[w.World, VehicleModuleSelectProps]
}

var _ es.State[w.World] = &VehicleModuleSelectState{}
var _ menuloop.KeyBindings = &VehicleModuleSelectState{}

// VehicleModuleSelectProps はモジュール選択の表示 props
type VehicleModuleSelectProps struct {
	Candidates []ecs.Entity // 装着できるモジュール。乗り物の収納とバックパックから集める
	Installed  *ecs.Entity
}

// newVehicleModuleSelectState はスロットに対するモジュール選択を開くファクトリを返す
func newVehicleModuleSelectState(vehicle ecs.Entity, slot int, installed *ecs.Entity) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return &VehicleModuleSelectState{vehicle: vehicle, slot: slot, installed: installed}, nil
	}
}

// OnStart はステートが開始される際に呼ばれる
func (st *VehicleModuleSelectState) OnStart(_ w.World) error {
	st.detail = overlay.NewComparison(st.compareContents)
	st.screen = menuloop.NewScreen[w.World, VehicleModuleSelectProps](st, envOf, &st.detail)
	return nil
}

// Update はゲームステートの更新処理を行う
func (st *VehicleModuleSelectState) Update(world w.World) (es.Transition[w.World], error) {
	return st.screen.Update(world)
}

// Draw はゲームステートの描画処理を行う
func (st *VehicleModuleSelectState) Draw(_ w.World, screen *ebiten.Image) error {
	st.screen.Draw(screen)
	return nil
}

// KeyBindings は x の詳細表示を共通入力に足す
func (st *VehicleModuleSelectState) KeyBindings() []keybind.Binding {
	return detailOpenBindings
}

// Fetch は世界から表示 props を構築する。候補はプレイヤーのバックパックから集める。
// プレイヤー不在は握りつぶさず error で返して早期に検知する。
func (st *VehicleModuleSelectState) Fetch(world w.World) (VehicleModuleSelectProps, error) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return VehicleModuleSelectProps{}, fmt.Errorf("vehicle module select: %w", err)
	}
	return VehicleModuleSelectProps{Candidates: query.BackpackVehicleModules(world, player), Installed: st.installed}, nil
}

// Menu は単一リストの構成を返す。装着済みなら先頭の「外す」ぶんを1つ足す
func (st *VehicleModuleSelectState) Menu(props VehicleModuleSelectProps) menuloop.MenuConfig {
	return menuloop.MenuConfig{Key: "vehicle_module_select", TabCount: 1, ItemCounts: []int{vehicleModuleChoiceCount(props)}, ItemsPerPage: menuloop.ItemsPerPageAuto}
}

// ViewUI は候補一覧を中央パネルへ組む。装着済みなら先頭に「外す」が並ぶ
func (st *VehicleModuleSelectState) ViewUI(world w.World, env menuloop.Env, props VehicleModuleSelectProps, cursor menuloop.Selection) uicore.Drawable {
	res := env.Frame.UI
	var rows []menuframe.Row
	if props.Installed != nil {
		rows = append(rows, menuframe.Row{Cells: []styled.Cell{styled.IconCell(nil), styled.TextCell(query.T(world, "Remove"))}})
	}
	for _, entity := range props.Candidates {
		rows = append(rows, menuframe.Row{Cells: []styled.Cell{itemIconCell(world, entity), styled.TextCell(query.GetEntityName(entity, world))}})
	}
	list, pager := menuframe.RenderList(cursor.ItemIndex, rows, styled.Cols(styled.Icon(), styled.Name()),
		menuframe.ListOpts{EmptyText: query.T(world, "No modules to install"), ItemsPerPage: cursor.PageSize}, res)
	return menuframe.PanelScreen(env.Frame, query.T(world, "Choose module"), list, keybind.HelpHint(env.Translate), pager)
}

// DoAction はActionを実行する。選択で装着または外して閉じる
func (st *VehicleModuleSelectState) DoAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case ActionOpenItemDetail:
		st.detail.Open(world)
		return es.Transition[w.World]{Type: es.TransNone}, nil
	case inputmapper.ActionMenuSelect:
		if choice, ok := st.selection(); ok {
			if err := applyVehicleModuleChoice(world, st.vehicle, st.slot, choice, st.installed); err != nil {
				return es.Transition[w.World]{}, err
			}
		}
		return es.Transition[w.World]{Type: es.TransPop}, nil
	default:
		return es.Transition[w.World]{}, fmt.Errorf("vehicleModuleSelect: unsupported action: %s", action)
	}
}

// selection は現在カーソルが指す選択を返す
func (st *VehicleModuleSelectState) selection() (vehicleModuleChoice, bool) {
	return vehicleModuleChoiceAt(st.screen.Props(), st.screen.Selection().ItemIndex)
}

// compareContents は詳細に出す内容を返す。装着中と候補を2枚、空きスロットの候補なら候補1枚、
// 「外す」なら外す対象1枚を返す。並びは左が装着中、右が候補
func (st *VehicleModuleSelectState) compareContents(world w.World) ([]overlay.DetailContent, bool) {
	choice, ok := st.selection()
	if !ok {
		return nil, false
	}
	if choice.remove {
		return []overlay.DetailContent{overlay.EntityDetailContent(world, *st.installed)}, true
	}
	candidate := overlay.EntityDetailContent(world, choice.entity)
	if st.installed == nil {
		return []overlay.DetailContent{candidate}, true
	}
	return []overlay.DetailContent{overlay.EntityDetailContent(world, *st.installed), candidate}, true
}

// vehicleModuleChoice はカーソルが指すモジュール選択。remove なら「外す」、そうでなければ entity が候補
type vehicleModuleChoice struct {
	remove bool
	entity ecs.Entity
}

// vehicleModuleChoiceAt は候補一覧の index を選択へ写す。装着済みなら先頭が「外す」で、候補は1つ後ろへ詰まる
func vehicleModuleChoiceAt(props VehicleModuleSelectProps, index int) (vehicleModuleChoice, bool) {
	if props.Installed != nil {
		if index == 0 {
			return vehicleModuleChoice{remove: true}, true
		}
		index--
	}
	if index < 0 || index >= len(props.Candidates) {
		return vehicleModuleChoice{}, false
	}
	return vehicleModuleChoice{entity: props.Candidates[index]}, true
}

// vehicleModuleChoiceCount は選択できる項目数を返す。装着済みなら先頭の「外す」を1つ足す
func vehicleModuleChoiceCount(props VehicleModuleSelectProps) int {
	if props.Installed != nil {
		return len(props.Candidates) + 1
	}
	return len(props.Candidates)
}

// applyVehicleModuleChoice は選択を指定スロットへ実行する。「外す」なら装着中をプレイヤーのバックパックへ戻し、
// 候補なら装着する。スロットに装着中があれば先にバックパックへ戻してから付け替える。乗り物は browse できる
// 収納を持たないので、外したモジュールは取り出せるバックパックへ返す。
func applyVehicleModuleChoice(world w.World, vehicle ecs.Entity, slot int, choice vehicleModuleChoice, installed *ecs.Entity) error {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return fmt.Errorf("vehicle module: %w", err)
	}
	if choice.remove {
		if installed == nil {
			return nil
		}
		return lifecycle.MoveToBackpack(world, *installed, player)
	}
	if installed != nil {
		if err := lifecycle.MoveToBackpack(world, *installed, player); err != nil {
			return err
		}
	}
	lifecycle.MoveToInstalled(world, choice.entity, vehicle, slot)
	return nil
}
