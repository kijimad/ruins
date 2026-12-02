package states

import (
	"fmt"

	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/menuloop"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/styled"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	"github.com/kijimaD/ruins/internal/widgets/uiresource"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// キャラクター情報の読み取り専用タブ、能力・スキル・効果・健康・基本、の構築を担う。
// 装備タブと同じ CharacterState が持ち、装備の編集フローと1画面に統合する。

// 読み取り専用タブの ID
const (
	tabAbilities = "abilities"
	tabSkills    = "skills"
	tabEffects   = "effects"
	tabHealth    = "health"
	tabBasic     = "basic"
)

type statusTabData struct {
	ID    string
	Label string
	Items []statusItemData
}

type statusItemData struct {
	// Label は行の表示ラベル
	Label string
	// Value は行の右に出す値。数値や倍率の文字列
	Value string
	// Modifier は能力値への補正表示。装備やバフによる増減を +N 形式で持つ
	Modifier string
	// Description は詳細モーダルやヘッダーの説明文
	Description string
	// IsHeader はカテゴリヘッダー行かどうか。真なら選択不可の見出し
	IsHeader bool
	// Indent は menuframe.Row.Indent へ渡す字下げの段数
	Indent int
	// BodyPart は健康タブの症状エントリが属する部位
	BodyPart gc.BodyPart
	// Condition は症状エントリが指す不調の実体。保存不調も導出不調も同じ形で載せる。症状でない行は nil
	Condition *gc.HealthCondition
	// Details は詳細モーダルに表示する内訳
	Details []statusDetailRow
}

type statusDetailRow struct {
	Label string
	Value string
}

// fetchInfoTabs は能力・スキル・効果・健康・基本の読み取り専用タブを構築する
func (st *CharacterState) fetchInfoTabs(world w.World, player ecs.Entity) []statusTabData {
	professionName := ""
	if query.AliveHas(world, world.Components.Profession, player) {
		profComp := world.Components.Profession.Get(player)
		if prof, err := raw.GetProfession(world.Resources.RawMaster, profComp.ID); err == nil {
			professionName = query.T(world, i18n.Msgid(prof.Name))
		}
	}

	return []statusTabData{
		{ID: tabAbilities, Label: query.T(world, "Abilities"), Items: st.createAbilityItems(world, player)},
		{ID: tabSkills, Label: query.T(world, "Skills"), Items: st.createSkillItems(world, player)},
		{ID: tabEffects, Label: query.T(world, "Effects"), Items: st.createEffectItems(world, player)},
		{ID: tabHealth, Label: query.T(world, "Health"), Items: st.createHealthItems(world, player)},
		{ID: tabBasic, Label: query.T(world, "Basic"), Items: st.createBasicItems(world, player, professionName)},
	}
}

func (st *CharacterState) createBasicItems(world w.World, playerEntity ecs.Entity, professionName string) []statusItemData {
	items := []statusItemData{}

	if professionName != "" {
		items = append(items, statusItemData{Label: query.T(world, "Profession"), Value: professionName, Description: query.T(world, "Profession")})
	}
	if query.AliveHas(world, world.Components.HP, playerEntity) {
		hp := world.Components.HP.Get(playerEntity)
		items = append(items, statusItemData{Label: query.T(world, "HP"), Value: fmt.Sprintf("%d", hp.Max), Description: query.T(world, "HP. You die at 0")})
	}
	if query.AliveHas(world, world.Components.WeightCapacity, playerEntity) {
		cw := world.Components.WeightCapacity.Get(playerEntity)
		items = append(items, statusItemData{Label: query.T(world, "Max weight"), Value: cw.Max.KgString(), Description: query.T(world, "Maximum weight you can carry")})
	}
	if query.AliveHas(world, world.Components.Hunger, playerEntity) {
		hunger := world.Components.Hunger.Get(playerEntity)
		// 空腹は量から導出した意識低下として命中・速度・回復へ効く。段階を値に出し、効き目は
		// Effects タブの意識と各出力に出る
		items = append(items, statusItemData{
			Label:       query.T(world, "Hunger"),
			Value:       query.HungerName(world, hunger.GetLevel(world.Resources.NeedDefs)),
			Description: query.T(world, "Hunger. High hunger hinders actions and recovery"),
		})
	}
	// 疲労は空腹と並ぶ生理値。量から導出した意識低下として命中・速度・回復へ効く
	if query.AliveHas(world, world.Components.Fatigue, playerEntity) {
		fatigue := world.Components.Fatigue.Get(playerEntity)
		items = append(items, statusItemData{
			Label:       query.T(world, "Fatigue"),
			Value:       query.FatigueName(world, fatigue.GetLevel(world.Resources.NeedDefs)),
			Description: query.T(world, "Fatigue. High fatigue hinders actions and recovery"),
		})
	}
	return items
}

func (st *CharacterState) createAbilityItems(world w.World, playerEntity ecs.Entity) []statusItemData {
	items := []statusItemData{}
	if query.AliveHas(world, world.Components.Abilities, playerEntity) {
		abils := world.Components.Abilities.Get(playerEntity)
		items = append(items,
			statusItemData{Label: query.T(world, "Vitality"), Value: fmt.Sprintf("%d", abils.Vitality.Total), Modifier: fmt.Sprintf("(%+d)", abils.Vitality.Modifier), Description: query.T(world, "Vitality. Affects max HP and SP")},
			statusItemData{Label: query.T(world, "Strength"), Value: fmt.Sprintf("%d", abils.Strength.Total), Modifier: fmt.Sprintf("(%+d)", abils.Strength.Modifier), Description: query.T(world, "Strength. Affects melee attack damage")},
			statusItemData{Label: query.T(world, "Sensation"), Value: fmt.Sprintf("%d", abils.Sensation.Total), Modifier: fmt.Sprintf("(%+d)", abils.Sensation.Modifier), Description: query.T(world, "Sensation. Affects ranged attack damage")},
			statusItemData{Label: query.T(world, "Dexterity"), Value: fmt.Sprintf("%d", abils.Dexterity.Total), Modifier: fmt.Sprintf("(%+d)", abils.Dexterity.Modifier), Description: query.T(world, "Dexterity. Affects accuracy")},
			statusItemData{Label: query.T(world, "Agility"), Value: fmt.Sprintf("%d", abils.Agility.Total), Modifier: fmt.Sprintf("(%+d)", abils.Agility.Modifier), Description: query.T(world, "Agility. Affects evasion and action speed")},
			statusItemData{Label: query.T(world, "Defense"), Value: fmt.Sprintf("%d", abils.Defense.Total), Modifier: fmt.Sprintf("(%+d)", abils.Defense.Modifier), Description: query.T(world, "Defense. Reduces damage taken")},
		)
	}
	return items
}

// indentUnderHeaders は見出し以外の行を1段字下げして、カテゴリ配下のエントリを見出しと
// 見分けやすくする。見出しと子が交互に並ぶタブでだけ呼ぶ。
func indentUnderHeaders(items []statusItemData) []statusItemData {
	for i := range items {
		if !items[i].IsHeader {
			items[i].Indent = 1
		}
	}
	return items
}

func (st *CharacterState) createSkillItems(world w.World, playerEntity ecs.Entity) []statusItemData {
	items := []statusItemData{}
	if !query.AliveHas(world, world.Components.Skills, playerEntity) {
		return items
	}
	skills := world.Components.Skills.Get(playerEntity)
	for _, cat := range world.Resources.SkillDefs.Categories {
		items = append(items, statusItemData{Label: query.T(world, cat.Name), IsHeader: true, Description: query.T(world, "%s category skills", query.T(world, cat.Name))})
		for _, id := range cat.IDs {
			s := skills.Get(id)
			expFrac := 0
			if s.Exp.Max > 0 {
				expFrac = s.Exp.Current * 1000 / s.Exp.Max
			}
			info := world.Resources.SkillDefs.Skills[id]
			items = append(items, statusItemData{
				Label:       query.T(world, info.Name),
				Value:       fmt.Sprintf("%d.%03d", s.Value, expFrac),
				Description: query.T(world, info.Summary),
				Details: []statusDetailRow{
					{Label: query.T(world, "Gained by"), Value: query.T(world, info.GainedBy)},
					{Label: query.T(world, "Effect"), Value: query.T(world, info.Effect)},
				},
			})
		}
	}
	return indentUnderHeaders(items)
}

func (st *CharacterState) createEffectItems(world w.World, playerEntity ecs.Entity) []statusItemData {
	items := []statusItemData{}
	if !world.ECS.Alive(playerEntity) {
		return items
	}
	val := func(key rawschema.ProficiencyId) string {
		return fmt.Sprintf("%d%%", query.ProficiencyValue(world, playerEntity, key))
	}
	details := func(key rawschema.ProficiencyId) []statusDetailRow {
		return sourceToDetails(world, query.ProficiencySources(world, playerEntity, key))
	}
	// 実効身体機能。怪我・病気に加え疲労・空腹の意識低下を畳んだ値
	bodyFuncs := query.EffectiveBodyFuncs(world, playerEntity)

	items = append(items, statusItemData{Label: query.T(world, "Combat"), IsHeader: true, Description: query.T(world, "Combat effects")})
	weapons := world.Resources.SkillDefs.Weapons
	for _, w := range weapons {
		name := query.SkillName(world, w.Skill)
		items = append(items, statusItemData{Label: query.T(world, "%s attack power", name), Value: val(w.Damage), Description: query.T(world, "%s weapon damage multiplier", name), Details: details(w.Damage)})
	}
	for _, w := range weapons {
		name := query.SkillName(world, w.Skill)
		items = append(items, statusItemData{Label: query.T(world, "%s accuracy", name), Value: val(w.Accuracy), Description: query.T(world, "%s weapon accuracy multiplier", name), Details: details(w.Accuracy)})
	}
	for _, r := range world.Resources.SkillDefs.Resists {
		name := query.T(world, gc.ElementName(r.Element))
		items = append(items, statusItemData{Label: query.T(world, "%s resistance", name), Value: val(r.Proficiency), Description: query.T(world, "%s element damage multiplier. Lower reduces more", name), Details: details(r.Proficiency)})
	}

	// 血液量が危険域まで落ちると失血で HP が減る。一覧は % だけにし、減少量は詳細モーダルの内訳に出す
	bloodDesc := query.T(world, "Blood volume. Bleeding and severe conditions lower it")
	var bloodDetails []statusDetailRow
	if world.Components.HealthStatus.Has(playerEntity) {
		if drain, _ := world.Components.HealthStatus.Get(playerEntity).BloodLossHPDrain(world.Resources.ConditionDefs); drain > 0 {
			bloodDesc = query.T(world, "Critically low. Bleeding out and losing HP")
			bloodDetails = []statusDetailRow{{Label: query.T(world, "HP loss"), Value: fmt.Sprintf("-%d", drain)}}
		}
	}

	items = append(items, statusItemData{Label: query.T(world, "Body function"), IsHeader: true, Description: query.T(world, "Body capacities lowered by injuries, illness, hunger and fatigue")})
	items = append(items,
		statusItemData{Label: query.T(world, "Pain"), Value: fmt.Sprintf("%d%%", bodyFuncs.Pain), Description: query.T(world, "Pain from conditions. Lowers consciousness")},
		statusItemData{Label: query.T(world, "Blood"), Value: fmt.Sprintf("%d%%", bodyFuncs.Blood), Description: bloodDesc, Details: bloodDetails},
		statusItemData{Label: query.T(world, "Consciousness"), Value: fmt.Sprintf("%d%%", bodyFuncs.Consciousness), Description: query.T(world, "Overall alertness. Pain, illness, hunger and fatigue lower it. It slows actions"), Details: consciousnessDrops(world, playerEntity)},
		statusItemData{Label: query.T(world, "Manipulation"), Value: fmt.Sprintf("%d%%", bodyFuncs.Manipulation), Description: query.T(world, "Affects melee accuracy and crafting"), Details: limbDrops(world, playerEntity, bodyFuncs, gc.BodyFuncManipulation)},
		statusItemData{Label: query.T(world, "Moving"), Value: fmt.Sprintf("%d%%", bodyFuncs.Moving), Description: query.T(world, "Affects move speed"), Details: limbDrops(world, playerEntity, bodyFuncs, gc.BodyFuncMoving)},
		statusItemData{Label: query.T(world, "Sight"), Value: fmt.Sprintf("%d%%", bodyFuncs.Sight), Description: query.T(world, "Affects ranged accuracy and vision"), Details: limbDrops(world, playerEntity, bodyFuncs, gc.BodyFuncSight)},
		statusItemData{Label: query.T(world, "Metabolism"), Value: fmt.Sprintf("%d%%", bodyFuncs.Metabolism), Description: query.T(world, "Affects recovery speed. Hunger and fatigue lower it"), Details: fatigueHungerDrops(world, playerEntity)},
	)

	items = append(items, statusItemData{Label: query.T(world, "Survival"), IsHeader: true, Description: query.T(world, "Survival effects")})
	items = append(items,
		statusItemData{Label: query.T(world, "Hypothermia progress"), Value: val(rawschema.ProficiencyIdColdProgress), Description: query.T(world, "Hypothermia progress rate. Lower is slower"), Details: details(rawschema.ProficiencyIdColdProgress)},
		statusItemData{Label: query.T(world, "Hunger progress"), Value: val(rawschema.ProficiencyIdHungerProgress), Description: query.T(world, "Hunger progress rate. Lower is slower"), Details: details(rawschema.ProficiencyIdHungerProgress)},
		statusItemData{Label: query.T(world, "Healing effect"), Value: val(rawschema.ProficiencyIdHealingEffect), Description: query.T(world, "Healing item effect multiplier. Higher heals more"), Details: details(rawschema.ProficiencyIdHealingEffect)},
		statusItemData{Label: query.T(world, "Recovery"), Value: fmt.Sprintf("%d%%", query.Metabolism(world, playerEntity)), Description: query.T(world, "Natural recovery speed. VIT and sleep raise it, hunger and fatigue lower it"), Details: sourceToDetails(world, query.RecoverySources(world, playerEntity))},
	)

	items = append(items, statusItemData{Label: query.T(world, "Action"), IsHeader: true, Description: query.T(world, "Action effects")})
	items = append(items,
		statusItemData{Label: query.T(world, "Move speed"), Value: val(rawschema.ProficiencyIdMoveCost), Description: query.T(world, "AP cost multiplier when moving. Lower moves with less AP"), Details: details(rawschema.ProficiencyIdMoveCost)},
		statusItemData{Label: query.T(world, "Discovery"), Value: val(rawschema.ProficiencyIdExploration), Description: query.T(world, "Item discovery rate multiplier. Higher finds more"), Details: details(rawschema.ProficiencyIdExploration)},
		statusItemData{Label: query.T(world, "Detection"), Value: val(rawschema.ProficiencyIdEnemyVision), Description: query.T(world, "Enemy detection distance multiplier. Lower is harder to find"), Details: details(rawschema.ProficiencyIdEnemyVision)},
		statusItemData{Label: query.T(world, "Night vision"), Value: val(rawschema.ProficiencyIdNightVision), Description: query.T(world, "Vision multiplier in dark. Higher sees more"), Details: details(rawschema.ProficiencyIdNightVision)},
	)

	items = append(items, statusItemData{Label: query.T(world, "Production"), IsHeader: true, Description: query.T(world, "Production and trade effects")})
	items = append(items,
		statusItemData{Label: query.T(world, "Material cost"), Value: val(rawschema.ProficiencyIdCraftCost), Description: query.T(world, "Material consumption multiplier when crafting. Lower saves materials"), Details: details(rawschema.ProficiencyIdCraftCost)},
		statusItemData{Label: query.T(world, "Craft quality"), Value: val(rawschema.ProficiencyIdSmithQuality), Description: query.T(world, "Quality multiplier when crafting. Higher makes better goods"), Details: details(rawschema.ProficiencyIdSmithQuality)},
		statusItemData{Label: query.T(world, "Buy price"), Value: val(rawschema.ProficiencyIdBuyPrice), Description: query.T(world, "Purchase price multiplier. Lower buys cheaper"), Details: details(rawschema.ProficiencyIdBuyPrice)},
		statusItemData{Label: query.T(world, "Sell price"), Value: val(rawschema.ProficiencyIdSellPrice), Description: query.T(world, "Sell price multiplier. Higher sells higher"), Details: details(rawschema.ProficiencyIdSellPrice)},
		statusItemData{Label: query.T(world, "Max weight"), Value: val(rawschema.ProficiencyIdMaxWeight), Description: query.T(world, "Max carry weight multiplier"), Details: details(rawschema.ProficiencyIdMaxWeight)},
		statusItemData{Label: query.T(world, "Max load"), Value: val(rawschema.ProficiencyIdHeavyArmor), Description: query.T(world, "Max load multiplier"), Details: details(rawschema.ProficiencyIdHeavyArmor)},
	)
	return indentUnderHeaders(items)
}

// translatedConditionName は不調の種類名を訳して返す。重症度は進行度%で表すため名前に付けない
func translatedConditionName(world w.World, ct gc.ConditionType) string {
	return query.ConditionName(world, ct)
}

// treatmentStatus は不調の治療状態を表す。未治療か、治療済みならその質を出す
func treatmentStatus(world w.World, cond gc.HealthCondition) string {
	if cond.TendQuality <= 0 {
		return query.T(world, "Untreated")
	}
	return fmt.Sprintf("%s %d%%", query.T(world, "Tended"), int(cond.TendQuality))
}

func (st *CharacterState) createHealthItems(world w.World, playerEntity ecs.Entity) []statusItemData {
	var items []statusItemData
	var hs *gc.HealthStatus
	if query.AliveHas(world, world.Components.HealthStatus, playerEntity) {
		hs = world.Components.HealthStatus.Get(playerEntity)
	}
	for i := range int(gc.BodyPartCount) {
		part := gc.BodyPart(i)
		// 部位はカテゴリ見出し。カーソルは見出しを飛ばす
		items = append(items, statusItemData{Label: query.BodyPartName(world, part), IsHeader: true, BodyPart: part})

		var conds []gc.HealthCondition
		if hs != nil {
			conds = append(conds, hs.Parts[i].Conditions...)
		}
		// 全身は過労・栄養失調の受け皿。量から組み立てた不調を怪我と同じ列に並べる
		if part == gc.BodyPartWholeBody {
			conds = append(conds, query.DerivedConditions(world, playerEntity)...)
		}
		if len(conds) == 0 {
			// 症状の無い部位は健康の1エントリを置く。見出しと区別するため字下げする
			items = append(items, statusItemData{Label: query.T(world, "Normal"), BodyPart: part})
			continue
		}
		// 症状ごとに1エントリ。見出しと区別するため字下げする
		for _, cond := range conds {
			// 各行が自分の不調を指すよう反復ごとにコピーを確保する
			c := cond
			// 過労・栄養失調は Timer を持たず量から導出される。進行度でなく重症度を出し、治療状態は付けない
			if world.Resources.ConditionDefs.IsDerived(cond.Type) {
				items = append(items, statusItemData{
					Label:     translatedConditionName(world, cond.Type),
					Value:     query.T(world, cond.Severity.Name()),
					BodyPart:  part,
					Condition: &c,
				})
				continue
			}
			// 怪我・病気は名前の右に治療状態、値に進行度を出す
			name := translatedConditionName(world, cond.Type) + "  " + treatmentStatus(world, cond)
			items = append(items, statusItemData{
				Label:     name,
				Value:     fmt.Sprintf("%d%%", int(cond.Timer)),
				BodyPart:  part,
				Condition: &c,
			})
		}
	}
	return indentUnderHeaders(items)
}

// sourceToDetails はProficiencySourceのスライスから内訳表示用の行を生成する。変化量が0のソースは表示しない。
// 計算側は事実だけを持つので、ラベルの整形と翻訳はここで行う
func sourceToDetails(world w.World, srcs []gc.ProficiencySource) []statusDetailRow {
	var rows []statusDetailRow
	for _, s := range srcs {
		if s.Value == 0 {
			continue
		}
		rows = append(rows, statusDetailRow{Label: sourceLabel(world, s), Value: fmt.Sprintf("%+d%%", s.Value)})
	}
	return rows
}

// fatigueHungerDrops は過労・栄養失調による低下ぶんを内訳にする。意識と代謝の両方がこの低下を受ける
func fatigueHungerDrops(world w.World, playerEntity ecs.Entity) []statusDetailRow {
	var rows []statusDetailRow
	for _, c := range query.DerivedConditions(world, playerEntity) {
		if _, _, drop := world.Resources.ConditionDefs.BodyFuncImpact(&c, gc.BodyPartWholeBody); drop != 0 {
			rows = append(rows, statusDetailRow{Label: query.ConditionName(world, c.Type), Value: fmt.Sprintf("-%d%%", drop)})
		}
	}
	return rows
}

// consciousnessDrops は意識の低下要因を内訳にする。怪我・病気・痛みは不調から、疲労・空腹は量から。
// 行の合計は意識の低下ぶんに一致する
func consciousnessDrops(world w.World, playerEntity ecs.Entity) []statusDetailRow {
	var rows []statusDetailRow
	if query.AliveHas(world, world.Components.HealthStatus, playerEntity) {
		systemic, pain := world.Components.HealthStatus.Get(playerEntity).ConsciousnessDrops(world.Resources.ConditionDefs)
		if systemic != 0 {
			rows = append(rows, statusDetailRow{Label: query.T(world, "Injury and illness"), Value: fmt.Sprintf("-%d%%", systemic)})
		}
		if pain != 0 {
			rows = append(rows, statusDetailRow{Label: query.T(world, "Pain"), Value: fmt.Sprintf("-%d%%", pain)})
		}
	}
	return append(rows, fatigueHungerDrops(world, playerEntity)...)
}

// limbDrops は局所身体機能の低下要因を内訳にする。局所の怪我と、意識を全体乗数で掛けた減少を分けて出す。
// 意識の行を開けば疲労・空腹・痛みまで辿れる。行の合計は局所機能の値と一致する
func limbDrops(world w.World, playerEntity ecs.Entity, bodyFuncs gc.BodyFuncs, bf gc.BodyFuncKind) []statusDetailRow {
	local := 0
	if query.AliveHas(world, world.Components.HealthStatus, playerEntity) {
		local = world.Components.HealthStatus.Get(playerEntity).LocalDrop(world.Resources.ConditionDefs, bf)
	}
	var rows []statusDetailRow
	if local != 0 {
		rows = append(rows, statusDetailRow{Label: query.T(world, "Injury and illness"), Value: fmt.Sprintf("%+d%%", -local)})
	}
	// 局所を引いた後に意識を全体乗数で掛けた減少ぶん。意識自体の内訳は意識の行に出る
	afterLocal := max(0, min(100, 100-local))
	if d := afterLocal*int(bodyFuncs.Consciousness)/100 - afterLocal; d != 0 {
		rows = append(rows, statusDetailRow{Label: query.T(world, "Consciousness"), Value: fmt.Sprintf("%+d%%", d)})
	}
	return rows
}

// sourceLabel は内訳1件の表示ラベルを現在言語で整形する
func sourceLabel(world w.World, s gc.ProficiencySource) string {
	switch s.Kind {
	case gc.SourceSkill:
		return fmt.Sprintf("%s Lv%d", query.SkillName(world, s.Skill), s.Amount)
	case gc.SourceAbility:
		return fmt.Sprintf("%s %d", query.T(world, gc.AbilityName(s.Ability)), s.Amount)
	case gc.SourceBodyFunc:
		return fmt.Sprintf("%s %d%%", query.T(world, s.BodyFunc.Name()), s.Amount)
	case gc.SourceFatigue:
		return query.FatigueName(world, s.Fatigue)
	case gc.SourceHunger:
		return query.HungerName(world, s.Hunger)
	case gc.SourceSleeping:
		return query.T(world, "Sleeping")
	}
	panic("unknown ProficiencySourceKind: " + string(s.Kind))
}

// buildInfoTableUI は情報タブの表とフッタ右端のページ表示を返す。
func buildInfoTableUI(world w.World, tab statusTabData, cursor menuloop.Selection, res uiresource.UIResources) ([]uicore.Drawable, string) {
	hasModifier := tab.ID == tabAbilities
	// 能力タブは 名前・値・修正値 の3列、他は 名前・値 の2列。値と修正値は右寄せ
	cols := styled.Cols(styled.Name(), styled.Num())
	if hasModifier {
		cols = styled.Cols(styled.Name(), styled.Num(), styled.Num())
	}
	rows := make([]menuframe.Row, len(tab.Items))
	for i, it := range tab.Items {
		cells := make([]string, len(cols))
		cells[0] = it.Label
		if !it.IsHeader {
			cells[1] = it.Value
			if hasModifier {
				cells[2] = it.Modifier
			}
		}
		rows[i] = menuframe.Row{Cells: styled.TextCells(cells...), Header: it.IsHeader, Indent: it.Indent}
	}
	return menuframe.RenderList(cursor.ItemIndex, rows, cols, menuframe.ListOpts{EmptyText: query.T(world, "No entries"), ItemsPerPage: cursor.PageSize}, res)
}
