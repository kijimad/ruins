package raw

import (
	"errors"
	"fmt"
	"image/color"
	"io/fs"
	"math/rand/v2"

	"github.com/BurntSushi/toml"
	"github.com/kijimaD/ruins/assets"
	"github.com/kijimaD/ruins/internal/colors"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// PtrSlice はrawschema.Rawsの*[]Tフィールドを安全にデリファレンスする
// nilポインタの場合はnilスライスを返す
func PtrSlice[T any](p *[]T) []T {
	if p == nil {
		return nil
	}
	return *p
}

// deref はポインタの指す値を返す。nil ならゼロ値を返す
func deref[T any](p *T) T {
	if p == nil {
		var zero T
		return zero
	}
	return *p
}

// FindByKey はスライスからキー関数でマッチする要素を線形検索する
func FindByKey[T any, K comparable](slice *[]T, keyFn func(T) K, target K) (T, bool) {
	for _, item := range PtrSlice(slice) {
		if keyFn(item) == target {
			return item, true
		}
	}
	var zero T
	return zero, false
}

// LoadFromFile は埋め込んだ assets からローデータを読み込み、Go で書いた決まりを検証する。
func LoadFromFile(path string) (rawschema.Raws, error) {
	return LoadFromFS(assets.FS, path)
}

// LoadFromFS は fsys の path からローデータを読み込み、Go で書いた決まりを検証する。
func LoadFromFS(fsys fs.FS, path string) (rawschema.Raws, error) {
	bs, err := fs.ReadFile(fsys, path)
	if err != nil {
		return rawschema.Raws{}, err
	}
	raws, err := DecodeRaws(string(bs))
	if err != nil {
		return rawschema.Raws{}, err
	}
	if err := validateRules(raws); err != nil {
		return rawschema.Raws{}, fmt.Errorf("failed to validate raw data for %s: %w", path, err)
	}
	if err := validateCodeRows(raws); err != nil {
		return rawschema.Raws{}, fmt.Errorf("failed to validate raw data for %s: %w", path, err)
	}
	return raws, nil
}

var (
	// errTOMLDecode はTOMLの構文が壊れていてデコードできないときに返す
	errTOMLDecode = errors.New("TOML decode error")
	// errCommandEntryTarget はコマンドテーブルの行が体の攻撃もアイテムも持たないときに返す
	errCommandEntryTarget = errors.New("command table entry has neither bodyAttack nor item")
	// errItemNoMelee はコマンドテーブルの行が引くアイテムが近接攻撃を持たないときに返す
	errItemNoMelee = errors.New("item has no melee")
	// errUnknownTOMLKeys はTOMLにスキーマにないキーが含まれるときに返す
	errUnknownTOMLKeys = errors.New("unknown keys found in TOML")
	// errBookSkillMissing は本にスキルが指定されていないときに返す
	errBookSkillMissing = errors.New("book requires a Skill")
)

// DecodeRaws はTOML文字列をrawschema.Raws構造体にデコードする
// 未知のキーが含まれる場合はエラーを返す
func DecodeRaws(content string) (rawschema.Raws, error) {
	var raws rawschema.Raws
	metaData, err := toml.Decode(content, &raws)
	if err != nil {
		return rawschema.Raws{}, fmt.Errorf("%w: %w", errTOMLDecode, err)
	}
	if undecoded := metaData.Undecoded(); len(undecoded) > 0 {
		return rawschema.Raws{}, fmt.Errorf("%w: %v", errUnknownTOMLKeys, undecoded)
	}
	return raws, nil
}

// FindItem は指定された id のアイテム定義を検索する
func FindItem(raws rawschema.Raws, id rawschema.ItemId) (rawschema.Item, error) {
	item, ok := FindByKey(raws.Items, func(i rawschema.Item) rawschema.ItemId { return i.Id }, id)
	if !ok {
		return rawschema.Item{}, NewKeyNotFoundError(id, "Items")
	}
	return item, nil
}

// ItemName は id からアイテムの表示名を返す。定義が見つからなければ id をそのまま返す
func ItemName(raws rawschema.Raws, id rawschema.ItemId) i18n.Msgid {
	item, err := FindItem(raws, id)
	if err != nil {
		return i18n.Msgid(id)
	}
	return i18n.Msgid(item.Name)
}

// VehicleStatName は乗り物の性質の表示名の msgid を返す。表に無い性質は id をそのまま返す
func VehicleStatName(raws rawschema.Raws, id rawschema.VehicleStatId) i18n.Msgid {
	row, ok := FindByKey(raws.VehicleStats, func(r rawschema.VehicleStat) rawschema.VehicleStatId { return r.Id }, id)
	if !ok {
		return i18n.Msgid(id)
	}
	return i18n.Msgid(row.Name)
}

// VehicleFrameWeight は乗り物の行のフレームの重さを返す。書かなければ0
func VehicleFrameWeight(row rawschema.Vehicle) (consts.Milligram, error) {
	if row.FrameWeight == nil {
		return 0, nil
	}
	return consts.ParseWeight(*row.FrameWeight)
}

// ToolCategoryName は道具の分類の表示名の msgid を返す。表に無い分類は id をそのまま返す
func ToolCategoryName(raws rawschema.Raws, id rawschema.ToolCategoryId) i18n.Msgid {
	category, ok := FindByKey(raws.ToolCategories, func(c rawschema.ToolCategory) rawschema.ToolCategoryId { return c.Id }, id)
	if !ok {
		return i18n.Msgid(id)
	}
	return i18n.Msgid(category.Name)
}

// FindMember は指定された id のメンバー定義を検索する
func FindMember(raws rawschema.Raws, id rawschema.MemberId) (rawschema.Member, error) {
	member, ok := FindByKey(raws.Members, func(m rawschema.Member) rawschema.MemberId { return m.Id }, id)
	if !ok {
		return rawschema.Member{}, NewKeyNotFoundError(id, "Members")
	}
	return member, nil
}

// FindSpriteSheet は指定された名前のスプライトシートを検索する
func FindSpriteSheet(raws rawschema.Raws, name string) (rawschema.SpriteSheet, error) {
	sheet, ok := FindByKey(raws.SpriteSheets, func(s rawschema.SpriteSheet) string { return s.Name }, name)
	if !ok {
		return rawschema.SpriteSheet{}, NewKeyNotFoundError(name, "SpriteSheets")
	}
	return sheet, nil
}

// toGCSpriteRender はrawschema.SpriteRenderからgc.SpriteRenderに変換する
func toGCSpriteRender(s rawschema.SpriteRender) gc.SpriteRender {
	return gc.SpriteRender{
		SpriteSheetName: s.SpriteSheetName,
		SpriteKey:       s.SpriteKey,
		Depth:           s.Depth,
		Shape:           deref(s.Shape),
	}
}

// toGCLightSource はrawschema.LightSourceから点いたgc.LightSourceに変換する
func toGCLightSource(ls *rawschema.LightSource) *gc.LightSource {
	if ls == nil {
		return nil
	}
	return &gc.LightSource{
		Radius:  consts.Tile(ls.Radius),
		Enabled: true,
		Color:   colors.MustPaletteColor(string(ls.Color)),
	}
}

// toGCHeatSource はrawschema.HeatSourceからgc.HeatSourceに変換する
func toGCHeatSource(hs *rawschema.HeatSource) *gc.HeatSource {
	if hs == nil {
		return nil
	}
	return &gc.HeatSource{
		Radius: consts.Tile(hs.Radius),
		Warmth: hs.Warmth,
	}
}

// toGCBedding はrawschema.Beddingからgc.Beddingに変換する
func toGCBedding(b *rawschema.Bedding) *gc.Bedding {
	if b == nil {
		return nil
	}
	return &gc.Bedding{
		Quality: consts.Percent(b.Quality),
	}
}

// parseTargetType はTargetGroup/TargetNumの文字列ペアをパースする
func parseTargetType(targetGroup rawschema.TargetGroup, targetNum rawschema.TargetNum) gc.TargetType {
	if targetGroup == "" {
		return gc.TargetType{}
	}
	return gc.TargetType{
		TargetGroup: targetGroup,
		TargetNum:   targetNum,
	}
}

// parseMelee はrawschema.Meleeからgc.Meleeを生成する
func parseMelee(m *rawschema.Melee) *gc.Melee {
	return &gc.Melee{
		Accuracy:       m.Accuracy,
		Damage:         m.Damage,
		AttackCount:    m.AttackCount,
		Element:        m.Element,
		AttackCategory: m.AttackCategory,
		Cost:           m.Cost,
		TargetType:     parseTargetType(m.TargetGroup, m.TargetNum),
	}
}

// parseFire はrawschema.Fireからgc.Fireを生成する。弾倉を書かない武器は MagazineSize が0になり、弾を使わない
func parseFire(f *rawschema.Fire) *gc.Fire {
	fire := &gc.Fire{
		Accuracy:       f.Accuracy,
		Damage:         f.Damage,
		AttackCount:    f.AttackCount,
		Element:        f.Element,
		AttackCategory: f.AttackCategory,
		Cost:           f.Cost,
		TargetType:     parseTargetType(f.TargetGroup, f.TargetNum),
	}
	if f.Magazine != nil {
		fire.MagazineSize = f.Magazine.Size
		fire.ReloadEffort = f.Magazine.ReloadEffort
		fire.AmmoTag = f.Magazine.AmmoTag
	}
	return fire
}

// newProvidesHealingFromAPI はrawschema.ProvidesHealingからProvidesHealingコンポーネントを生成する
func newProvidesHealingFromAPI(h *rawschema.ProvidesHealing) *gc.ProvidesHealing {
	switch h.ValueType {
	case rawschema.PERCENTAGE:
		return &gc.ProvidesHealing{Kind: gc.HealRatio, Amount: h.Ratio}
	default:
		return &gc.ProvidesHealing{Kind: gc.HealNumeral, Amount: float64(h.Amount)}
	}
}

// newBookFromAPI はrawschema.Bookからgc.Bookを生成する
func newBookFromAPI(b *rawschema.Book) (*gc.Book, error) {
	if b.Skill == nil {
		return nil, errBookSkillMissing
	}

	skillID := b.Skill.TargetSkill

	return &gc.Book{
		Effort: gc.IntPool{Max: b.TotalEffort},
		Skill: &gc.SkillBookEffect{
			TargetSkill:   skillID,
			MaxLevel:      b.Skill.MaxLevel,
			RequiredLevel: b.Skill.RequiredLevel,
		},
	}, nil
}

// NewItemSpec は指定された id のアイテムのEntitySpecを生成する
func NewItemSpec(raws rawschema.Raws, id rawschema.ItemId) (gc.EntitySpec, error) {
	item, err := FindItem(raws, id)
	if err != nil {
		return gc.EntitySpec{}, err
	}

	entitySpec := gc.EntitySpec{}
	entitySpec.Item = &gc.Item{}
	entitySpec.Name = &gc.Name{Name: i18n.Msgid(item.Name)}
	entitySpec.ItemSource = &gc.ItemSource{ID: item.Id}
	entitySpec.Description = &gc.Description{Description: i18n.Msgid(item.Description)}

	// デフォルト値設定
	spriteSheetName := item.SpriteSheetName
	spriteKey := item.SpriteKey
	if spriteSheetName == "" {
		spriteSheetName = "field"
	}
	if spriteKey == "" {
		spriteKey = "field_item"
	}

	entitySpec.SpriteRender = &gc.SpriteRender{
		SpriteSheetName: spriteSheetName,
		SpriteKey:       spriteKey,
		Depth:           rawschema.SpriteDepthItem,
	}

	if item.Consumable != nil {
		entitySpec.Consumable = &gc.Consumable{
			TargetType: gc.TargetType{
				TargetGroup: item.Consumable.TargetGroup,
				TargetNum:   item.Consumable.TargetNum,
			},
		}
	}

	if item.ProvidesHealing != nil {
		entitySpec.ProvidesHealing = newProvidesHealingFromAPI(item.ProvidesHealing)
	}
	if item.ProvidesNutrition != nil {
		entitySpec.ProvidesNutrition = &gc.ProvidesNutrition{
			Amount:               *item.ProvidesNutrition,
			IllnessChancePercent: deref(item.EatIllnessChancePercent),
		}
	}
	// stageLength を持つ食料は腐敗する。RotUpdatedTurn は spawn 時に刻印するためここでは 0 のまま。
	// 速さは置き場所の気温で決め直すまで基準の 1 にする
	if item.StageLength != nil {
		entitySpec.Perishable = &gc.Perishable{StageLength: item.StageLength.Turns(), Rate: 1}
	}
	if item.Remedy != nil {
		treats := make([]gc.ConditionType, 0, len(item.Remedy.Treats))
		for _, t := range item.Remedy.Treats {
			treats = append(treats, gc.ConditionType(t))
		}
		entitySpec.Remedy = &gc.Remedy{
			Treats:  treats,
			Potency: consts.Percent(item.Remedy.Potency),
		}
	}

	if item.Ammo != nil {
		entitySpec.Ammo = &gc.Ammo{
			AmmoTag:       item.Ammo.AmmoTag,
			DamageBonus:   item.Ammo.DamageBonus,
			AccuracyBonus: item.Ammo.AccuracyBonus,
		}
	}

	if item.Melee != nil {
		entitySpec.Melee = parseMelee(item.Melee)
	}
	if item.Fire != nil {
		entitySpec.Fire = parseFire(item.Fire)
	}

	var bonus gc.EquipBonus
	if item.EquipBonus != nil {
		bonus = gc.EquipBonus{
			Vitality:  item.EquipBonus.Vitality,
			Strength:  item.EquipBonus.Strength,
			Sensation: item.EquipBonus.Sensation,
			Dexterity: item.EquipBonus.Dexterity,
			Agility:   item.EquipBonus.Agility,
		}
	}

	if item.Wearable != nil {
		entitySpec.Wearable = &gc.Wearable{
			Defense:           item.Wearable.Defense,
			EquipmentCategory: item.Wearable.EquipmentCategory,
			EquipBonus:        bonus,
			InsulationCold:    item.Wearable.InsulationCold,
			InsulationHeat:    item.Wearable.InsulationHeat,
			WaterproofPercent: deref(item.Wearable.WaterproofPercent),
			WindproofPercent:  deref(item.Wearable.WindproofPercent),
		}
	}

	if item.VehicleModule != nil {
		entitySpec.VehicleModule = &gc.VehicleModule{
			FuelCapacityBonus: consts.Heat(item.VehicleModule.FuelCapacityBonus),
		}
	}

	entitySpec.Value = &gc.Value{Value: item.Value}

	if item.Weight != nil {
		mg, err := consts.ParseWeight(*item.Weight)
		if err != nil {
			return gc.EntitySpec{}, fmt.Errorf("item '%s' weight: %w", id, err)
		}
		entitySpec.Weight = &gc.Weight{Milligram: mg}
	}

	if item.Book != nil {
		book, err := newBookFromAPI(item.Book)
		if err != nil {
			return gc.EntitySpec{}, err
		}
		entitySpec.Book = book
	}

	entitySpec.LightSource = toGCLightSource(item.LightSource)
	if item.Charge != nil {
		entitySpec.Charge = &gc.Charge{Max: item.Charge.Max, Current: item.Charge.Max}
	}

	// 材質。可燃性と燃焼熱量の算出根拠。観察メニューで見せるためエンティティに保持する
	if item.Material != nil {
		entitySpec.Material = &gc.Material{Kind: *item.Material}
	}

	applyEnergy(&entitySpec, item.Switch, item.EnergyStore, item.EnergyConsumer)
	if item.FireStarter != nil {
		entitySpec.FireStarter = &gc.FireStarter{}
	}

	// 脱出の装置。使うとクリアになる
	if item.EscapeDevice != nil {
		entitySpec.EscapeDevice = &gc.EscapeDevice{}
	}

	// フィールドの相互作用。既定は拾えるアイテム。装着アイテムは applyDeployable が拾える相互作用を外し、設備に応じて足す
	entitySpec.Interactable = &gc.Interactable{Interactions: []gc.InteractionKind{gc.InteractionItem}}
	if item.Deployable != nil {
		if err := applyDeployable(&entitySpec, item.Deployable, id); err != nil {
			return gc.EntitySpec{}, err
		}
	}

	return entitySpec, nil
}

// applyDeployable は装着アイテムの設備設定を1箇所に集める。マーカーと能力ごとのコンポーネントを付ける。
// 装着は設備画面で扱うので拾える相互作用は与えない。新設備は能力の枝を1つ足す。
// 能力枝を持たない装着、raw の空 [items.deployable] は Deployable マーカーだけを付ける。工作台が例。
func applyDeployable(entitySpec *gc.EntitySpec, dep *rawschema.Deployable, id rawschema.ItemId) error {
	entitySpec.Deployable = &gc.Deployable{Location: dep.Location}
	for _, st := range PtrSlice(dep.Stats) {
		entitySpec.Deployable.Stats = append(entitySpec.Deployable.Stats, gc.PartStat{Stat: st.Stat, Amount: st.Amount})
	}
	if dep.Mount != nil {
		entitySpec.Deployable.Mount = toGCRequirements(*dep.Mount)
	}
	if dep.Repair != nil {
		repair := toGCRequirements(*dep.Repair)
		entitySpec.Deployable.Repair = &repair
	}
	entitySpec.Interactable = &gc.Interactable{Interactions: []gc.InteractionKind{}}
	// 置くと置物になる。通り方と見通しを持たない置物は判定から漏れるので、通れて見通せる値を持たせる
	entitySpec.Passage = &gc.Passage{Passable: true}
	entitySpec.Visibility = &gc.Visibility{SeeThrough: true}
	if dep.Storage != nil {
		mg, err := consts.ParseWeight(dep.Storage.MaxWeight)
		if err != nil {
			return fmt.Errorf("item '%s' deployable storage: %w", id, err)
		}
		entitySpec.StorageCapacity = &gc.StorageCapacity{Max: mg}
		entitySpec.Interactable.Interactions = append(entitySpec.Interactable.Interactions, gc.InteractionStorage)
		// プレイヤーが置く収納なので、中身を探す手間は要らない
		entitySpec.Searched = &gc.Searched{}
	}
	if dep.LightSource != nil {
		entitySpec.LightSource = toGCLightSource(dep.LightSource)
	}
	if dep.HeatSource != nil {
		entitySpec.HeatSource = toGCHeatSource(dep.HeatSource)
	}
	return nil
}

// toGCRequirements は raw の要る物をコンポーネントの値へ写す
func toGCRequirements(r rawschema.Requirements) gc.Requirements {
	var out gc.Requirements
	for _, in := range PtrSlice(r.Inputs) {
		out.Inputs = append(out.Inputs, gc.RecipeInput{ID: in.Id, Amount: in.Amount})
	}
	for _, t := range PtrSlice(r.Tools) {
		out.Tools = append(out.Tools, gc.ToolRequirement{Category: t.Category, Grade: t.Grade})
	}
	for _, sk := range PtrSlice(r.Skills) {
		out.Skills = append(out.Skills, gc.SkillRequirement{ID: sk.Id, Level: sk.Level})
	}
	return out
}

// NewRecipeSpec は指定された id のレシピのEntitySpecを生成する
func NewRecipeSpec(raws rawschema.Raws, id rawschema.ItemId) (gc.EntitySpec, error) {
	recipe, ok := FindByKey(raws.Recipes, func(r rawschema.Recipe) rawschema.ItemId { return r.Id }, id)
	if !ok {
		return gc.EntitySpec{}, NewKeyNotFoundError(id, "Recipes")
	}

	entitySpec := gc.EntitySpec{}
	entitySpec.Name = &gc.Name{Name: i18n.Msgid(recipe.Name)}
	entitySpec.Recipe = &gc.Recipe{Requirements: toGCRequirements(recipe.Requires)}

	// 説明文や分類のため、マッチしたitemの定義から持ってくる
	itemSpec, err := NewItemSpec(raws, recipe.Id)
	if err != nil {
		return gc.EntitySpec{}, fmt.Errorf("%s: %w", "failed to generate item for recipe", err)
	}
	entitySpec.Description = &gc.Description{Description: itemSpec.Description.Description}
	if itemSpec.Melee != nil {
		entitySpec.Melee = itemSpec.Melee
	}
	if itemSpec.Fire != nil {
		entitySpec.Fire = itemSpec.Fire
	}
	if itemSpec.Wearable != nil {
		entitySpec.Wearable = itemSpec.Wearable
	}
	if itemSpec.Consumable != nil {
		entitySpec.Consumable = itemSpec.Consumable
	}
	if itemSpec.Value != nil {
		entitySpec.Value = itemSpec.Value
	}
	if itemSpec.Weight != nil {
		entitySpec.Weight = itemSpec.Weight
	}

	return entitySpec, nil
}

// PlayerMemberID は player を持つ member の id を返す。読み込み時にちょうど1つあることを確かめる
func PlayerMemberID(raws rawschema.Raws) (rawschema.MemberId, error) {
	m, err := playerMember(raws)
	return m.Id, err
}

// playerMember はプレイヤーの印を持つ member の行を返す
func playerMember(raws rawschema.Raws) (rawschema.Member, error) {
	members := PtrSlice(raws.Members)
	for i := range members {
		if members[i].Player != nil && *members[i].Player {
			return members[i], nil
		}
	}
	return rawschema.Member{}, errPlayerMemberMissing
}

// NewMemberSpec は指定された id のメンバーのEntitySpecを生成する
func NewMemberSpec(raws rawschema.Raws, id rawschema.MemberId) (gc.EntitySpec, error) {
	member, ok := FindByKey(raws.Members, func(m rawschema.Member) rawschema.MemberId { return m.Id }, id)
	if !ok {
		return gc.EntitySpec{}, NewKeyNotFoundError(id, "Members")
	}

	entitySpec := gc.EntitySpec{}
	entitySpec.Name = &gc.Name{Name: i18n.Msgid(member.Name)}
	entitySpec.MemberSource = &gc.MemberSource{ID: member.Id}
	entitySpec.TurnBased = &gc.TurnBased{AP: gc.IntPool{Current: 100, Max: 100}} // TODO: Abilitiesから計算する
	entitySpec.SpriteRender = &gc.SpriteRender{
		SpriteSheetName: member.SpriteSheetName,
		SpriteKey:       member.SpriteKey,
		Depth:           rawschema.SpriteDepthPlayer,
	}
	entitySpec.Abilities = &gc.Abilities{
		Vitality:  gc.Ability{Base: member.Abilities.Vitality},
		Strength:  gc.Ability{Base: member.Abilities.Strength},
		Sensation: gc.Ability{Base: member.Abilities.Sensation},
		Dexterity: gc.Ability{Base: member.Abilities.Dexterity},
		Agility:   gc.Ability{Base: member.Abilities.Agility},
		Defense:   gc.Ability{Base: member.Abilities.Defense},
	}
	entitySpec.HP = &gc.HP{}
	// 体重は能力値の体格から算出する。売買や運搬で member 自身の重量として扱う
	entitySpec.Weight = &gc.Weight{Milligram: entitySpec.Abilities.BodyWeight()}

	// 戦闘者共通の健康機構。不調が身体機能を下げ、命中や速度へ効く
	entitySpec.Skills = gc.NewSkills()
	entitySpec.HealthStatus = &gc.HealthStatus{}
	for _, need := range PtrSlice(member.Needs) {
		switch need {
		case rawschema.MemberNeedHunger:
			entitySpec.Hunger = gc.NewHunger()
		case rawschema.MemberNeedFatigue:
			entitySpec.Fatigue = gc.NewFatigue()
		case rawschema.MemberNeedWetness:
			entitySpec.Wetness = gc.NewWetness()
		case rawschema.MemberNeedBodyTemp:
			entitySpec.BodyTemp = &gc.BodyTemp{}
		}
	}
	if member.Player != nil && *member.Player {
		entitySpec.Player = &gc.Player{}
	}

	entitySpec.LightSource = toGCLightSource(member.LightSource)

	// 味方と敵の派閥は NewPlayerSpec と NewEnemySpec が付ける。raw が指せるのは中立だけ
	if member.FactionType != nil && *member.FactionType == rawschema.FactionNeutral {
		entitySpec.FactionNeutral = &gc.FactionNeutral{}
	}

	// AI の組み立て。SoloAIとして構築し、スポーン関数がそのまま使う
	{
		solo := gc.SoloAI{
			CombatDefault: rawschema.Attack,
			CombatCurrent: rawschema.Attack,
			ViewDistance:  consts.AIVisionDistance,
		}
		if member.CombatPolicy != nil && *member.CombatPolicy != "" {
			solo.CombatDefault = *member.CombatPolicy
			solo.CombatCurrent = *member.CombatPolicy
		}
		if member.MovementPattern != nil && *member.MovementPattern != "" {
			solo.Movement = *member.MovementPattern
		}
		entitySpec.SoloAI = &solo
	}

	if member.Dialog != nil {
		entitySpec.Dialog = &gc.Dialog{
			MessageKey: member.Dialog.MessageKey,
		}
		entitySpec.Interactable = &gc.Interactable{Interactions: []gc.InteractionKind{gc.InteractionTalk}}
	}

	return entitySpec, nil
}

// NewPlayerSpec は指定された id のプレイヤーのEntitySpecを生成する
func NewPlayerSpec(raws rawschema.Raws, id rawschema.MemberId) (gc.EntitySpec, error) {
	entitySpec, err := NewMemberSpec(raws, id)
	if err != nil {
		return gc.EntitySpec{}, err
	}
	entitySpec.FactionAlly = &gc.FactionAlly{}
	entitySpec.Player = &gc.Player{}
	entitySpec.SoloAI = nil
	return entitySpec, nil
}

// NewEnemySpec は指定された id の敵のEntitySpecを生成する
func NewEnemySpec(raws rawschema.Raws, id rawschema.MemberId) (gc.EntitySpec, error) {
	entitySpec, err := NewMemberSpec(raws, id)
	if err != nil {
		return gc.EntitySpec{}, err
	}
	entitySpec.FactionEnemy = &gc.FactionEnemy{}

	return entitySpec, nil
}

// GetCommandTable は指定された id のコマンドテーブルを取得する
func GetCommandTable(raws rawschema.Raws, id rawschema.CommandTableId) (rawschema.CommandTable, error) {
	ct, ok := FindByKey(raws.CommandTables, func(c rawschema.CommandTable) rawschema.CommandTableId { return c.Id }, id)
	if !ok {
		return rawschema.CommandTable{}, NewKeyNotFoundError(id, "CommandTables")
	}
	return ct, nil
}

// GetDropTable は指定された id のドロップテーブルを取得する
func GetDropTable(raws rawschema.Raws, id rawschema.DropTableId) (rawschema.DropTable, error) {
	dt, ok := FindByKey(raws.DropTables, func(d rawschema.DropTable) rawschema.DropTableId { return d.Id }, id)
	if !ok {
		return rawschema.DropTable{}, NewKeyNotFoundError(id, "DropTables")
	}
	return dt, nil
}

// errItemGroupNotExist は指定した ID のアイテムグループもアイテムコレクションも存在しないときに返す。
var errItemGroupNotExist = errors.New("item group does not exist")

// GetItemGroup は指定された id のアイテムグループを取得する
func GetItemGroup(raws rawschema.Raws, id rawschema.ItemGroupId) (rawschema.ItemGroup, error) {
	ig, ok := FindByKey(raws.ItemGroups, func(g rawschema.ItemGroup) rawschema.ItemGroupId { return g.Id }, id)
	if !ok {
		return rawschema.ItemGroup{}, fmt.Errorf("%w: %s", errItemGroupNotExist, id)
	}
	return ig, nil
}

// GetItemCollection は指定された id のアイテムコレクションを取得する
func GetItemCollection(raws rawschema.Raws, id rawschema.ItemGroupId) (rawschema.ItemCollection, error) {
	c, ok := FindByKey(raws.ItemCollections, func(c rawschema.ItemCollection) rawschema.ItemGroupId { return c.Id }, id)
	if !ok {
		return rawschema.ItemCollection{}, NewKeyNotFoundError(id, "ItemCollections")
	}
	return c, nil
}

// GetItemTable は指定された id のアイテムテーブルを取得する
func GetItemTable(raws rawschema.Raws, id rawschema.ItemTableId) (rawschema.ItemTable, error) {
	it, ok := FindByKey(raws.ItemTables, func(t rawschema.ItemTable) rawschema.ItemTableId { return t.Id }, id)
	if !ok {
		return rawschema.ItemTable{}, NewKeyNotFoundError(id, "ItemTables")
	}
	return it, nil
}

// GetEnemyTable は指定された id の敵テーブルを取得する
func GetEnemyTable(raws rawschema.Raws, id rawschema.EnemyTableId) (rawschema.EnemyTable, error) {
	et, ok := FindByKey(raws.EnemyTables, func(t rawschema.EnemyTable) rawschema.EnemyTableId { return t.Id }, id)
	if !ok {
		return rawschema.EnemyTable{}, NewKeyNotFoundError(id, "EnemyTables")
	}
	return et, nil
}

// DungeonReachable はダンジョンの行を遺跡の入口から入れるダンジョンとして扱うかを返す。重み0の行はデバッグ用
func DungeonReachable(d *rawschema.Dungeon) bool {
	return d.EntranceWeight > 0
}

// GetDungeon は id のダンジョンの行を返す
func GetDungeon(raws rawschema.Raws, id rawschema.DungeonId) (rawschema.Dungeon, error) {
	d, ok := FindByKey(raws.Dungeons, func(d rawschema.Dungeon) rawschema.DungeonId { return d.Id }, id)
	if !ok {
		return rawschema.Dungeon{}, NewKeyNotFoundError(id, "Dungeons")
	}
	return d, nil
}

// GetFacility は id の施設宣言を返す。未登録は false。
func GetFacility(raws rawschema.Raws, id rawschema.FacilityId) (rawschema.Facility, bool) {
	return FindByKey(raws.Facilities, func(f rawschema.Facility) rawschema.FacilityId { return f.Id }, id)
}

// FacilityLootedChance は施設 fac の収納家具が荒らされて空になっている確率を百分率で返す。省略は0。
func FacilityLootedChance(raws rawschema.Raws, fac rawschema.FacilityId) (int, error) {
	f, ok := GetFacility(raws, fac)
	if !ok {
		return 0, NewKeyNotFoundError(fac, "Facilities")
	}
	if f.LootedChance == nil {
		return 0, nil
	}
	return int(*f.LootedChance), nil
}

// GetScatterZone は id の散布ゾーン宣言を返す。未登録は false。
func GetScatterZone(raws rawschema.Raws, id rawschema.ScatterZoneId) (rawschema.ScatterZone, bool) {
	return FindByKey(raws.ScatterZones, func(z rawschema.ScatterZone) rawschema.ScatterZoneId { return z.Id }, id)
}

// GetMapGlyph は id の地図記号宣言を返す。未登録は false。
func GetMapGlyph(raws rawschema.Raws, id rawschema.MapGlyphId) (rawschema.MapGlyph, bool) {
	return FindByKey(raws.MapGlyphs, func(m rawschema.MapGlyph) rawschema.MapGlyphId { return m.Id }, id)
}

// GetChunkGlyph は持ち主の行を持たないチャンクの種類 chunk を描く地図記号の行を返す
func GetChunkGlyph(raws rawschema.Raws, chunk rawschema.GlyphChunk) (rawschema.MapGlyph, bool) {
	for _, g := range PtrSlice(raws.MapGlyphs) {
		if g.Chunk != nil && *g.Chunk == chunk {
			return g, true
		}
	}
	return rawschema.MapGlyph{}, false
}

// GetTile は指定された id のタイルを取得する
// 計画段階でタイルの性質（Walkableなど）を参照する場合に使用する
func GetTile(raws rawschema.Raws, id rawschema.TileId) (rawschema.Tile, error) {
	tile, ok := FindByKey(raws.Tiles, func(t rawschema.Tile) rawschema.TileId { return t.Id }, id)
	if !ok {
		return rawschema.Tile{}, NewKeyNotFoundError(id, "Tiles")
	}
	return tile, nil
}

// NewTileSpec は指定された id のタイルのEntitySpecを生成する
// 実際にエンティティを生成する際に使用する
func NewTileSpec(raws rawschema.Raws, id rawschema.TileId, x, y consts.Tile, autoTileIndex *int) (gc.EntitySpec, error) {
	tileRaw, err := GetTile(raws, id)
	if err != nil {
		return gc.EntitySpec{}, err
	}

	entitySpec := gc.EntitySpec{}
	entitySpec.Name = &gc.Name{Name: i18n.Msgid(tileRaw.Name)}
	entitySpec.TileSource = &gc.TileSource{ID: tileRaw.Id}
	entitySpec.Description = &gc.Description{Description: i18n.Msgid(tileRaw.Description)}
	entitySpec.GridElement = &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: x, Y: y}}

	// SpriteRenderを設定
	sprite := toGCSpriteRender(tileRaw.SpriteRender)
	// オートタイルインデックスが指定されている場合はspriteKeyを動的に生成
	if autoTileIndex != nil {
		sprite.SpriteKey = fmt.Sprintf("%s_%d", tileRaw.SpriteRender.SpriteKey, *autoTileIndex)
	}
	entitySpec.SpriteRender = &sprite

	entitySpec.Passage = toGCPassage(tileRaw.Passable)

	entitySpec.Visibility = &gc.Visibility{SeeThrough: tileRaw.SeeThrough}

	entitySpec.Tile = &gc.Tile{}

	env := TileEnvironmentOf(tileRaw)
	entitySpec.TileEnvironment = &env

	return entitySpec, nil
}

