package states

import (
	"errors"
	"fmt"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/gameaction"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// VehicleFacilityMenuState は乗り物の車体に設備を置き、移し、撤去する画面。停めている間だけ開く
type VehicleFacilityMenuState struct {
	es.BaseState[w.World]

	vehicle ecs.Entity
	cursor  plane.Coord[consts.Tile] // 乗り物中心からの相対オフセット
	moving  ecs.Entity               // 移している設備。移していなければ InvalidEntity
}

var _ es.State[w.World] = &VehicleFacilityMenuState{}

// NewVehicleFacilityMenuState は乗り物の設備画面を開くファクトリを返す。カーソルは車体の中心から始める
func NewVehicleFacilityMenuState(vehicle ecs.Entity) (es.State[w.World], error) {
	return &VehicleFacilityMenuState{vehicle: vehicle, moving: gc.InvalidEntity}, nil
}

// OnStart はステートが開始される際に呼ばれる。OnPause/OnResume/OnStop は BaseState の既定に委ねる
func (st *VehicleFacilityMenuState) OnStart(_ w.World) error { return nil }

// vehicleFacilityBindings は設備画面の束縛表。矢印でカーソルを動かし、Enter で決定、Esc で閉じ、? でキーの一覧を開く
var vehicleFacilityBindings = []keybind.Binding{
	{Key: ebiten.KeyEscape, Press: keybind.PressJust, Action: inputmapper.ActionMenuCancel, Label: "Close"},
	{Key: ebiten.KeyArrowUp, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuUp, Label: "Move"},
	{Key: ebiten.KeyArrowDown, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuDown, Label: "Move"},
	{Key: ebiten.KeyArrowLeft, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuLeft, Label: "Move"},
	{Key: ebiten.KeyArrowRight, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuRight, Label: "Move"},
	{Key: ebiten.KeyEnter, Press: keybind.PressJust, Action: inputmapper.ActionMenuSelect, Label: "Confirm"},
	{Key: ebiten.KeySlash, Shift: keybind.ShiftRequired, Press: keybind.PressJust, Action: inputmapper.ActionOpenKeyHelp, Label: "Help"},
}

// Update はゲームステートの更新処理を行う
func (st *VehicleFacilityMenuState) Update(world w.World) (es.Transition[w.World], error) {
	// 運転している間は設備を動かさない。呼び出し側が停めている間だけ開くので通常は起きない
	if !world.Components.Deployed.Has(st.vehicle) {
		return es.Transition[w.World]{Type: es.TransPop}, nil
	}
	if action, ok := keybind.ReadInput(world.Resources.Input, vehicleFacilityBindings); ok {
		return st.doAction(world, action)
	}
	return st.ConsumeTransition(), nil
}

// Draw は車体のグリッドを組んで hud へ渡す
func (st *VehicleFacilityMenuState) Draw(world w.World, screen *ebiten.Image) error {
	lo, hi := st.gridBounds(world)
	base := world.Components.GridElement.Get(st.vehicle).Coord
	cols := int(hi.X-lo.X) + 1
	rows := int(hi.Y-lo.Y) + 1

	view := query.NewBodyView(world, st.vehicle)
	cells := make([]hud.FacilityCell, 0, cols*rows)
	for row := range rows {
		for col := range cols {
			coord := lo.Add(plane.Coord[consts.Tile]{X: consts.Tile(col), Y: consts.Tile(row)})
			kind, facility := st.cellKindAt(world, view, coord)
			cells = append(cells, hud.FacilityCell{Kind: kind, Icon: st.iconFor(world, kind, facility)})
		}
	}

	grid := hud.FacilityGridView{
		Cols:      cols,
		Rows:      rows,
		Cells:     cells,
		CursorCol: int(base.X + st.cursor.X - lo.X),
		CursorRow: int(base.Y + st.cursor.Y - lo.Y),
		Title:     query.T(world, "Facility"),
		Content:   st.cursorContent(world, view, base.Add(st.cursor)),
		Footer:    keybind.HelpHint(query.Translator(world)),
	}

	f := frameOf(world)
	hud.DrawFacilityGrid(uicore.NewEbitenCanvas(screen), menuframe.WindowRect(f), f.UI.Text.BodyFace, grid)
	return nil
}

// doAction は Action を実行する
func (st *VehicleFacilityMenuState) doAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		if st.moving != gc.InvalidEntity {
			st.moving = gc.InvalidEntity
			return st.ConsumeTransition(), nil
		}
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case inputmapper.ActionMenuUp:
		st.moveCursor(world, 0, -1)
	case inputmapper.ActionMenuDown:
		st.moveCursor(world, 0, 1)
	case inputmapper.ActionMenuLeft:
		st.moveCursor(world, -1, 0)
	case inputmapper.ActionMenuRight:
		st.moveCursor(world, 1, 0)
	case inputmapper.ActionMenuSelect:
		return st.selectCell(world)
	case inputmapper.ActionOpenKeyHelp:
		return es.Transition[w.World]{Type: es.TransPush,
			NewStateFuncs: []es.StateFactory[w.World]{menuloop.NewKeyHelpState(vehicleFacilityBindings, envOf)}}, nil
	default:
		return es.Transition[w.World]{}, fmt.Errorf("vehicleFacility: unsupported action: %s", action)
	}
	return st.ConsumeTransition(), nil
}

