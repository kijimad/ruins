package states

import (
	"errors"
	"fmt"
	"math"

	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/raw"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/tileview"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/gameaction"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// LookAroundState はタイル情報確認モードのステート
// カーソルをマップ上で動かしてタイル・エンティティ情報を確認できる
type LookAroundState struct {
	es.BaseState[w.World]

	cursor       plane.Coord[consts.Tile]
	blinkCounter int
}

var _ es.State[w.World] = &LookAroundState{}

// OnPause はステートが一時停止される際に呼ばれる
func (st *LookAroundState) OnPause(_ w.World) error { return nil }

// OnResume はステートが再開される際に呼ばれる
func (st *LookAroundState) OnResume(_ w.World) error { return nil }

// OnStart はステートが開始される際に呼ばれる
func (st *LookAroundState) OnStart(world w.World) error {
	// プレイヤー位置からカーソルを開始
	playerEntity, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}

	if !world.Components.GridElement.Has(playerEntity) {
		return errors.New("player does not have GridElement")
	}

	playerGrid := world.Components.GridElement.Get(playerEntity)
	st.cursor.X = playerGrid.X
	st.cursor.Y = playerGrid.Y

	return nil
}

// OnStop はステートが終了する際に呼ばれる
func (st *LookAroundState) OnStop(_ w.World) error { return nil }

// Update はステートの更新処理
func (st *LookAroundState) Update(world w.World) (es.Transition[w.World], error) {
	st.blinkCounter++

	if action, ok := keybind.ReadInput(world.Resources.Input, lookAroundBindings); ok {
		return st.doAction(world, action)
	}

	return st.ConsumeTransition(), nil
}

// lookAroundBindings は見回しモードの束縛表。矢印でカーソルを動かし、Esc で閉じる
var lookAroundBindings = []keybind.Binding{
	{Key: ebiten.KeyEscape, Action: inputmapper.ActionCloseMenu},
	{Key: ebiten.KeyUp, Action: ActionMoveNorth},
	{Key: ebiten.KeyDown, Action: ActionMoveSouth},
	{Key: ebiten.KeyLeft, Action: ActionMoveWest},
	{Key: ebiten.KeyRight, Action: ActionMoveEast},
}

// Draw はステートの描画処理
func (st *LookAroundState) Draw(world w.World, screen *ebiten.Image) error {
	// カーソルを描画
	if err := st.drawCursor(world, screen); err != nil {
		return err
	}

	// タイル情報パネルを描画
	return st.drawInfoPanel(world, screen)
}

// doAction はActionIDを実行する
func (st *LookAroundState) doAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionCloseMenu:
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case ActionMoveNorth:
		st.moveCursor(world, gc.DirectionUp)
	case ActionMoveSouth:
		st.moveCursor(world, gc.DirectionDown)
	case ActionMoveWest:
		st.moveCursor(world, gc.DirectionLeft)
	case ActionMoveEast:
		st.moveCursor(world, gc.DirectionRight)
	default:
		return es.Transition[w.World]{}, fmt.Errorf("unsupported action: %s", action)
	}

	return st.ConsumeTransition(), nil
}

// moveCursor はカーソルを押した向きへ1マス動かす
func (st *LookAroundState) moveCursor(world w.World, base gc.Direction) {
	next := st.cursor.Add(base.GetDelta())

	field := query.GetCurrentStageField(world)
	if field == nil {
		return
	}
	level := field.Level
	if next.X >= 0 && next.X < level.TileWidth && next.Y >= 0 && next.Y < level.TileHeight {
		st.cursor = next
	}
}

// cursorFrameWidth はカーソル枠の線の太さ
const cursorFrameWidth = 3

