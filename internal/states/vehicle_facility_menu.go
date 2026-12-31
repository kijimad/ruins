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
	"github.com/kijimaD/ruins/internal/raw"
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

// newVehicleTileMenuState は車体の設備の無いマスで、設備を置くか、部品を付け外しするかを選ぶメニューを開くファクトリを返す。
// 設備は部品の付いた空きマスにだけ置ける
func newVehicleTileMenuState(vehicle ecs.Entity, coord plane.Coord[consts.Tile]) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return NewChoiceMenu(func(world w.World) (string, []Choice) {
			var choices []Choice
			if player, err := query.GetPlayerEntity(world); err == nil && len(query.BackpackDeployables(world, player)) > 0 && lifecycle.FacilityCellFree(world, vehicle, coord) {
				choices = append(choices, Choice{Label: query.T(world, "Place facility"), Run: func(_ w.World) (es.Transition[w.World], error) {
					return es.Transition[w.World]{Type: es.TransSwitch, NewStateFuncs: []es.StateFactory[w.World]{newVehicleFacilitySelectState(vehicle, coord)}}, nil
				}})
			}
			choices = append(choices, partChoices(world, vehicle, coord)...)
			choices = append(choices, Choice{Label: query.T(world, "Close"), Run: func(_ w.World) (es.Transition[w.World], error) {
				return es.Transition[w.World]{Type: es.TransPop}, nil
			}})
			return query.T(world, "Facility"), choices
		}), nil
	}
}

// newVehicleFacilityCellMenuState は車体の設備のマスで、移すか外すか、下の部品を直すかを選ぶメニューを開くファクトリを返す。
// move は移し始める。点け消しは隣に立って行う
func newVehicleFacilityCellMenuState(vehicle, facility ecs.Entity, move func()) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return NewChoiceMenu(func(world w.World) (string, []Choice) {
			parts := partChoices(world, vehicle, world.Components.GridElement.Get(facility).Coord)
			choices := make([]Choice, 0, 3+len(parts))
			choices = append(choices,
				Choice{Label: query.T(world, "Move facility"), Run: func(_ w.World) (es.Transition[w.World], error) {
					move()
					return es.Transition[w.World]{Type: es.TransPop}, nil
				}},
				Choice{Label: query.T(world, "Remove facility"), Run: func(world w.World) (es.Transition[w.World], error) {
					if err := removeFacility(world, facility); err != nil {
						return es.Transition[w.World]{}, err
					}
					return es.Transition[w.World]{Type: es.TransPop}, nil
				}},
			)
			choices = append(choices, parts...)
			choices = append(choices, Choice{Label: query.T(world, "Close"), Run: func(_ w.World) (es.Transition[w.World], error) {
				return es.Transition[w.World]{Type: es.TransPop}, nil
			}})
			return query.GetEntityName(facility, world), choices
		}), nil
	}
}

// partChoices は車体の coord のマスの部品の選択肢を返す。部品が付いていて設備が載っていなければ外す、傷んでいて溶接で直せるなら溶接する。
// 部品が欠けていれば付ける。要る物が揃わなければ、選んだときに足りない物をログで知らせて閉じる
func partChoices(world w.World, vehicle ecs.Entity, coord plane.Coord[consts.Tile]) []Choice {
	frame, ok := query.FrameAt(world, vehicle, coord)
	if !ok {
		slot, inBody := query.SlotAt(world, vehicle, coord)
		if !inBody {
			return nil
		}
		return []Choice{{Label: query.T(world, "Install part"), Run: func(world w.World) (es.Transition[w.World], error) {
			return chooseInstallPart(world, vehicle, slot)
		}}}
	}
	var choices []Choice
	// 設備の載った部品は外せないので、外す選択肢は設備の無いマスにだけ出す
	if _, onTop := query.FacilityAt(world, coord); !onTop {
		choices = append(choices, Choice{Label: query.T(world, "Remove part"), Run: func(world w.World) (es.Transition[w.World], error) {
			return es.Transition[w.World]{Type: es.TransPop}, removePart(world, frame)
		}})
	}
	charge := world.Components.Charge.Get(frame)
	if world.Components.VehicleFrame.Get(frame).Weld != nil && charge.Current < charge.Max {
		choices = append(choices, Choice{Label: query.T(world, "Weld part"), Run: func(world w.World) (es.Transition[w.World], error) {
			return es.Transition[w.World]{Type: es.TransPop}, weldPart(world, frame)
		}})
	}
	return choices
}

