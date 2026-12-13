package states

import (
	"errors"
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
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
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// CubeFacilityMenuState はキューブの車体に設備を置き、移し、撤去し、枠を足し外す画面。停めている間だけ開く
type CubeFacilityMenuState struct {
	es.BaseState[w.World]
	cube   ecs.Entity
	cursor consts.Coord[consts.Tile] // キューブ中心からの相対オフセット
	moving ecs.Entity                // 移している操縦盤。移していなければ InvalidEntity
}

var _ es.State[w.World] = &CubeFacilityMenuState{}

// NewCubeFacilityMenuState はキューブの設備画面を開くファクトリを返す。カーソルは車体の中心から始める
func NewCubeFacilityMenuState(cube ecs.Entity) (es.State[w.World], error) {
	return &CubeFacilityMenuState{cube: cube, moving: gc.InvalidEntity}, nil
}

// OnStart はステートが開始される際に呼ばれる。OnPause/OnResume/OnStop は BaseState の既定に委ねる
func (st *CubeFacilityMenuState) OnStart(_ w.World) error { return nil }

// cubeFacilityBindings は設備画面の束縛表。矢印でカーソルを動かし、Enter で決定、Esc で閉じ、? でキーの一覧を開く
var cubeFacilityBindings = []keybind.Binding{
	{Key: ebiten.KeyEscape, Press: keybind.PressJust, Action: inputmapper.ActionMenuCancel, Label: "Close"},
	{Key: ebiten.KeyArrowUp, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuUp, Label: "Move"},
	{Key: ebiten.KeyArrowDown, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuDown, Label: "Move"},
	{Key: ebiten.KeyArrowLeft, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuLeft, Label: "Move"},
	{Key: ebiten.KeyArrowRight, Press: keybind.PressRepeat, Action: inputmapper.ActionMenuRight, Label: "Move"},
	{Key: ebiten.KeyEnter, Press: keybind.PressJust, Action: inputmapper.ActionMenuSelect, Label: "Confirm"},
	{Key: ebiten.KeySlash, Shift: keybind.ShiftRequired, Press: keybind.PressJust, Action: inputmapper.ActionOpenKeyHelp, Label: "Help"},
}

// Update はゲームステートの更新処理を行う
func (st *CubeFacilityMenuState) Update(world w.World) (es.Transition[w.World], error) {
	// 運転している間は設備を動かさない。呼び出し側が停めている間だけ開くので通常は起きない
	if !world.Components.Deployed.Has(st.cube) {
		return es.Transition[w.World]{Type: es.TransPop}, nil
	}
	if action, ok := keybind.ReadInput(world.Resources.Input, cubeFacilityBindings); ok {
		return st.doAction(world, action)
	}
	return st.ConsumeTransition(), nil
}

// doAction は Action を実行する
func (st *CubeFacilityMenuState) doAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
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
			NewStateFuncs: []es.StateFactory[w.World]{menuloop.NewKeyHelpState(cubeFacilityBindings, envOf)}}, nil
	default:
		return es.Transition[w.World]{}, fmt.Errorf("cubeFacility: unsupported action: %s", action)
	}
	return st.ConsumeTransition(), nil
}

// gridBounds は設備画面に並べるマスの左上と右下を返す。車体を囲む長方形に、枠を置き足せる外周を1マス足す
func (st *CubeFacilityMenuState) gridBounds(world w.World) (consts.Coord[consts.Tile], consts.Coord[consts.Tile]) {
	lo, hi := query.BodyBounds(world, st.cube)
	one := consts.Coord[consts.Tile]{X: 1, Y: 1}
	return lo.Sub(one), hi.Add(one)
}

// moveCursor はカーソルを設備画面のマスの中でクランプして動かす
func (st *CubeFacilityMenuState) moveCursor(world w.World, dx consts.Tile, dy consts.Tile) {
	lo, hi := st.gridBounds(world)
	base := world.Components.GridElement.Get(st.cube).Coord
	next := base.Add(st.cursor).Add(consts.Coord[consts.Tile]{X: dx, Y: dy})
	if next.X < lo.X || next.X > hi.X || next.Y < lo.Y || next.Y > hi.Y {
		return
	}
	st.cursor = next.Sub(base)
}