// TileIsTall はタイルの行が高さのあるタイルかを返す。描画の段が高さのあるもの taller なら高い。
// 高いタイルのオートタイルは細い輪郭を前提にするので、通れるマスに接しない厚い塊の内側は虚空にする
func TileIsTall(t rawschema.Tile) bool {
	return t.SpriteRender.Depth == rawschema.SpriteDepthTaller
}

// TileEnvironmentOf はタイルの行だけから決まる環境属性を返す。水の影響は周りのタイルで決まるので含まない
func TileEnvironmentOf(t rawschema.Tile) gc.TileEnvironment {
	env := gc.TileEnvironment{Shelter: TileShelter(t)}
	if t.Foliage != nil {
		env.Foliage = *t.Foliage
	}
	if t.SnowMeltPercent != nil {
		env.SnowMeltPercent = *t.SnowMeltPercent
	}
	env.Immersion = deref(t.Immersion)
	return env
}

// TileShelter はタイルの行の囲われを返す。行が省けば屋外
func TileShelter(t rawschema.Tile) rawschema.Shelter {
	if t.Shelter == nil {
		return rawschema.Outdoor
	}
	return *t.Shelter
}

// GetProp は指定された id の置物の設定を取得する
func GetProp(raws rawschema.Raws, id rawschema.PropId) (rawschema.Prop, error) {
	prop, ok := FindByKey(raws.Props, func(p rawschema.Prop) rawschema.PropId { return p.Id }, id)
	if !ok {
		return rawschema.Prop{}, NewKeyNotFoundError(id, "Props")
	}
	return prop, nil
}