// gridBounds は設備画面に並べるマスの左上と右下を返す。車体を囲む長方形にする
func (st *VehicleFacilityMenuState) gridBounds(world w.World) (lo, hi plane.Coord[consts.Tile]) {
	return query.BodyBounds(world, st.vehicle)
}

// moveCursor はカーソルを設備画面のマスの中でクランプして動かす
func (st *VehicleFacilityMenuState) moveCursor(world w.World, dx consts.Tile, dy consts.Tile) {
	lo, hi := st.gridBounds(world)
	base := world.Components.GridElement.Get(st.vehicle).Coord
	next := base.Add(st.cursor).Add(plane.Coord[consts.Tile]{X: dx, Y: dy})
	if next.X < lo.X || next.X > hi.X || next.Y < lo.Y || next.Y > hi.Y {
		return
	}
	st.cursor = next.Sub(base)
}

// newVehicleTileMenuState は車体の coord のマスで、部品を付けるか、付いた部品をどうするかを選ぶメニューを開くファクトリを返す。
// move は部品を移し始める
func newVehicleTileMenuState(vehicle ecs.Entity, coord plane.Coord[consts.Tile], move func(part ecs.Entity)) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return NewChoiceMenu(func(world w.World) (string, []Choice) {
			parts := query.PartsAt(world, vehicle, coord)
			choices := make([]Choice, 0, 2+3*len(parts))
			if player, err := query.GetPlayerEntity(world); err == nil && len(query.InstallableParts(world, player, vehicle, coord)) > 0 {
				choices = append(choices, Choice{Label: query.T(world, "Install part"), Run: func(_ w.World) (es.Transition[w.World], error) {
					return es.Transition[w.World]{Type: es.TransSwitch, NewStateFuncs: []es.StateFactory[w.World]{newVehicleFacilitySelectState(vehicle, coord)}}, nil
				}})
			}
			for _, part := range parts {
				name := query.GetEntityName(part, world)
				choices = append(choices, Choice{Label: query.T(world, "Remove %s", name), Run: func(world w.World) (es.Transition[w.World], error) {
					return es.Transition[w.World]{Type: es.TransPop}, removePart(world, part)
				}})
				choices = append(choices, Choice{Label: query.T(world, "Move %s", name), Run: func(_ w.World) (es.Transition[w.World], error) {
					move(part)
					return es.Transition[w.World]{Type: es.TransPop}, nil
				}})
				if repairable(world, part) {
					choices = append(choices, Choice{Label: query.T(world, "Repair %s", name), Run: func(world w.World) (es.Transition[w.World], error) {
						return es.Transition[w.World]{Type: es.TransPop}, repairPart(world, part)
					}})
				}
			}
			choices = append(choices, Choice{Label: query.T(world, "Close"), Run: func(_ w.World) (es.Transition[w.World], error) {
				return es.Transition[w.World]{Type: es.TransPop}, nil
			}})
			return query.T(world, "Facility"), choices
		}), nil
	}
}

