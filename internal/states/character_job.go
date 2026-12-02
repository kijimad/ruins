package states

import (
	"fmt"

	"github.com/kijimaD/ruins/internal/i18n"

	"github.com/hajimehoshi/ebiten/v2"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/menuloop"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	"github.com/kijimaD/ruins/internal/widgets/uiresource"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/gameaction"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
)

// CharacterJobState はキャラクター職業選択画面のステート
type CharacterJobState struct {
	es.BaseState[w.World]
	screen     *menuloop.Screen[JobMenuProps]
	playerName string // TODO: どうにかする。キャラメイクは複数のstateで構成され、前の決定事項を保持する必要がある...
}

// NewCharacterJobState は職業選択ステートのファクトリを返す
func NewCharacterJobState(playerName string) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return &CharacterJobState{
			playerName: playerName,
		}, nil
	}
}

// State interface ================

var _ es.State[w.World] = &CharacterJobState{}

// OnStart はステート開始時の処理を行う
func (st *CharacterJobState) OnStart(_ w.World) error {
	st.screen = menuloop.NewScreen[JobMenuProps](st)
	return nil
}

// Update はゲームステートの更新処理を行う
func (st *CharacterJobState) Update(world w.World) (es.Transition[w.World], error) {
	return st.screen.Update(world)
}

// Draw はスクリーンに描画する
func (st *CharacterJobState) Draw(_ w.World, screen *ebiten.Image) error {
	screen.Fill(theme.ScreenBackground)
	st.screen.Draw(screen)
	return nil
}

// DoAction はActionを実行する
func (st *CharacterJobState) DoAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	switch action {
	case inputmapper.ActionMenuCancel, inputmapper.ActionCloseMenu:
		return es.Transition[w.World]{Type: es.TransPop}, nil
	case inputmapper.ActionMenuSelect:
		return st.handleSelection(world)
	default:
		return es.Transition[w.World]{}, fmt.Errorf("characterJob: unsupported action: %s", action)
	}
}

// ================
// Props
// ================

// JobMenuProps は職業選択メニューのProps
type JobMenuProps struct {
	Items []jobMenuItem
}

// jobMenuItem は職業メニューの項目
type jobMenuItem struct {
	Profession rawschema.Profession
}

// Fetch は世界から表示 props を構築する。menuloop.Model の Model 部にあたる
func (st *CharacterJobState) Fetch(world w.World) (JobMenuProps, error) {
	professions := raw.PtrSlice(world.Resources.RawMaster.Professions)
	items := make([]jobMenuItem, 0, len(professions))
	for i := range professions {
		if professions[i].Debug != nil && *professions[i].Debug && !world.Resources.Config.Debug {
			continue
		}
		items = append(items, jobMenuItem{Profession: professions[i]})
	}
	return JobMenuProps{Items: items}, nil
}

// Menu は一覧の構成を返す。menuloop.Model の Menu 部にあたる
func (st *CharacterJobState) Menu(props JobMenuProps) menuloop.MenuConfig {
	return menuloop.MenuConfig{Key: "job", TabCount: 1, ItemCounts: []int{len(props.Items)}}
}

func (st *CharacterJobState) handleSelection(world w.World) (es.Transition[w.World], error) {
	props := st.screen.Props()
	itemIndex := st.screen.Selection().ItemIndex
	if itemIndex >= len(props.Items) {
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}

	prof := props.Items[itemIndex].Profession

	// 既存プレイヤーがいれば削除する
	if existing, err := query.GetPlayerEntity(world); err == nil {
		world.ECS.RemoveEntity(existing)
	}

	memberID, err := raw.PlayerMemberID(world.Resources.RawMaster)
	if err != nil {
		return es.Transition[w.World]{}, err
	}
	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, memberID)
	if err != nil {
		return es.Transition[w.World]{}, fmt.Errorf("failed to spawn player: %w", err)
	}
	if err := gameaction.ApplyProfession(world, player, prof); err != nil {
		return es.Transition[w.World]{}, fmt.Errorf("failed to apply profession: %w", err)
	}

	// プレイヤー名を上書き
	name := world.Components.Name.Get(player)
	name.Custom = st.playerName

	// 操作ガイドを表示する
	gamelog.New(query.GetGameLog(world)).Markup(gamelog.Tag("system", query.T(world, "Arrows: Move."))).Log()
	gamelog.New(query.GetGameLog(world)).Markup(gamelog.Tag("system", query.T(world, "M key: Open base menu."))).Log()
	gamelog.New(query.GetGameLog(world)).Markup(gamelog.Tag("system", query.T(world, "Space key: Open action menu."))).Log()

	st.SetTransition(es.Transition[w.World]{
		Type:          es.TransReplace,
		NewStateFuncs: []es.StateFactory[w.World]{NewLoadingState(newGameOverworldState(world))},
	})

	return st.ConsumeTransition(), nil
}

// ================
// View
// ================

// ViewUI は見出し・左の職業一覧・右の詳細パネル・下の説明を左右2枠の画面へ載せる。
func (st *CharacterJobState) ViewUI(world w.World, props JobMenuProps, cursor menuloop.Selection, res uiresource.UIResources) uicore.Drawable {
	itemIndex := cursor.ItemIndex

	rows := make([]menuframe.Row, len(props.Items))
	for i := range props.Items {
		rows[i] = menuframe.Row{Cells: styled.TextCells(query.T(world, i18n.Msgid(props.Items[i].Profession.Name)))}
	}
	list := menuframe.SplitList(itemIndex, rows, res)
	detail := menuframe.PanelBox(res, buildJobDetailRowsUI(world, props, itemIndex, res.Text.BodyFace)...)

	description := ""
	if itemIndex < len(props.Items) {
		description = query.T(world, i18n.Msgid(props.Items[itemIndex].Profession.Description))
	}
	return menuframe.SplitScreen(world, res, query.T(world, "Profession"), list, detail, description, keybind.HelpHint(query.Translator(world)))
}

// buildJobDetailRowsUI は装備・所持品・スキルの見出しと行を返す。
func buildJobDetailRowsUI(world w.World, props JobMenuProps, itemIndex int, face text.Face) []uicore.Drawable {
	if itemIndex >= len(props.Items) {
		return nil
	}
	prof := props.Items[itemIndex].Profession
	var items []uicore.Drawable
	section := func(title string) {
		items = append(items, uicore.NewText(title, face, theme.TextSecondary))
	}
	line := func(s string) {
		items = append(items, uicore.NewText(s, face, theme.TextPrimary))
	}
	if len(prof.Equips) > 0 {
		section(query.T(world, "Equipment"))
		for _, equip := range prof.Equips {
			slotLabel := string(equip.Slot)
			if slot, ok := gc.ParseEquipmentSlot(equip.Slot); ok {
				slotLabel = query.T(world, slot.Name())
			}
			line(fmt.Sprintf(" %s %s", slotLabel, query.T(world, raw.ItemName(world.Resources.RawMaster, equip.Name))))
		}
	}
	if len(prof.Items) > 0 {
		section(query.T(world, "Items"))
		for _, item := range prof.Items {
			line(fmt.Sprintf(" %s x%d", query.T(world, raw.ItemName(world.Resources.RawMaster, item.Name)), item.Count))
		}
	}
	if profSkills := raw.PtrSlice(prof.Skills); len(profSkills) > 0 {
		section(query.T(world, "Skills"))
		for _, skill := range profSkills {
			line(fmt.Sprintf(" %s Lv.%d", query.SkillName(world, skill.Id), skill.Value))
		}
	}
	return items
}