// NewDecorSpec は地面の飾りの行から EntitySpec を組む
func NewDecorSpec(raws rawschema.Raws, id rawschema.DecorId) (gc.EntitySpec, error) {
	d, ok := FindByKey(raws.Decors, func(d rawschema.Decor) rawschema.DecorId { return d.Id }, id)
	if !ok {
		return gc.EntitySpec{}, NewKeyNotFoundError(id, "Decors")
	}
	sr := toGCSpriteRender(d.SpriteRender)
	return gc.EntitySpec{
		Name:         &gc.Name{Name: i18n.Msgid(d.Name)},
		DecorSource:  &gc.DecorSource{ID: d.Id},
		SpriteRender: &sr,
		Decor:        &gc.Decor{},
	}, nil
}

// GetRemains は id の跡の行を返す
func GetRemains(raws rawschema.Raws, id rawschema.RemainsId) (rawschema.Remains, error) {
	r, ok := FindByKey(raws.Remains, func(r rawschema.Remains) rawschema.RemainsId { return r.Id }, id)
	if !ok {
		return rawschema.Remains{}, NewKeyNotFoundError(id, "Remains")
	}
	return r, nil
}

// NewRemainsSpec は跡の行から、coord に置く跡の EntitySpec を組む。形は座標の撹拌で選び、ゲームの乱数を消費しない
func NewRemainsSpec(raws rawschema.Raws, id rawschema.RemainsId, coord plane.Coord[consts.Tile]) (gc.EntitySpec, error) {
	r, err := GetRemains(raws, id)
	if err != nil {
		return gc.EntitySpec{}, err
	}
	// CUE が候補を1つ以上に縛る
	h := random.Mix2D(0, coord.X, coord.Y)
	key := r.SpriteKeys[h%uint64(len(r.SpriteKeys))]
	return gc.EntitySpec{
		Name:         &gc.Name{Name: i18n.Msgid(r.Name)},
		SpriteRender: &gc.SpriteRender{SpriteSheetName: r.SpriteSheetName, SpriteKey: key, Depth: rawschema.SpriteDepthRemains},
		Remains:      &gc.Remains{},
	}, nil
}