// selectCell はカーソルのマスを決定する。操縦盤を移しているなら空きへ移す。そうでなければ、空きなら設備を置くか
// 枠を外すかを選び、操縦盤なら移し始め、他の設備なら点け消しするか外すかを選び、車体の外の隣なら枠を置き足す
func (st *CubeFacilityMenuState) selectCell(world w.World) (es.Transition[w.World], error) {
	base := world.Components.GridElement.Get(st.cube).Coord
	coord := base.Add(st.cursor)
	kind, facility := st.cellKindAt(world, query.NewBodyView(world, st.cube), coord)
	if st.moving != gc.InvalidEntity {
		if kind == hud.FacilityCellEmpty {
			if err := lifecycle.MoveFacility(world, st.cube, st.moving, coord); err != nil {
				return es.Transition[w.World]{}, err
			}
			// 操縦盤を移すとキューブの位置も移り、カーソルはその位置からの差なので、操縦盤の上へ戻す
			st.cursor = consts.Coord[consts.Tile]{}
			st.moving = gc.InvalidEntity
		}
		return st.ConsumeTransition(), nil
	}
	switch kind {
	case hud.FacilityCellEmpty:
		return es.Transition[w.World]{
			Type:          es.TransPush,
			NewStateFuncs: []es.StateFactory[w.World]{newCubeTileMenuState(st.cube, coord)},
		}, nil
	case hud.FacilityCellAddable:
		player, err := query.GetPlayerEntity(world)
		if err != nil {
			return es.Transition[w.World]{}, err
		}
		frames := query.BackpackFrames(world, player)
		if len(frames) == 0 {
			gamelog.New(query.GetGameLog(world)).
				Markup(query.T(world, "You have no frames.")).
				Log()
			return st.ConsumeTransition(), nil
		}
		if err := lifecycle.PlaceFrame(world, st.cube, frames[0], coord); err != nil {
			return es.Transition[w.World]{}, err
		}
	case hud.FacilityCellUsed:
		if world.Components.CubeControls.Has(facility) {
			st.moving = facility
			return st.ConsumeTransition(), nil
		}
		return es.Transition[w.World]{
			Type:          es.TransPush,
			NewStateFuncs: []es.StateFactory[w.World]{newCubeFacilityCellMenuState(facility)},
		}, nil
	case hud.FacilityCellBlocked, hud.FacilityCellOutside:
	}
	return st.ConsumeTransition(), nil
}

// newCubeTileMenuState は車体の空きマスで、設備を置くか枠を外すかを選ぶメニューを開くファクトリを返す
func newCubeTileMenuState(cube ecs.Entity, coord consts.Coord[consts.Tile]) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return NewChoiceMenu(func(world w.World) (string, []Choice) {
			var choices []Choice
			if player, err := query.GetPlayerEntity(world); err == nil && len(query.BackpackDeployables(world, player)) > 0 {
				choices = append(choices, Choice{Label: query.T(world, "Place facility"), Run: func(_ w.World) (es.Transition[w.World], error) {
					return es.Transition[w.World]{Type: es.TransSwitch, NewStateFuncs: []es.StateFactory[w.World]{newCubeFacilitySelectState(cube, coord)}}, nil
				}})
			}
			if query.CanRemoveFrame(world, cube, coord) {
				choices = append(choices, Choice{Label: query.T(world, "Remove frame"), Run: func(world w.World) (es.Transition[w.World], error) {
					player, err := query.GetPlayerEntity(world)
					if err != nil {
						return es.Transition[w.World]{}, err
					}
					if err := lifecycle.RemoveFrame(world, cube, coord, player); err != nil {
						return es.Transition[w.World]{}, err
					}
					return es.Transition[w.World]{Type: es.TransPop}, nil
				}})
			}
			choices = append(choices, Choice{Label: query.T(world, "Close"), Run: func(_ w.World) (es.Transition[w.World], error) {
				return es.Transition[w.World]{Type: es.TransPop}, nil
			}})
			return query.T(world, "Facility"), choices
		}), nil
	}
}