// chooseInstallPart はバックパックにあるマス slot に合う部品を、耐久の多い順に並べて選ばせる。1つも無ければログで知らせて閉じる
func chooseInstallPart(world w.World, vehicle ecs.Entity, slot query.Slot) (es.Transition[w.World], error) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return es.Transition[w.World]{}, err
	}
	parts := query.MountableParts(world, player, slot.Frame)
	if len(parts) == 0 {
		name := gamelog.Tag("item", query.T(world, raw.ItemName(world.Resources.RawMaster, slot.Frame)))
		gamelog.New(query.GetGameLog(world)).Markup(query.T(world, "You have no %s.", name)).Log()
		return es.Transition[w.World]{Type: es.TransPop}, nil
	}
	return es.Transition[w.World]{Type: es.TransSwitch, NewStateFuncs: []es.StateFactory[w.World]{func() (es.State[w.World], error) {
		return NewChoiceMenu(func(world w.World) (string, []Choice) {
			choices := make([]Choice, 0, len(parts)+1)
			for _, part := range parts {
				charge := world.Components.Charge.Get(part)
				choices = append(choices, Choice{
					Label: query.GetEntityName(part, world),
					Value: fmt.Sprintf("%d/%d", charge.Current, charge.Max),
					Run: func(world w.World) (es.Transition[w.World], error) {
						return es.Transition[w.World]{Type: es.TransPop}, installPart(world, vehicle, part, slot.Coord)
					},
				})
			}
			choices = append(choices, Choice{Label: query.T(world, "Close"), Run: func(_ w.World) (es.Transition[w.World], error) {
				return es.Transition[w.World]{Type: es.TransPop}, nil
			}})
			return query.T(world, "Install part"), choices
		}), nil
	}}}, nil
}

// removePart はプレイヤーが部品 frame を外し、結果をログに出す
func removePart(world w.World, frame ecs.Entity) error {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	name := gamelog.Tag("item", query.GetEntityName(frame, world))
	logger := gamelog.New(query.GetGameLog(world))
	check, ok := gameaction.MountCheck(world, player, frame)
	if !ok {
		return nil
	}
	if !check.Met() {
		logger.Markup(query.T(world, "Not enough to remove %s: %s", name, missingLabels(world, check))).Log()
		return nil
	}
	if err := gameaction.RemovePart(world, player, frame); err != nil {
		if !errors.Is(err, lifecycle.ErrFrameUnderFacility) {
			return err
		}
		logger.Markup(query.T(world, "Remove the facility on %s first.", name)).Log()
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
		if !errors.Is(err, lifecycle.ErrSlotFilled) {
			return err
		}
		logger.Markup(query.T(world, "Clear the way before installing %s.", name)).Log()
		return nil
	}
	logger.Markup(query.T(world, "You installed %s.", name)).Log()
	return nil
}