// BurnsFuel は種別 kind のためる物が、燃やせる物をくべてためる種別かを、raw の energyKinds の行から返す。行が無ければ偽
func BurnsFuel(raws rawschema.Raws, kind rawschema.EnergyKind) bool {
	row, ok := FindByKey(raws.EnergyKinds, func(r rawschema.EnergyKindRow) rawschema.EnergyKind { return r.Id }, kind)
	return ok && row.BurnsFuel
}

// GetVehicle は指定した id の乗り物の行を取得する
func GetVehicle(raws rawschema.Raws, id rawschema.VehicleId) (rawschema.Vehicle, error) {
	vehicle, ok := FindByKey(raws.Vehicles, func(c rawschema.Vehicle) rawschema.VehicleId { return c.Id }, id)
	if !ok {
		return rawschema.Vehicle{}, NewKeyNotFoundError(id, "Vehicles")
	}
	return vehicle, nil
}

// NewVehicleSpec は id の乗り物の実体の EntitySpec を生成する。車体の部品と位置は呼ぶ側が置く。生まれたときに付く部品を引けなければ error を返す
func NewVehicleSpec(raws rawschema.Raws, id rawschema.VehicleId) (gc.EntitySpec, error) {
	row, err := GetVehicle(raws, id)
	if err != nil {
		return gc.EntitySpec{}, err
	}
	for _, t := range row.Body {
		for _, part := range PtrSlice(t.Parts) {
			if _, err := NewItemSpec(raws, part); err != nil {
				return gc.EntitySpec{}, err
			}
		}
	}
	spec := gc.EntitySpec{
		Name:            &gc.Name{Name: i18n.Msgid(row.Name)},
		VehicleSource:   &gc.VehicleSource{ID: row.Id},
		Description:     &gc.Description{Description: i18n.Msgid(row.Description)},
		Vehicle:         &gc.Vehicle{},
		Deployed:        &gc.Deployed{},
		StorageCapacity: &gc.StorageCapacity{Max: consts.Milligram(consts.VehicleWeightCapacityKg * consts.MilligramPerKg)},
	}
	applyEnergy(&spec, nil, row.EnergyStore, nil)
	return spec, nil
}