// drawCursor はカーソルの枠をタイルの四隅に合わせて描画する
func (st *LookAroundState) drawCursor(world w.World, screen *ebiten.Image) error {
	projector, err := tileview.WorldProjector(world)
	if err != nil {
		return err
	}
	corners := projector.TileCorners(st.cursor)

	cursorColor := theme.CursorLook
	// 点滅エフェクト: アルファ値を変化させる。アニメーション無効時は固定値
	if !world.Resources.Config.DisableAnimation {
		cursorColor = hud.ScaleAlpha(cursorColor, 0.6+0.4*math.Sin(float64(st.blinkCounter)*0.15))
	}
	hud.TileFrame(screen, corners, cursorFrameWidth, cursorColor)
	return nil
}

// drawInfoPanel はタイル情報パネルを描画する
func (st *LookAroundState) drawInfoPanel(world w.World, screen *ebiten.Image) error {
	face := world.Resources.UIResources.Text.BodyFace

	const panelHeight = 200
	panel := hud.NewInfoPanel(uicore.NewEbitenCanvas(screen), hud.Chrome{}, face, screen.Bounds().Dx(), panelHeight)
	drawText := panel.Line

	// 座標表示
	drawText(fmt.Sprintf("%s: %s", query.T(world, "Coord"), st.cursor))
	panel.Gap(5)

	// 視界内かどうかをチェック
	playerEntity, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	playerGrid := world.Components.GridElement.Get(playerEntity)
	inVision := query.IsInVision(world, playerGrid.Coord, st.cursor)

	if !inVision {
		drawText(query.T(world, "Darkness"))
		return nil
	}

	// タイル上のエンティティを取得
	entities := query.GetEntitiesAt(world, st.cursor.X, st.cursor.Y)

	if len(entities) == 0 {
		drawText(query.T(world, "Nothing here"))
	} else {
		// 床の同一スタックは1行に束ね、拾得メニューと見え方を揃える
		for _, stack := range query.GroupStacks(world, entities) {
			st.drawEntityInfo(world, stack.Rep, stack.Count, drawText)
		}
	}

	// 移動コストを表示
	st.drawPassCost(world, entities, panel)

	// タイルの環境属性を表示する
	st.drawTileEnvironment(world, entities, panel)

	panel.SeekBottom(30)
	drawText(query.T(world, "Arrows: Move  Esc: Close"))

	return nil
}

// drawEntityInfo はエンティティ情報を描画する。個数は束ねた結果を呼び出し側が渡す
func (st *LookAroundState) drawEntityInfo(world w.World, entity ecs.Entity, count int, drawText func(string)) {
	name := query.ItemLabel(world, entity, count)

	cat, ok := world.Components.CategoryOf(gc.FieldLookCategoryKey, entity)
	if !ok {
		// 壁などは名前だけ表示する
		if name != "" {
			drawText(name)
		}
		return
	}

	typeStr := fmt.Sprintf("[%s]", query.T(world, i18n.Msgid(cat)))
	if name != "" {
		drawText(fmt.Sprintf("%s %s", typeStr, name))
	} else {
		drawText(typeStr)
	}

	// HPを持つエンティティはHP表示
	if world.Components.HP.Has(entity) {
		hp := world.Components.HP.Get(entity)
		label := query.T(world, "HP")
		if world.Components.Prop.Has(entity) {
			label = query.T(world, "Durability")
		}
		drawText(fmt.Sprintf("  %s: %d/%d", label, hp.Current, hp.Max))
	}
	if line, ok := hardnessLine(world, entity); ok {
		drawText("  " + line)
	}
	if line, ok := toolRequiredLine(world, entity); ok {
		drawText("  " + line)
	}
	for _, line := range partLines(world, entity) {
		drawText("  " + line)
	}
}