// repairable は部品 part が修理で直せて、耐久が減っているかを返す
func repairable(world w.World, part ecs.Entity) bool {
	if !world.Components.Deployable.Has(part) || world.Components.Deployable.Get(part).Repair == nil || !world.Components.Charge.Has(part) {
		return false
	}
	charge := world.Components.Charge.Get(part)
	return charge.Current < charge.Max
}

// removePart はプレイヤーが部品 part を外し、結果をログに出す
func removePart(world w.World, part ecs.Entity) error {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	name := gamelog.Tag("item", query.GetEntityName(part, world))
	logger := gamelog.New(query.GetGameLog(world))
	check, ok := gameaction.MountCheck(world, player, part)
	if !ok {
		return nil
	}
	if !check.Met() {
		logger.Markup(query.T(world, "Not enough to remove %s: %s", name, missingLabels(world, check))).Log()
		return nil
	}
	if err := gameaction.RemovePart(world, player, part); err != nil {
		if !errors.Is(err, lifecycle.ErrFacilityNotEmpty) {
			return err
		}
		logger.Markup(query.T(world, "Cannot remove: empty its contents first.")).Log()
		return nil
	}
	logger.Markup(query.T(world, "You removed %s.", name)).Log()
	return nil
}

// installPart はプレイヤーがバックパックの部品 part を車体の coord のマスへ付け、結果をログに出す
func installPart(world w.World, vehicle, part ecs.Entity, coord plane.Coord[consts.Tile]) error {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	name := gamelog.Tag("item", query.GetEntityName(part, world))
	logger := gamelog.New(query.GetGameLog(world))
	check, ok := gameaction.MountCheck(world, player, part)
	if !ok {
		return nil
	}
	if !check.Met() {
		logger.Markup(query.T(world, "Not enough to install %s: %s", name, missingLabels(world, check))).Log()
		return nil
	}
	if err := gameaction.InstallPart(world, player, vehicle, part, coord); err != nil {
		if !errors.Is(err, lifecycle.ErrLocationTaken) {
			return err
		}
		logger.Markup(query.T(world, "Clear the way before installing %s.", name)).Log()
		return nil
	}
	logger.Markup(query.T(world, "You installed %s.", name)).Log()
	return nil
}

// movePart はプレイヤーが部品 part を同じ車体の coord のマスへ移し、要る物が揃わなければ足りない物をログに出す
func movePart(world w.World, vehicle, part ecs.Entity, coord plane.Coord[consts.Tile]) error {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	check, ok := gameaction.MountCheck(world, player, part)
	if !ok {
		return nil
	}
	if !check.Met() {
		name := gamelog.Tag("item", query.GetEntityName(part, world))
		gamelog.New(query.GetGameLog(world)).Markup(query.T(world, "Not enough to move %s: %s", name, missingLabels(world, check))).Log()
		return nil
	}
	return gameaction.MovePart(world, player, vehicle, part, coord)
}

// repairPart はプレイヤーが部品 part を修理し、結果をログに出す
func repairPart(world w.World, part ecs.Entity) error {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	name := gamelog.Tag("item", query.GetEntityName(part, world))
	logger := gamelog.New(query.GetGameLog(world))
	check, ok := gameaction.RepairCheck(world, player, part)
	if !ok {
		return nil
	}
	if !check.Met() {
		logger.Markup(query.T(world, "Not enough to repair %s: %s", name, missingLabels(world, check))).Log()
		return nil
	}
	if err := gameaction.RepairPart(world, player, part); err != nil {
		return err
	}
	logger.Markup(query.T(world, "You repaired %s.", name)).Log()
	return nil
}

// missingLabels は check のうち満たしていない行の文言を、読点でつないで返す
func missingLabels(world w.World, check gameaction.RequirementCheck) string {
	var missing []string
	for _, line := range check.Lines(world) {
		if !line.Met {
			missing = append(missing, line.Label)
		}
	}
	return strings.Join(missing, ", ")
}