// newCubeFacilityCellMenuState は車体の設備のマスで、点け消しするか外すかを選ぶメニューを開くファクトリを返す
func newCubeFacilityCellMenuState(facility ecs.Entity) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return NewChoiceMenu(func(world w.World) (string, []Choice) {
			var choices []Choice
			if world.Components.FacilitySwitch.Has(facility) {
				label := query.T(world, "Switch on")
				if query.IsSwitchedOn(world, facility) {
					label = query.T(world, "Switch off")
				}
				choices = append(choices, Choice{Label: label, Run: func(world w.World) (es.Transition[w.World], error) {
					player, err := query.GetPlayerEntity(world)
					if err != nil {
						return es.Transition[w.World]{}, err
					}
					if _, err := activity.Execute(activity.NewToggleActivity(facility), player, world); err != nil {
						return es.Transition[w.World]{}, err
					}
					return es.Transition[w.World]{Type: es.TransPop}, nil
				}})
			}
			choices = append(choices,
				Choice{Label: query.T(world, "Remove facility"), Run: func(world w.World) (es.Transition[w.World], error) {
					if err := removeFacility(world, facility); err != nil {
						return es.Transition[w.World]{}, err
					}
					return es.Transition[w.World]{Type: es.TransPop}, nil
				}},
				Choice{Label: query.T(world, "Close"), Run: func(_ w.World) (es.Transition[w.World], error) {
					return es.Transition[w.World]{Type: es.TransPop}, nil
				}},
			)
			return query.GetEntityName(facility, world), choices
		}), nil
	}
}

// removeFacility は設備 prop を撤去してアイテムへ戻す。中身が残る収納など撤去できない場合はログを出す
func removeFacility(world w.World, prop ecs.Entity) error {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	// 操縦盤は移す枝へ分け、枠はマスの判定が設備として返さないので、ここへ来る設備で戻せないのは中身の残る収納だけ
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

// cellKindAt は coord のマスの見た目種別と、Used のとき装着されている設備を返す。装着でない prop や壁は障害物。
func (st *CubeFacilityMenuState) cellKindAt(world w.World, v query.BodyView, coord consts.Coord[consts.Tile]) (hud.FacilityCellKind, ecs.Entity) {
	if !v.InBody(coord) {
		if v.CanAddFrame(world, coord) {
			return hud.FacilityCellAddable, ecs.Entity{}
		}
		return hud.FacilityCellOutside, ecs.Entity{}
	}
	if e, ok := v.FacilityAt(coord); ok {
		return hud.FacilityCellUsed, e
	}
	if v.CellFree(world, coord) {
		return hud.FacilityCellEmpty, ecs.Entity{}
	}
	return hud.FacilityCellBlocked, ecs.Entity{}
}

// Draw は車体のグリッドを組んで hud へ渡す
func (st *CubeFacilityMenuState) Draw(world w.World, screen *ebiten.Image) error {
	lo, hi := st.gridBounds(world)
	base := world.Components.GridElement.Get(st.cube).Coord
	cols := int(hi.X-lo.X) + 1
	rows := int(hi.Y-lo.Y) + 1

	view := query.NewBodyView(world, st.cube)
	cells := make([]hud.FacilityCell, 0, cols*rows)
	for row := range rows {
		for col := range cols {
			coord := lo.Add(consts.Coord[consts.Tile]{X: consts.Tile(col), Y: consts.Tile(row)})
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

// iconFor はマスに重ねるスプライトを返す。装着された設備だけ絵を持つ。
func (st *CubeFacilityMenuState) iconFor(world w.World, kind hud.FacilityCellKind, facility ecs.Entity) *ebiten.Image {
	switch kind {
	case hud.FacilityCellUsed:
		return menuIcon(world, facility)
	case hud.FacilityCellEmpty, hud.FacilityCellBlocked, hud.FacilityCellAddable, hud.FacilityCellOutside:
	}
	return nil
}

// cursorContent はカーソルのマスの内容名を返す
func (st *CubeFacilityMenuState) cursorContent(world w.World, v query.BodyView, coord consts.Coord[consts.Tile]) string {
	if st.moving != gc.InvalidEntity {
		return query.T(world, "Choose where to move the controls")
	}
	kind, facility := st.cellKindAt(world, v, coord)
	switch kind {
	case hud.FacilityCellUsed:
		return query.GetEntityName(facility, world)
	case hud.FacilityCellEmpty:
		return query.T(world, "Empty")
	case hud.FacilityCellAddable:
		return query.T(world, "A frame can be placed here")
	case hud.FacilityCellOutside:
		return ""
	default:
		return query.T(world, "Occupied")
	}
}

// CubeFacilitySelectState は空きマスへ装着する装着アイテムを選ぶメニュー。モジュール選択と同型で、
// バックパックの装着アイテムを並べ、選ぶと coord へ装着して閉じる。
type CubeFacilitySelectState struct {
	es.BaseState[w.World]
	cube   ecs.Entity
	coord  consts.Coord[consts.Tile]
	screen *menuloop.Screen[w.World, CubeFacilitySelectProps]
}

var _ es.State[w.World] = &CubeFacilitySelectState{}

// CubeFacilitySelectProps は装着アイテム選択の表示 props
type CubeFacilitySelectProps struct {
	Candidates []ecs.Entity // 装着できる装着アイテム。プレイヤーのバックパックから集める
}

// newCubeFacilitySelectState は coord への装着アイテム選択を開くファクトリを返す
func newCubeFacilitySelectState(cube ecs.Entity, coord consts.Coord[consts.Tile]) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return &CubeFacilitySelectState{cube: cube, coord: coord}, nil
	}
}

// OnStart はステートが開始される際に呼ばれる
func (st *CubeFacilitySelectState) OnStart(_ w.World) error {
	st.screen = menuloop.NewScreen[w.World, CubeFacilitySelectProps](st, envOf)
	return nil
}

// Update はゲームステートの更新処理を行う
func (st *CubeFacilitySelectState) Update(world w.World) (es.Transition[w.World], error) {
	return st.screen.Update(world)
}

// Draw はゲームステートの描画処理を行う
func (st *CubeFacilitySelectState) Draw(_ w.World, screen *ebiten.Image) error {
	st.screen.Draw(screen)
	return nil
}

// Fetch は世界から表示 props を構築する。候補はプレイヤーのバックパックから集める。
// プレイヤー不在は握りつぶさず error で返して早期に検知する。
func (st *CubeFacilitySelectState) Fetch(world w.World) (CubeFacilitySelectProps, error) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return CubeFacilitySelectProps{}, fmt.Errorf("cube facility select: %w", err)
	}
	return CubeFacilitySelectProps{Candidates: query.BackpackDeployables(world, player)}, nil
}