// VehicleBodyShape は乗り物の行の車体のマスを、前を北にした位置からの差で返す。先頭は位置そのもの
func VehicleBodyShape(row rawschema.Vehicle) []plane.Coord[consts.Tile] {
	out := make([]plane.Coord[consts.Tile], len(row.Body))
	for i, t := range row.Body {
		out[i] = plane.Coord[consts.Tile]{X: consts.Tile(t.Dx), Y: consts.Tile(t.Dy)}
	}
	return out
}

// FindVehicleEnergyMax は id の乗り物の燃料タンクの基準の容量を返す。タンクを持たない乗り物なら ok は偽
func FindVehicleEnergyMax(raws rawschema.Raws, id rawschema.VehicleId) (int, bool) {
	row, err := GetVehicle(raws, id)
	if err != nil {
		return 0, false
	}
	return energyMax(row.EnergyStore)
}

// NewPropSpec は指定された id の置物のEntitySpecを生成する
func NewPropSpec(raws rawschema.Raws, id rawschema.PropId) (gc.EntitySpec, error) {
	propRaw, err := GetProp(raws, id)
	if err != nil {
		return gc.EntitySpec{}, err
	}

	entitySpec := gc.EntitySpec{}
	entitySpec.Prop = &gc.Prop{}
	entitySpec.Name = &gc.Name{Name: i18n.Msgid(propRaw.Name)}
	entitySpec.PropSource = &gc.PropSource{ID: propRaw.Id}
	entitySpec.Description = &gc.Description{Description: i18n.Msgid(propRaw.Description)}

	// SpriteRenderの設定（AnimKeysを含む）
	spriteRender := toGCSpriteRender(propRaw.SpriteRender)
	if animKeys := PtrSlice(propRaw.AnimKeys); len(animKeys) > 0 {
		spriteRender.AnimKeys = animKeys
	}
	entitySpec.SpriteRender = &spriteRender
	if keys := PtrSlice(propRaw.SwitchSpriteKeys); len(keys) > 0 {
		entitySpec.SwitchSprite = &gc.SwitchSprite{Key: keys[0]}
		if len(keys) > 1 {
			entitySpec.SwitchSprite.AnimKeys = keys
		}
	}

	entitySpec.Passage = toGCPassage(propRaw.Passable)
	entitySpec.Visibility = &gc.Visibility{SeeThrough: propRaw.SeeThrough}
	// 各条件に対応するインタラクションを蓄積する。
	// 1つのPropが複数のインタラクションを持てる
	var interactions []gc.InteractionKind

	if propRaw.Door != nil {
		entitySpec.Door = &gc.Door{
			IsOpen:      false,
			Orientation: gc.DoorOrientationHorizontal,
		}
		interactions = append(interactions, gc.InteractionDoor)
	}

	if propRaw.Hp != nil {
		entitySpec.HP = &gc.HP{Max: *propRaw.Hp, Current: *propRaw.Hp}
		interactions = append(interactions, gc.InteractionMelee)
	}

	entitySpec.LightSource = toGCLightSource(propRaw.LightSource)
	entitySpec.HeatSource = toGCHeatSource(propRaw.HeatSource)
	entitySpec.Bedding = toGCBedding(propRaw.Bedding)
	applyEnergy(&entitySpec, propRaw.Switch, propRaw.EnergyStore, propRaw.EnergyConsumer)

	if propRaw.EnemySpawner != nil {
		entitySpec.EnemySpawner = &gc.EnemySpawner{EnemyTable: propRaw.EnemySpawner.EnemyTable, Facility: propRaw.EnemySpawner.Facility}
	}

	if propRaw.WarpNextTrigger != nil {
		interactions = append(interactions, gc.InteractionPortalNext)
	}

	if propRaw.WarpPrevTrigger != nil {
		interactions = append(interactions, gc.InteractionPortalPrev)
	}

	if propRaw.DungeonEntrance != nil {
		interactions = append(interactions, gc.InteractionDungeonEnter)
	}

	if propRaw.Storage != nil {
		mg, err := consts.ParseWeight(propRaw.Storage.MaxWeight)
		if err != nil {
			return gc.EntitySpec{}, fmt.Errorf("container '%s' max weight: %w", id, err)
		}
		entitySpec.StorageCapacity = &gc.StorageCapacity{Max: mg}
		interactions = append(interactions, gc.InteractionStorage)
	}

	if len(interactions) > 0 {
		entitySpec.Interactable = &gc.Interactable{Interactions: interactions}
	}

	return entitySpec, nil
}

// PropHardness は id の置物の硬さを返す。置物でないか硬さを省いた行なら0
func PropHardness(raws rawschema.Raws, id rawschema.PropId) int {
	prop, ok := FindByKey(raws.Props, func(p rawschema.Prop) rawschema.PropId { return p.Id }, id)
	if !ok || prop.Hardness == nil {
		return 0
	}
	return *prop.Hardness
}