// selectCell はカーソルのマスを決定する。部品を移しているなら移し、そうでなければ車体のマスのメニューを開く
func (st *VehicleFacilityMenuState) selectCell(world w.World) (es.Transition[w.World], error) {
	base := world.Components.GridElement.Get(st.vehicle).Coord
	coord := base.Add(st.cursor)
	kind, _ := st.cellKindAt(world, query.NewBodyView(world, st.vehicle), coord)
	if st.moving != gc.InvalidEntity {
		if lifecycle.PartLocationFree(world, st.vehicle, st.moving, coord) {
			if err := movePart(world, st.vehicle, st.moving, coord); err != nil {
				return es.Transition[w.World]{}, err
			}
			st.cursor = coord.Sub(world.Components.GridElement.Get(st.vehicle).Coord)
			st.moving = gc.InvalidEntity
		}
		return st.ConsumeTransition(), nil
	}
	switch kind {
	case hud.FacilityCellEmpty, hud.FacilityCellUsed:
		return es.Transition[w.World]{
			Type:          es.TransPush,
			NewStateFuncs: []es.StateFactory[w.World]{newVehicleTileMenuState(st.vehicle, coord, func(part ecs.Entity) { st.moving = part })},
		}, nil
	case hud.FacilityCellBlocked, hud.FacilityCellOutside:
	}
	return st.ConsumeTransition(), nil
}

// cellKindAt は coord のマスの見た目種別と、Used のとき一番上に重なる部品を返す。部品でない置物や落ちた物のあるマスは障害物
func (st *VehicleFacilityMenuState) cellKindAt(world w.World, v query.BodyView, coord plane.Coord[consts.Tile]) (hud.FacilityCellKind, ecs.Entity) {
	if !v.InBody(coord) {
		return hud.FacilityCellOutside, ecs.Entity{}
	}
	if v.Obstructed(world, coord) {
		return hud.FacilityCellBlocked, ecs.Entity{}
	}
	if e, ok := v.TopPart(coord); ok {
		return hud.FacilityCellUsed, e
	}
	return hud.FacilityCellEmpty, ecs.Entity{}
}

// iconFor はマスに重ねるスプライトを返す。部品の付いたマスは一番上の部品の絵を持つ
func (st *VehicleFacilityMenuState) iconFor(world w.World, kind hud.FacilityCellKind, part ecs.Entity) *ebiten.Image {
	switch kind {
	case hud.FacilityCellUsed:
		return menuIcon(world, part)
	case hud.FacilityCellEmpty, hud.FacilityCellBlocked, hud.FacilityCellOutside:
	}
	return nil
}

// cursorContent はカーソルのマスに付いた部品の名前と耐久を、付く場所の下から並べて返す
func (st *VehicleFacilityMenuState) cursorContent(world w.World, v query.BodyView, coord plane.Coord[consts.Tile]) string {
	if st.moving != gc.InvalidEntity {
		return query.T(world, "Choose where to move it")
	}
	kind, _ := st.cellKindAt(world, v, coord)
	switch kind {
	case hud.FacilityCellUsed:
		parts := query.PartsAt(world, st.vehicle, coord)
		names := make([]string, len(parts))
		for i, part := range parts {
			names[i] = partLabel(world, part)
		}
		return strings.Join(names, ", ")
	case hud.FacilityCellEmpty:
		return query.T(world, "Empty")
	case hud.FacilityCellOutside:
		return ""
	default:
		return query.T(world, "Occupied")
	}
}

// partLabel は部品の名前に、耐久を持てばその残りを添えて返す
func partLabel(world w.World, part ecs.Entity) string {
	if text := chargeText(world, part); text != "" {
		return query.GetEntityName(part, world) + " " + text
	}
	return query.GetEntityName(part, world)
}

// chargeText は耐久の残りと上限を返す。耐久を持たなければ空
func chargeText(world w.World, e ecs.Entity) string {
	if !world.Components.Charge.Has(e) {
		return ""
	}
	charge := world.Components.Charge.Get(e)
	return fmt.Sprintf("%d/%d", charge.Current, charge.Max)
}

// VehicleFacilitySelectState は車体のマスへ付ける部品を選ぶメニュー
type VehicleFacilitySelectState struct {
	es.BaseState[w.World]

	vehicle ecs.Entity
	coord   plane.Coord[consts.Tile]
	screen  *menuloop.Screen[w.World, VehicleFacilitySelectProps]
}