// Menu は単一リストの構成を返す
func (st *CubeFacilitySelectState) Menu(props CubeFacilitySelectProps) menuloop.MenuConfig {
	return menuloop.MenuConfig{Key: "cube_facility_select", TabCount: 1, ItemCounts: []int{len(props.Candidates)}, ItemsPerPage: menuloop.ItemsPerPageAuto}
}

// ViewUI は候補一覧を中央パネルへ組む
func (st *CubeFacilitySelectState) ViewUI(world w.World, env menuloop.Env, props CubeFacilitySelectProps, cursor menuloop.Selection) uicore.Drawable {
	res := env.Frame.UI
	rows := make([]menuframe.Row, 0, len(props.Candidates))
	for _, entity := range props.Candidates {
		rows = append(rows, menuframe.Row{Cells: []styled.Cell{itemIconCell(world, entity), styled.TextCell(query.GetEntityName(entity, world))}})
	}
	list, pager := menuframe.RenderList(cursor.ItemIndex, rows, styled.Cols(styled.Icon(), styled.Name()),
		menuframe.ListOpts{EmptyText: query.T(world, "No items to deploy")}, res)
	return menuframe.PanelScreen(env.Frame, query.T(world, "Choose facility"), list, keybind.HelpHint(env.Translate), pager)
}

// DoAction はActionを実行する。選択で装着して閉じる
func (st *CubeFacilitySelectState) DoAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case inputmapper.ActionMenuSelect:
		if err := placeFacilityChoice(world, st.cube, st.coord, st.screen.Props().Candidates, st.screen.Selection().ItemIndex); err != nil {
			return es.Transition[w.World]{}, err
		}
		return es.Transition[w.World]{Type: es.TransPop}, nil
	default:
		return es.Transition[w.World]{}, fmt.Errorf("cubeFacilitySelect: unsupported action: %s", action)
	}
}

// placeFacilityChoice は候補一覧の idx を coord へ装着する。範囲外の idx は装着せず nil を返す。
// 画面の選択状態から装着を切り出し、UI ループを介さずに装着ロジックを試験できるようにする。
func placeFacilityChoice(world w.World, cube ecs.Entity, coord consts.Coord[consts.Tile], candidates []ecs.Entity, idx int) error {
	if idx < 0 || idx >= len(candidates) {
		return nil
	}
	_, err := lifecycle.PlaceFacility(world, cube, candidates[idx], coord)
	return err
}