// ToolRequired は分解定義 def が、合う道具が無いと殴っても削れない定義かを返す。def が nil なら道具は要らない
func ToolRequired(def *rawschema.Disassembly) bool {
	return def != nil && def.ToolRequired != nil && *def.ToolRequired
}

// FindDisassembly は指定された id の prop の分解定義を返す
func FindDisassembly(raws rawschema.Raws, id rawschema.PropId) (*rawschema.Disassembly, bool) {
	prop, ok := FindByKey(raws.Props, func(p rawschema.Prop) rawschema.PropId { return p.Id }, id)
	if !ok || prop.Disassembly == nil {
		return nil, false
	}
	return prop.Disassembly, true
}

// FindThrow は指定された id のアイテムが行に投げの欄を持てば、その投げの値を返す
func FindThrow(raws rawschema.Raws, id rawschema.ItemId) (gc.ThrowAttack, bool) {
	item, ok := FindByKey(raws.Items, func(i rawschema.Item) rawschema.ItemId { return i.Id }, id)
	if !ok || item.Throw == nil {
		return gc.ThrowAttack{}, false
	}
	attack := gc.ThrowAttack{Damage: item.Throw.Damage, Accuracy: item.Throw.Accuracy}
	if b := item.Throw.Blast; b != nil {
		attack.Blast = &gc.Blast{Radius: b.Radius, Element: rawschema.ElementNONE}
		if b.Element != nil {
			attack.Blast.Element = *b.Element
		}
		if b.Condition != nil {
			attack.Blast.Condition = gc.ConditionType(*b.Condition)
		}
	}
	return attack, true
}

// FindTool は指定された id のアイテムの道具の性質を返す
func FindTool(raws rawschema.Raws, id rawschema.ItemId) (*rawschema.Tool, bool) {
	item, ok := FindByKey(raws.Items, func(i rawschema.Item) rawschema.ItemId { return i.Id }, id)
	if !ok || item.Tool == nil {
		return nil, false
	}
	return item.Tool, true
}

// FindItemEnergyMax はアイテムの行がためる量の上限を返す。上限を書かない行とためない行は ok が偽
func FindItemEnergyMax(raws rawschema.Raws, id rawschema.ItemId) (int, bool) {
	item, ok := FindByKey(raws.Items, func(i rawschema.Item) rawschema.ItemId { return i.Id }, id)
	if !ok {
		return 0, false
	}
	return energyMax(item.EnergyStore)
}

// FindPropEnergyMax は置物の行がためる量の上限を返す。上限を書かない行とためない行は ok が偽
func FindPropEnergyMax(raws rawschema.Raws, id rawschema.PropId) (int, bool) {
	prop, ok := FindByKey(raws.Props, func(p rawschema.Prop) rawschema.PropId { return p.Id }, id)
	if !ok {
		return 0, false
	}
	return energyMax(prop.EnergyStore)
}

func energyMax(store *rawschema.EnergyStore) (int, bool) {
	if store == nil || store.Max == nil {
		return 0, false
	}
	return *store.Max, true
}

// applyEnergy は点け消しと、ためて使う物の欄を spec へ写す。点け消しは生成時はオフにする
func applyEnergy(spec *gc.EntitySpec, sw *rawschema.Switch, store *rawschema.EnergyStore, consumer *rawschema.EnergyConsumer) {
	if sw != nil {
		spec.Switch = &gc.Switch{}
	}
	if store != nil {
		amount := 0
		switch {
		case store.Initial != nil:
			amount = *store.Initial
		case store.Max != nil:
			amount = *store.Max
		}
		spec.EnergyStore = &gc.EnergyStore{Kind: store.Kind, Amount: gc.EnergyAmount(amount)}
	}
	if consumer != nil {
		spec.EnergyConsumer = &gc.EnergyConsumer{Kind: consumer.Kind, PerMinute: gc.EnergyAmount(consumer.PerMinute), Ignite: deref(consumer.Ignite)}
	}
}

// GetProfession は指定されたIDの職業データを返す
func GetProfession(raws rawschema.Raws, id rawschema.ProfessionId) (rawschema.Profession, error) {
	prof, ok := FindByKey(raws.Professions, func(p rawschema.Profession) rawschema.ProfessionId { return p.Id }, id)
	if !ok {
		return rawschema.Profession{}, NewKeyNotFoundError(id, "Professions")
	}
	return prof, nil
}

// SelectCalamitySpawner は災厄で現れるスポナーの置物を、スポナーの欄の calamityWeight で重み付きランダムに選ぶ。
// その欄を持つ置物が無ければ ok は偽
func SelectCalamitySpawner(raws rawschema.Raws, rng *rand.Rand) (rawschema.Prop, bool) {
	props := PtrSlice(raws.Props)
	i, ok := random.Pick(rng, props, func(p rawschema.Prop) float64 {
		if p.EnemySpawner == nil || p.EnemySpawner.CalamityWeight == nil {
			return 0
		}
		return *p.EnemySpawner.CalamityWeight
	})
	if !ok {
		return rawschema.Prop{}, false
	}
	return props[i], true
}

// SelectCommandByWeight はコマンドテーブルから行を重み付きランダムに選ぶ。重みを持つ行が無ければ ok は偽
func SelectCommandByWeight(ct rawschema.CommandTable, rng *rand.Rand) (rawschema.CommandTableEntry, bool) {
	i, ok := random.Pick(rng, ct.Entries, func(e rawschema.CommandTableEntry) float64 { return e.Weight })
	if !ok {
		return rawschema.CommandTableEntry{}, false
	}
	return ct.Entries[i], true
}

// BareHands は素手の体の攻撃の id
const BareHands = "bare_hands"

// FindBodyAttack は id の体の攻撃を返す
func FindBodyAttack(raws rawschema.Raws, id rawschema.BodyAttackId) (rawschema.BodyAttack, error) {
	bodyAttack, ok := FindByKey(raws.BodyAttacks, func(a rawschema.BodyAttack) rawschema.BodyAttackId { return a.Id }, id)
	if !ok {
		return rawschema.BodyAttack{}, NewKeyNotFoundError(id, "BodyAttacks")
	}
	return bodyAttack, nil
}

// BodyAttackMelee は体の攻撃の近接攻撃と名前を返す
func BodyAttackMelee(raws rawschema.Raws, id rawschema.BodyAttackId) (*gc.Melee, i18n.Msgid, error) {
	bodyAttack, err := FindBodyAttack(raws, id)
	if err != nil {
		return nil, "", err
	}
	return parseMelee(&bodyAttack.Melee), i18n.Msgid(bodyAttack.Name), nil
}

// CommandEntryMelee は敵の攻撃表の行が引く近接攻撃と名前を返す。体の攻撃かアイテムかは行の欄で決まる
func CommandEntryMelee(raws rawschema.Raws, entry rawschema.CommandTableEntry) (*gc.Melee, i18n.Msgid, error) {
	if entry.BodyAttack != nil {
		return BodyAttackMelee(raws, *entry.BodyAttack)
	}
	if entry.Item == nil {
		return nil, "", errCommandEntryTarget
	}
	item, err := FindItem(raws, *entry.Item)
	if err != nil {
		return nil, "", err
	}
	if item.Melee == nil {
		return nil, "", fmt.Errorf("%w: %s", errItemNoMelee, item.Id)
	}
	return parseMelee(item.Melee), i18n.Msgid(item.Name), nil
}

// SelectDropByWeight はドロップテーブルから重み付きランダム選択する。何も落とさないときは空文字を返す。
func SelectDropByWeight(dt rawschema.DropTable, rng *rand.Rand) (rawschema.ItemId, error) {
	weights := make([]float64, 0, len(dt.Entries)+1)
	var nothing float64
	if dt.Nothing != nil {
		nothing = *dt.Nothing
	}
	weights = append(weights, nothing)
	for _, e := range dt.Entries {
		weights = append(weights, e.Weight)
	}
	i, ok := random.Pick(rng, weights, func(w float64) float64 { return w })
	if !ok || i == 0 {
		return "", nil
	}
	return dt.Entries[i-1].Id, nil
}

// MinDanger は spawn テーブルが引ける最小の危険度。テーブルは1始まり設計で、これ未満は
// 危険度の指定漏れとしてエラーにする。
const MinDanger = 1

// errDangerBelowMinimum は MinDanger 未満の危険度で抽選したときに返す
var errDangerBelowMinimum = errors.New("danger is below the minimum")

// EnemyEntriesAt は敵テーブルのうち、危険度 danger で出る行を返す。
func EnemyEntriesAt(et rawschema.EnemyTable, danger int) []rawschema.EnemyTableEntry {
	return inDanger(et.Entries, danger, func(e rawschema.EnemyTableEntry) (int, int) { return e.MinDanger, e.MaxDanger })
}