var _ es.State[w.World] = &VehicleFacilitySelectState{}

// VehicleFacilitySelectProps は装着アイテム選択の表示 props
type VehicleFacilitySelectProps struct {
	Candidates []ecs.Entity // 付けられる部品。プレイヤーのバックパックから集める
}

// newVehicleFacilitySelectState は coord への装着アイテム選択を開くファクトリを返す
func newVehicleFacilitySelectState(vehicle ecs.Entity, coord plane.Coord[consts.Tile]) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return &VehicleFacilitySelectState{vehicle: vehicle, coord: coord}, nil
	}
}

// OnStart はステートが開始される際に呼ばれる
func (st *VehicleFacilitySelectState) OnStart(_ w.World) error {
	st.screen = menuloop.NewScreen[w.World, VehicleFacilitySelectProps](st, envOf)
	return nil
}

// Update はゲームステートの更新処理を行う
func (st *VehicleFacilitySelectState) Update(world w.World) (es.Transition[w.World], error) {
	return st.screen.Update(world)
}

// Draw はゲームステートの描画処理を行う
func (st *VehicleFacilitySelectState) Draw(_ w.World, screen *ebiten.Image) error {
	st.screen.Draw(screen)
	return nil
}

// Fetch は世界から表示 props を構築する。候補はプレイヤーのバックパックから集める
func (st *VehicleFacilitySelectState) Fetch(world w.World) (VehicleFacilitySelectProps, error) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return VehicleFacilitySelectProps{}, fmt.Errorf("vehicle facility select: %w", err)
	}
	return VehicleFacilitySelectProps{Candidates: query.InstallableParts(world, player, st.vehicle, st.coord)}, nil
}

// Menu は単一リストの構成を返す
func (st *VehicleFacilitySelectState) Menu(props VehicleFacilitySelectProps) menuloop.MenuConfig {
	return menuloop.MenuConfig{Key: "vehicle_facility_select", TabCount: 1, ItemCounts: []int{len(props.Candidates)}, ItemsPerPage: menuloop.ItemsPerPageAuto}
}

// ViewUI は候補一覧を中央パネルへ組む
func (st *VehicleFacilitySelectState) ViewUI(world w.World, env menuloop.Env, props VehicleFacilitySelectProps, cursor menuloop.Selection) uicore.Drawable {
	res := env.Frame.UI
	rows := make([]menuframe.Row, 0, len(props.Candidates))
	for _, entity := range props.Candidates {
		rows = append(rows, menuframe.Row{Cells: []styled.Cell{itemIconCell(world, entity), styled.TextCell(query.GetEntityName(entity, world)), styled.TextCell(chargeText(world, entity))}})
	}
	list, pager := menuframe.RenderList(cursor.ItemIndex, rows, styled.Cols(styled.Icon(), styled.Name(), styled.Num()),
		menuframe.ListOpts{EmptyText: query.T(world, "No items to deploy"), ItemsPerPage: cursor.PageSize}, res)
	return menuframe.PanelScreen(env.Frame, query.T(world, "Install part"), list, keybind.HelpHint(env.Translate), pager)
}

// DoAction はActionを実行する。選択で装着して閉じる
func (st *VehicleFacilitySelectState) DoAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case inputmapper.ActionMenuSelect:
		if err := placeFacilityChoice(world, st.vehicle, st.coord, st.screen.Props().Candidates, st.screen.Selection().ItemIndex); err != nil {
			return es.Transition[w.World]{}, err
		}
		return es.Transition[w.World]{Type: es.TransPop}, nil
	default:
		return es.Transition[w.World]{}, fmt.Errorf("vehicleFacilitySelect: unsupported action: %s", action)
	}
}

// placeFacilityChoice は候補一覧の idx の部品を coord へ付ける。範囲外の idx は付けず nil を返す。
func placeFacilityChoice(world w.World, vehicle ecs.Entity, coord plane.Coord[consts.Tile], candidates []ecs.Entity, idx int) error {
	if idx < 0 || idx >= len(candidates) {
		return nil
	}
	return installPart(world, vehicle, candidates[idx], coord)
}