// weldPart はプレイヤーが部品 frame を溶接し、結果をログに出す
func weldPart(world w.World, frame ecs.Entity) error {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	name := gamelog.Tag("item", query.GetEntityName(frame, world))
	logger := gamelog.New(query.GetGameLog(world))
	check, ok := gameaction.WeldCheck(world, player, frame)
	if !ok {
		return nil
	}
	if !check.Met() {
		logger.Markup(query.T(world, "Not enough to weld %s: %s", name, missingLabels(world, check))).Log()
		return nil
	}
	if err := gameaction.WeldPart(world, player, frame); err != nil {
		return err
	}
	logger.Markup(query.T(world, "You welded %s.", name)).Log()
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

// removeFacility は設備 prop を撤去してアイテムへ戻す。中身が残る収納など撤去できない場合はログを出す
func removeFacility(world w.World, prop ecs.Entity) error {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	// 枠はマスの判定が設備として返さないので、ここへ来る設備で戻せないのは中身の残る収納だけ
	if err := lifecycle.RemoveFacility(world, prop, player); err != nil {
		if !errors.Is(err, lifecycle.ErrFacilityNotEmpty) {
			return err
		}
		gamelog.New(query.GetGameLog(world)).
			Markup(query.T(world, "Cannot remove: empty its contents first.")).
			Log()
	}
	return nil
}

// selectCell はカーソルのマスを決定する。設備を移しているなら空きへ移す。そうでなければ、空きなら設備を置くかを選び、
// 設備なら移すか外すかを選ぶ
func (st *VehicleFacilityMenuState) selectCell(world w.World) (es.Transition[w.World], error) {
	base := world.Components.GridElement.Get(st.vehicle).Coord
	coord := base.Add(st.cursor)
	kind, facility := st.cellKindAt(world, query.NewBodyView(world, st.vehicle), coord)
	if st.moving != gc.InvalidEntity {
		if kind == hud.FacilityCellEmpty && lifecycle.FacilityCellFree(world, st.vehicle, coord) {
			if err := lifecycle.MoveFacility(world, st.vehicle, st.moving, coord); err != nil {
				return es.Transition[w.World]{}, err
			}
			st.cursor = coord.Sub(world.Components.GridElement.Get(st.vehicle).Coord)
			st.moving = gc.InvalidEntity
		}
		return st.ConsumeTransition(), nil
	}
	switch kind {
	case hud.FacilityCellEmpty:
		return es.Transition[w.World]{
			Type:          es.TransPush,
			NewStateFuncs: []es.StateFactory[w.World]{newVehicleTileMenuState(st.vehicle, coord)},
		}, nil
	case hud.FacilityCellUsed:
		return es.Transition[w.World]{
			Type:          es.TransPush,
			NewStateFuncs: []es.StateFactory[w.World]{newVehicleFacilityCellMenuState(st.vehicle, facility, func() { st.moving = facility })},
		}, nil
	case hud.FacilityCellBlocked, hud.FacilityCellOutside:
	}
	return st.ConsumeTransition(), nil
}

// cellKindAt は coord のマスの見た目種別と、Used のとき装着されている設備を返す。装着でない prop や壁は障害物。
func (st *VehicleFacilityMenuState) cellKindAt(world w.World, v query.BodyView, coord plane.Coord[consts.Tile]) (hud.FacilityCellKind, ecs.Entity) {
	if !v.InBody(coord) {
		return hud.FacilityCellOutside, ecs.Entity{}
	}
	if e, ok := v.FacilityAt(coord); ok {
		return hud.FacilityCellUsed, e
	}
	// 部品の欠けたマスは、部品を付けるために選べる空きにする
	if v.CellFree(world, coord) || v.SlotMissing(coord) {
		return hud.FacilityCellEmpty, ecs.Entity{}
	}
	return hud.FacilityCellBlocked, ecs.Entity{}
}

// iconFor はマスに重ねるスプライトを返す。装着された設備だけ絵を持つ。
func (st *VehicleFacilityMenuState) iconFor(world w.World, kind hud.FacilityCellKind, facility ecs.Entity) *ebiten.Image {
	switch kind {
	case hud.FacilityCellUsed:
		return menuIcon(world, facility)
	case hud.FacilityCellEmpty, hud.FacilityCellBlocked, hud.FacilityCellOutside:
	}
	return nil
}

// cursorContent はカーソルのマスの内容名を返す
func (st *VehicleFacilityMenuState) cursorContent(world w.World, v query.BodyView, coord plane.Coord[consts.Tile]) string {
	if st.moving != gc.InvalidEntity {
		return query.T(world, "Choose where to move it")
	}
	kind, facility := st.cellKindAt(world, v, coord)
	switch kind {
	case hud.FacilityCellUsed:
		return query.GetEntityName(facility, world)
	case hud.FacilityCellEmpty:
		frame, ok := query.FrameAt(world, st.vehicle, coord)
		if !ok {
			slot, _ := query.SlotAt(world, st.vehicle, coord)
			return query.T(world, "Missing %s", query.T(world, raw.ItemName(world.Resources.RawMaster, slot.Frame)))
		}
		charge := world.Components.Charge.Get(frame)
		return query.T(world, "Empty, %s %d/%d", query.GetEntityName(frame, world), charge.Current, charge.Max)
	case hud.FacilityCellOutside:
		return ""
	default:
		return query.T(world, "Occupied")
	}
}

// VehicleFacilitySelectState は空きマスへ装着する装着アイテムを選ぶメニュー。モジュール選択と同型で、
// バックパックの装着アイテムを並べ、選ぶと coord へ装着して閉じる。
type VehicleFacilitySelectState struct {
	es.BaseState[w.World]

	vehicle ecs.Entity
	coord   plane.Coord[consts.Tile]
	screen  *menuloop.Screen[w.World, VehicleFacilitySelectProps]
}

var _ es.State[w.World] = &VehicleFacilitySelectState{}

// VehicleFacilitySelectProps は装着アイテム選択の表示 props
type VehicleFacilitySelectProps struct {
	Candidates []ecs.Entity // 装着できる装着アイテム。プレイヤーのバックパックから集める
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

// Fetch は世界から表示 props を構築する。候補はプレイヤーのバックパックから集める。
// プレイヤー不在は握りつぶさず error で返して早期に検知する。
func (st *VehicleFacilitySelectState) Fetch(world w.World) (VehicleFacilitySelectProps, error) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return VehicleFacilitySelectProps{}, fmt.Errorf("vehicle facility select: %w", err)
	}
	return VehicleFacilitySelectProps{Candidates: query.BackpackDeployables(world, player)}, nil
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
		rows = append(rows, menuframe.Row{Cells: []styled.Cell{itemIconCell(world, entity), styled.TextCell(query.GetEntityName(entity, world))}})
	}
	list, pager := menuframe.RenderList(cursor.ItemIndex, rows, styled.Cols(styled.Icon(), styled.Name()),
		menuframe.ListOpts{EmptyText: query.T(world, "No items to deploy"), ItemsPerPage: cursor.PageSize}, res)
	return menuframe.PanelScreen(env.Frame, query.T(world, "Choose facility"), list, keybind.HelpHint(env.Translate), pager)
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

// placeFacilityChoice は候補一覧の idx を coord へ装着する。範囲外の idx は装着せず nil を返す。
// 画面の選択状態から装着を切り出し、UI ループを介さずに装着ロジックを試験できるようにする。
func placeFacilityChoice(world w.World, vehicle ecs.Entity, coord plane.Coord[consts.Tile], candidates []ecs.Entity, idx int) error {
	if idx < 0 || idx >= len(candidates) {
		return nil
	}
	_, err := lifecycle.PlaceFacility(world, vehicle, candidates[idx], coord)
	return err
}