// ItemEntriesAt はアイテムテーブルのうち、危険度 danger で出る行を返す。
func ItemEntriesAt(it rawschema.ItemTable, danger int) []rawschema.ItemTableEntry {
	return inDanger(it.Entries, danger, func(e rawschema.ItemTableEntry) (int, int) { return e.MinDanger, e.MaxDanger })
}

func inDanger[T any](entries []T, danger int, rangeOf func(T) (lo, hi int)) []T {
	out := make([]T, 0, len(entries))
	for _, e := range entries {
		if lo, hi := rangeOf(e); lo <= danger && danger <= hi {
			out = append(out, e)
		}
	}
	return out
}

func checkDanger(danger int) error {
	if danger < MinDanger {
		return fmt.Errorf("%w: danger %d, minimum %d; the caller must specify a valid danger", errDangerBelowMinimum, danger, MinDanger)
	}
	return nil
}

// DrawFromItemTable はアイテムテーブルから危険度に合うグループを重みで1つ選び、そのグループから1回ぶんを引く。
// グループの引き方は SelectFromItemGroup に従う。
func DrawFromItemTable(raws rawschema.Raws, it rawschema.ItemTable, rng *rand.Rand, danger int) ([]DrawnItem, error) {
	if err := checkDanger(danger); err != nil {
		return nil, err
	}
	entries := ItemEntriesAt(it, danger)
	i, ok := random.Pick(rng, entries, func(e rawschema.ItemTableEntry) float64 { return e.Weight })
	if !ok {
		return nil, nil
	}
	return SelectFromItemGroup(raws, entries[i].Id, rng)
}

// SelectEnemyByWeight は敵テーブルから危険度を考慮して重み付きランダム選択する
func SelectEnemyByWeight(et rawschema.EnemyTable, rng *rand.Rand, danger int) (rawschema.MemberId, error) {
	if err := checkDanger(danger); err != nil {
		return "", err
	}
	entries := EnemyEntriesAt(et, danger)
	i, ok := random.Pick(rng, entries, func(e rawschema.EnemyTableEntry) float64 { return e.Weight })
	if !ok {
		return "", nil
	}
	return entries[i].Id, nil
}

// bodyFuncKind は raw の部位の身体機能を、身体機能の区分へ写す。default を置かず、列挙が増えたときの漏れを exhaustive に止めさせる
func bodyFuncKind(f rawschema.BodyFunc) gc.BodyFuncKind {
	switch f {
	case rawschema.BodyFuncConsciousness:
		return gc.BodyFuncConsciousness
	case rawschema.BodyFuncManipulation:
		return gc.BodyFuncManipulation
	case rawschema.BodyFuncMoving:
		return gc.BodyFuncMoving
	case rawschema.BodyFuncSight:
		return gc.BodyFuncSight
	}
	return ""
}

// NewConditionDefs は raw の conditions、bodyParts、attackTypes から不調の定義の表を組み立てる。
// 参照の実在は rawcheck のスキーマの検証が確かめる前提で、見つからない部位はエラーにする
func NewConditionDefs(raws rawschema.Raws) (gc.ConditionDefs, error) {
	var parts [gc.BodyPartCount]gc.BodyPartDef
	for _, row := range PtrSlice(raws.BodyParts) {
		bp, ok := gc.BodyPartByID(row.Id)
		if !ok {
			return gc.ConditionDefs{}, NewKeyNotFoundError(row.Id, "BodyParts")
		}
		parts[bp] = gc.BodyPartDef{Name: i18n.Msgid(row.Name), HitWeight: row.HitWeight, BodyFunc: bodyFuncKind(row.BodyFunc)}
	}

	conditions := PtrSlice(raws.Conditions)
	conds := make(map[gc.ConditionType]gc.ConditionDef, len(conditions))
	for i := range conditions {
		row := &conditions[i]
		def := gc.ConditionDef{
			Name:                    i18n.Msgid(row.Name),
			Description:             i18n.Msgid(row.Description),
			PainPerSeverity:         row.PainPerSeverity,
			BodyFuncDropPerSeverity: row.BodyFuncDropPerSeverity,
		}
		if row.Recovery != nil {
			def.Recovery = *row.Recovery
		}
		if row.WorsenPer != nil {
			def.WorsenPer = *row.WorsenPer
		}
		if row.RecoverPer != nil {
			def.RecoverPer = *row.RecoverPer
		}
		if row.BloodDropPerSeverity != nil {
			def.BloodDropPerSeverity = *row.BloodDropPerSeverity
		}
		if row.Cause != nil {
			def.Cause = gc.DeathCause(*row.Cause)
		}
		if row.Onset != nil {
			def.Onset = *row.Onset
		}
		for _, id := range PtrSlice(row.Parts) {
			bp, ok := gc.BodyPartByID(id)
			if !ok {
				return gc.ConditionDefs{}, NewKeyNotFoundError(id, "BodyParts")
			}
			def.Parts = append(def.Parts, bp)
		}
		conds[gc.ConditionType(row.Id)] = def
	}

	attackTypes := PtrSlice(raws.AttackTypes)
	injuries := make(map[rawschema.AttackCategory]gc.ConditionType, len(attackTypes))
	for i := range attackTypes {
		injuries[attackTypes[i].Id] = gc.ConditionType(attackTypes[i].Injury)
	}
	return gc.NewConditionDefs(conds, parts, injuries), nil
}

// NewSkillDefs は raw の skills、skillCategories、attackTypes からスキルの定義の表を組み立てる。
// 命中の効果倍率は攻撃の種類の射程から、目減りさせる身体機能を決める。
// カテゴリは skillCategories の行の順に、カテゴリ内のスキルは skills の行の順に並べる
func NewSkillDefs(raws rawschema.Raws) (gc.SkillDefs, error) {
	rows := PtrSlice(raws.Skills)
	skills := make(map[rawschema.SkillId]gc.SkillDef, len(rows))
	proficiencies := make(map[rawschema.ProficiencyId]gc.ProficiencyDef)
	idsByCategory := make(map[rawschema.SkillCategoryId][]rawschema.SkillId)
	var resists []gc.ResistDef
	for i := range rows {
		row := &rows[i]
		id := row.Id
		skills[id] = gc.SkillDef{
			Name:     i18n.Msgid(row.Name),
			Summary:  i18n.Msgid(row.Summary),
			GainedBy: i18n.Msgid(row.GainedBy),
			Effect:   i18n.Msgid(row.Effect),
			Ability:  row.Ability,
		}
		for _, p := range PtrSlice(row.Proficiencies) {
			proficiencies[p.Id] = gc.ProficiencyDef{Skill: id, PerLevel: p.PerLevel}
			if p.Resists != nil {
				resists = append(resists, gc.ResistDef{Element: *p.Resists, Proficiency: p.Id})
			}
		}
		idsByCategory[row.Category] = append(idsByCategory[row.Category], id)
	}

	catRows := PtrSlice(raws.SkillCategories)
	categories := make([]gc.SkillCategory, 0, len(catRows))
	for _, c := range catRows {
		categories = append(categories, gc.SkillCategory{Name: i18n.Msgid(c.Name), IDs: idsByCategory[c.Id]})
	}
	attackTypes := PtrSlice(raws.AttackTypes)
	weapons := make([]gc.WeaponDef, 0, len(attackTypes))
	for i := range attackTypes {
		row := &attackTypes[i]
		weapons = append(weapons, gc.WeaponDef{
			AttackType:  row.Id,
			Name:        i18n.Msgid(row.Name),
			Range:       row.Range,
			RangeParams: gc.RangeParams{OptimalRange: deref(row.OptimalRange), MaxRange: deref(row.MaxRange), PenaltyPerTile: deref(row.PenaltyPerTile)},
			Skill:       row.Skill,
			Damage:      row.Damage,
			Accuracy:    row.Accuracy,
		})
		accuracy, ok := proficiencies[row.Accuracy]
		if !ok {
			return gc.SkillDefs{}, NewKeyNotFoundError(string(row.Accuracy), "Proficiencies")
		}
		accuracy.BodyFunc = gc.BodyFuncManipulation
		if row.Range == rawschema.AttackRangeRanged {
			accuracy.BodyFunc = gc.BodyFuncSight
		}
		proficiencies[row.Accuracy] = accuracy
	}
	toolSkills := make(map[rawschema.ToolCategoryId]rawschema.SkillId)
	for _, row := range PtrSlice(raws.ToolCategories) {
		if row.Skill != nil {
			toolSkills[row.Id] = *row.Skill
		}
	}
	return gc.SkillDefs{Skills: skills, Categories: categories, Proficiencies: proficiencies, Weapons: weapons, Resists: resists, ToolSkills: toolSkills}, nil
}