// partLines は乗り物の部品なら、耐久の行と、取り替えと溶接に要る物ごとに満たしたかの印を付けた行を返す。
// 印は gameaction.ReplaceCheck と gameaction.WeldCheck の判定で、直すときのゲートと同じ値を見る
func partLines(world w.World, entity ecs.Entity) []string {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return nil
	}
	replace, ok := gameaction.ReplaceCheck(world, player, entity)
	if !ok {
		return nil
	}
	charge := world.Components.Charge.Get(entity)
	out := []string{fmt.Sprintf("%s: %d/%d", query.T(world, "Durability"), charge.Current, charge.Max)}
	_, spare := query.SparePart(world, player, entity)
	out = append(out, query.T(world, "Replace:"), markLine(spare, query.T(world, "Spare %s", query.GetEntityName(entity, world))))
	for _, line := range replace.Lines(world) {
		out = append(out, markLine(line.Met, line.Label))
	}
	if weld, ok := gameaction.WeldCheck(world, player, entity); ok {
		out = append(out, query.T(world, "Weld:"))
		for _, line := range weld.Lines(world) {
			out = append(out, markLine(line.Met, line.Label))
		}
	}
	return out
}

// markLine は満たしたかの印を付けた、字下げした行を返す
func markLine(met bool, label string) string {
	mark := consts.IconClose
	if met {
		mark = consts.IconCheck
	}
	return fmt.Sprintf("  %s %s", mark, label)
}

// hardnessLine は prop が硬さを持つとき、その値の行を返す
func hardnessLine(world w.World, entity ecs.Entity) (string, bool) {
	h := query.PropHardness(world, entity)
	if h == 0 {
		return "", false
	}
	return fmt.Sprintf("%s: %d", query.T(world, "Hardness"), h), true
}

// toolRequiredLine は prop の分解定義が合う道具を要るとき、その説明の行を返す
func toolRequiredLine(world w.World, entity ecs.Entity) (string, bool) {
	id, ok := query.PropIDOf(world, entity)
	if !ok {
		return "", false
	}
	def, ok := raw.FindDisassembly(world.Resources.RawMaster, id)
	if !ok || !raw.ToolRequired(def) {
		return "", false
	}
	// 道具が必須なら分類を持つことは raw の検証が保証する
	category := query.T(world, raw.ToolCategoryName(world.Resources.RawMaster, *def.ToolCategory))
	return query.T(world, "Breaks only with a tool: %s", category), true
}

// drawPassCost は移動コストを描画する
func (st *LookAroundState) drawPassCost(world w.World, entities []ecs.Entity, panel *hud.InfoPanel) {
	blocked := false
	totalAdd := 0
	for _, entity := range entities {
		if world.Components.Dead.Has(entity) || !world.Components.Passage.Has(entity) {
			continue
		}
		passage := world.Components.Passage.Get(entity)
		if passage.Passable {
			totalAdd += passage.Cost
		} else {
			blocked = true
		}
	}
	panel.Gap(5)
	if blocked {
		panel.Line(query.T(world, "Move cost") + ": " + query.T(world, "Impassable"))
	} else {
		cost := consts.StandardActionCost + totalAdd
		panel.Line(fmt.Sprintf("%s: %d", query.T(world, "Move cost"), cost))
	}
}

// drawTileEnvironment はタイルの環境属性を描画する
func (st *LookAroundState) drawTileEnvironment(world w.World, entities []ecs.Entity, panel *hud.InfoPanel) {
	for _, entity := range entities {
		if world.Components.TileEnvironment.Has(entity) {
			temp := world.Components.TileEnvironment.Get(entity)
			panel.Gap(5)
			defs := world.Resources.TileEnvDefs
			panel.Line(fmt.Sprintf("%s: %+d", query.T(world, "Temperature modifier"), defs.TempModifier(*temp)))
			// Shelter は加算℃でなく世界温度の緩和度なので、数値でなく囲われの度合いの名前だけ示す
			if defs.Covered(temp.Shelter) {
				panel.Line("  " + query.ShelterName(world, temp.Shelter))
			}
			if v := defs.Water[temp.Water]; v != 0 {
				panel.Line(fmt.Sprintf("  %s: %+d", query.T(world, "Waterside"), v))
			}
			if v := defs.Foliage[temp.Foliage]; v != 0 {
				panel.Line(fmt.Sprintf("  %s: %+d", query.T(world, "Foliage"), v))
			}
			return
		}
	}
}