// 生成された enum を、順序に意味を持つ Go の型へ写す表。Go の型は大小の比較や配列の添字に使う。
// 表が enum の全値を持つことはテストで確かめる
var (
	weatherKinds = map[rawschema.WeatherId]gc.WeatherKind{
		rawschema.Clear:        gc.WeatherClear,
		rawschema.Cloudy:       gc.WeatherCloudy,
		rawschema.Rain:         gc.WeatherRain,
		rawschema.Thunderstorm: gc.WeatherThunderstorm,
		rawschema.Snow:         gc.WeatherSnow,
		rawschema.Blizzard:     gc.WeatherBlizzard,
		rawschema.ColdSnap:     gc.WeatherColdSnap,
	}
	seasons = map[rawschema.SeasonId]gc.Season{
		rawschema.Spring: gc.SeasonSpring,
		rawschema.Summer: gc.SeasonSummer,
		rawschema.Autumn: gc.SeasonAutumn,
		rawschema.Winter: gc.SeasonWinter,
	}
	timesOfDay = map[rawschema.TimeOfDayId]gc.TimeOfDay{
		rawschema.Dawn:     gc.TimeDawn,
		rawschema.Morning:  gc.TimeMorning,
		rawschema.Noon:     gc.TimeDay,
		rawschema.Evening:  gc.TimeEvening,
		rawschema.Night:    gc.TimeNight,
		rawschema.Midnight: gc.TimeMidnight,
	}
	severities = map[rawschema.ConditionSeverity]gc.Severity{
		rawschema.ConditionSeverityMinor:  gc.SeverityMinor,
		rawschema.ConditionSeverityMedium: gc.SeverityMedium,
		rawschema.ConditionSeveritySevere: gc.SeveritySevere,
	}
)

// NewTileEnvDefs は raw の shelterEffects、waterEffects、foliageEffects から、囲われの受け方と、水と植生がタイルの気温に足す補正の表を組み立てる
func NewTileEnvDefs(raws rawschema.Raws) gc.TileEnvDefs {
	defs := gc.TileEnvDefs{Shelters: map[rawschema.Shelter]gc.ShelterDef{}, Water: map[rawschema.WaterExposure]int{}, Foliage: map[rawschema.FoliageId]int{}}
	for _, row := range PtrSlice(raws.ShelterEffects) {
		defs.Shelters[row.Id] = gc.ShelterDef{Name: i18n.Msgid(row.Name), AnchorTemp: row.AnchorTemp, InfluencePercent: row.InfluencePercent, Covered: row.Covered, DaylightPercent: row.DaylightPercent, WindPercent: row.WindPercent}
	}
	for _, row := range PtrSlice(raws.WaterEffects) {
		defs.Water[row.Id] = row.TempModifier
	}
	for _, row := range PtrSlice(raws.FoliageEffects) {
		defs.Foliage[row.Id] = row.TempModifier
	}
	return defs
}

// NewWeatherDefs は raw の weathers から天候の定義の表を組み立てる。id と季節が列挙の値をそろえて持つことは、実データのテスト enum_rows_test.go で確かめる
func NewWeatherDefs(raws rawschema.Raws) gc.WeatherDefs {
	var kinds [gc.NumWeatherKind]gc.WeatherDef
	weathers := PtrSlice(raws.Weathers)
	for i := range weathers {
		row := &weathers[i]
		def := gc.WeatherDef{
			Name:          i18n.Msgid(row.Name),
			Effect:        gc.WeatherEffect{TempModifier: row.TempModifier, VisionDelta: row.VisionDelta},
			Severity:      row.Severity,
			SpellTurnsMin: row.SpellMinutesMin.Turns(),
			SpellTurnsMax: row.SpellMinutesMax.Turns(),
			Humidity:      row.Humidity,
			Precipitation: deref(row.Precipitation),
			WindSpeed:     row.WindSpeed,
		}
		for _, sw := range row.Seasons {
			def.SeasonWeights[seasons[sw.Id]] = sw.Weight
		}
		if f := row.Fall; f != nil {
			def.Fall = gc.WeatherFall{Shape: f.Shape, Count: f.Count, Speed: f.Speed, Drift: f.Drift, Veil: f.Veil}
		}
		if f := row.Flash; f != nil {
			def.Flash = gc.WeatherFlash{Interval: f.Interval, Strength: f.Strength}
		}
		kinds[weatherKinds[row.Id]] = def
	}
	return gc.WeatherDefs{Kinds: kinds}
}

// NewCalendarDefs は raw の timesOfDay と seasons から時間帯と季節の表を組み立てる。id が列挙の値をそろえて持つことは、実データのテスト enum_rows_test.go で確かめる
func NewCalendarDefs(raws rawschema.Raws) gc.CalendarDefs {
	var defs gc.CalendarDefs
	for _, row := range PtrSlice(raws.TimesOfDay) {
		defs.TimesOfDay[timesOfDay[row.Id]] = gc.TimeOfDayDef{
			Name:         i18n.Msgid(row.Name),
			TempModifier: row.TempModifier,
			Daylight:     row.Daylight,
			AmbientColor: colors.Float3(colors.MustPaletteColor(string(row.AmbientColor))),
		}
	}
	for _, row := range PtrSlice(raws.Seasons) {
		defs.Seasons[seasons[row.Id]] = gc.SeasonDef{Name: i18n.Msgid(row.Name), Temp: row.Temp}
	}
	return defs
}

// NewMaterialDefs は raw の materials から材質の表示名と燃焼熱量と分解の戻し先の表を組み立てる
func NewMaterialDefs(raws rawschema.Raws) (gc.MaterialDefs, error) {
	defs := make(gc.MaterialDefs, len(PtrSlice(raws.Materials)))
	for _, row := range PtrSlice(raws.Materials) {
		def := gc.MaterialDef{Name: i18n.Msgid(row.Name), HeatPerKg: row.HeatPerKg}
		if row.Disassembly != nil {
			per, err := consts.ParseWeight(row.Disassembly.PerWeight)
			if err != nil {
				return nil, fmt.Errorf("material %s: %w", row.Id, err)
			}
			def.Disassembly = &gc.MaterialDisassembly{Item: row.Disassembly.Item, PerWeight: per}
		}
		defs[row.Id] = def
	}
	return defs, nil
}

// toRGBA は raw の色の名前をパレットの色にする。nil なら nil を返す
func toRGBA(c *rawschema.PaletteColor) *color.RGBA {
	if c == nil {
		return nil
	}
	return new(colors.MustPaletteColor(string(*c)))
}

// NewNeedDefs は raw の hungerStages、fatigueStages、freshnessStages から空腹と疲労と鮮度の段階の表を組み立てる
func NewNeedDefs(raws rawschema.Raws) gc.NeedDefs {
	conditionOf := func(s *rawschema.ConditionSeverity) gc.Severity {
		if s == nil {
			return gc.SeverityNone
		}
		return severities[*s]
	}
	hunger := make([]gc.HungerStage, 0, len(PtrSlice(raws.HungerStages)))
	for _, row := range PtrSlice(raws.HungerStages) {
		hunger = append(hunger, gc.HungerStage{
			Level: row.Id, Name: i18n.Msgid(row.Name), From: row.From, Condition: conditionOf(row.Severity),
			ReachedLog: i18n.Msgid(deref(row.ReachedLog)), WakesSleeper: deref(row.WakesSleeper), Badge: toRGBA(row.BadgeColor),
		})
	}
	fatigue := make([]gc.FatigueStage, 0, len(PtrSlice(raws.FatigueStages)))
	for _, row := range PtrSlice(raws.FatigueStages) {
		fatigue = append(fatigue, gc.FatigueStage{
			Level: row.Id, Name: i18n.Msgid(row.Name), From: row.From, Condition: conditionOf(row.Severity),
			CanSleep: row.CanSleep, Badge: toRGBA(row.BadgeColor),
		})
	}
	freshness := make([]gc.FreshnessDef, 0, len(PtrSlice(raws.FreshnessStages)))
	for _, row := range PtrSlice(raws.FreshnessStages) {
		freshness = append(freshness, gc.FreshnessDef{
			Level: row.Id, From: row.From,
			Name: i18n.Msgid(row.Name), NutritionPercent: row.NutritionPercent, EatLog: i18n.Msgid(row.EatLog), Marker: row.Marker,
			IllnessChancePercent: deref(row.IllnessChancePercent),
		})
	}
	wetnessRows := PtrSlice(raws.WetnessStages)
	wetness := make([]gc.WetnessStage, 0, len(wetnessRows))
	for _, row := range wetnessRows {
		wetness = append(wetness, gc.WetnessStage{
			Level: row.Id, Name: i18n.Msgid(row.Name), From: row.From, Dry: deref(row.Dry),
			ReachedLog: i18n.Msgid(deref(row.ReachedLog)), Badge: toRGBA(row.BadgeColor),
		})
	}
	return gc.NeedDefs{Hunger: hunger, Fatigue: fatigue, Freshness: freshness, Wetness: wetness}
}

// toGCPassage は raw の通り方をコンポーネントに写す。通り方を省いた行は通れず、移動コストを持たない
func toGCPassage(p *rawschema.Passable) *gc.Passage {
	if p == nil {
		return &gc.Passage{}
	}
	passage := &gc.Passage{Passable: true}
	if p.Cost != nil {
		passage.Cost = *p.Cost
	}
	return passage
}
