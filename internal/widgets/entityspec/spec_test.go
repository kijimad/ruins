package entityspec_test

import (
	"os"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/entityspec"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
)

// TestMain はebitenグラフィックスコンテキスト内で全テストを実行する。
// UIResources のロードや widget.Text の生成が ebiten の実行状態に依存するため必要
func TestMain(m *testing.M) {
	os.Exit(testutil.RunTestMain(m))
}

func TestUpdateSpec_近接武器の攻撃性能を表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.Melee.Add(e, &gc.Melee{
		Accuracy: 80, Damage: 25, AttackCount: 2,
		Element: rawschema.ElementFIRE, AttackCategory: rawschema.AttackCategorySword, Cost: 100,
	})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	assert.Equal(t, []string{
		query.AttackTypeName(world, rawschema.AttackCategorySword),
		"Attack power", "25", "Accuracy", "80", "Hits", "2", "Attack cost", "100",
		"Element", query.T(world, gc.ElementName(rawschema.ElementFIRE)),
	}, labels)
}

func TestUpdateSpec_無属性の近接武器は属性行を表示しない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.Melee.Add(e, &gc.Melee{
		Accuracy: 100, Damage: 8, AttackCount: 1,
		Element: rawschema.ElementNONE, AttackCategory: rawschema.AttackCategoryFist, Cost: 50,
	})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	// 無属性は Element 行が出ない
	assert.Equal(t, []string{
		query.AttackTypeName(world, rawschema.AttackCategoryFist),
		"Attack power", "8", "Accuracy", "100", "Hits", "1", "Attack cost", "50",
	}, labels)
}

func TestUpdateSpec_マガジンのある火器は弾数と射程を表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	// AttackRifle は enum.go の rangeParams に登録済みなので、射程行が表示される前提が成り立つ
	world.Components.Fire.Add(e, &gc.Fire{
		Accuracy: 70, Damage: 30, AttackCount: 1,
		Element: rawschema.ElementNONE, AttackCategory: rawschema.AttackCategoryRifle, Cost: 150,
		Magazine: 3, MagazineSize: 5, ReloadEffort: 20,
	})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	assert.Equal(t, []string{
		query.AttackTypeName(world, rawschema.AttackCategoryRifle),
		"Attack power", "30", "Accuracy", "70", "Hits", "1", "Attack cost", "150",
		"Optimal range", "8", "Max range", "16", "Magazine", "3/5", "Reload", "20",
	}, labels)
}

func TestUpdateSpec_装填中の弾があれば弾数の下に名前を出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.Fire.Add(e, &gc.Fire{
		Accuracy: 70, Damage: 30, AttackCount: 1,
		Element: rawschema.ElementNONE, AttackCategory: rawschema.AttackCategoryRifle, Cost: 150,
		Magazine: 3, MagazineSize: 5, ReloadEffort: 20, LoadedAmmo: "9mm_hp",
	})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	assert.Equal(t, []string{
		query.AttackTypeName(world, rawschema.AttackCategoryRifle),
		"Attack power", "30", "Accuracy", "70", "Hits", "1", "Attack cost", "150",
		"Optimal range", "8", "Max range", "16", "Magazine", "3/5", "Loaded ammo", "9mm HP", "Reload", "20",
	}, labels)
}

func TestUpdateSpec_マガジンサイズ0の火器は弾数を表示しない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.Fire.Add(e, &gc.Fire{
		Accuracy: 70, Damage: 30, AttackCount: 1,
		Element: rawschema.ElementNONE, AttackCategory: rawschema.AttackCategoryBow, Cost: 80,
		MagazineSize: 0,
	})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	// マガジンサイズ0は Magazine と Reload の行が出ない
	assert.Equal(t, []string{
		query.AttackTypeName(world, rawschema.AttackCategoryBow),
		"Attack power", "30", "Accuracy", "70", "Hits", "1", "Attack cost", "80",
		"Optimal range", "4", "Max range", "10",
	}, labels)
}

func TestUpdateSpec_防具は防御力と耐性を表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.Wearable.Add(e, &gc.Wearable{
		Defense:           15,
		EquipmentCategory: rawschema.EquipmentCategoryTORSO,
		InsulationCold:    3,
		InsulationHeat:    2,
		WaterproofPercent: 24,
		WindproofPercent:  32,
		// 各項目の値をすべて別々にし、"+N" の一致がどの行由来か一意に特定できるようにする
		EquipBonus: gc.EquipBonus{
			Vitality: 6, Strength: 1, Sensation: 0, Dexterity: 4, Agility: -1,
		},
	})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	// ゼロの装備ボーナス Sensation は行が出ない
	assert.Equal(t, []string{
		query.T(world, gc.EquipmentCategoryName(rawschema.EquipmentCategoryTORSO)),
		"Defense", "+15", "Cold resist", "+3", "Heat resist", "+2", "Waterproof", "+24%", "Windproof", "+32%",
		"Vitality", "+6", "Strength", "+1", "Dexterity", "+4", "Agility", "-1",
	}, labels)
}

func TestUpdateSpec_耐性のない防具は耐寒耐熱行を表示しない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.Wearable.Add(e, &gc.Wearable{
		Defense:           5,
		EquipmentCategory: rawschema.EquipmentCategoryHEAD,
	})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	// 耐寒・耐熱0は行が出ない
	assert.Equal(t, []string{query.T(world, gc.EquipmentCategoryName(rawschema.EquipmentCategoryHEAD)), "Defense", "+5"}, labels)
}

func TestUpdateSpec_回復量は数値指定なら整数で表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.ProvidesHealing.Add(e, &gc.ProvidesHealing{Kind: gc.HealNumeral, Amount: 42})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	assert.Equal(t, []string{"Basic", "Vitality", "42"}, labels)
}

func TestUpdateSpec_回復量は割合指定ならパーセントで表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.ProvidesHealing.Add(e, &gc.ProvidesHealing{Kind: gc.HealRatio, Amount: 0.3})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	assert.Equal(t, []string{"Basic", "Vitality", "30%"}, labels)
}

func TestUpdateSpec_回復量は未知の種別ならハイフンで表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	// gc.HealAmountKind に現在定義されていない値を使い、default分岐を狙う
	const unknownKind = gc.HealAmountKind(99)
	world.Components.ProvidesHealing.Add(e, &gc.ProvidesHealing{Kind: unknownKind, Amount: 10})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	// 未知の種別はハイフン表示にフォールバックする
	assert.Equal(t, []string{"Basic", "Vitality", "-"}, labels)
}

func TestUpdateSpec_栄養と価値と重量を表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.ProvidesNutrition.Add(e, &gc.ProvidesNutrition{Amount: 25})
	world.Components.Value.Add(e, &gc.Value{Value: 1200})
	world.Components.Weight.Add(e, &gc.Weight{})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	// 栄養・価値・重量はいずれも基本属性なので「基本」見出しにまとまる
	assert.Equal(t, []string{"Basic", "Nutrition", "25", "Value", consts.Currency(1200).String(), "Weight", "0㎎"}, labels)
}

func TestUpdateSpec_治療アイテムは治す対象と効力を表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.Remedy.Add(e, &gc.Remedy{Treats: []gc.ConditionType{gc.ConditionType("fracture")}, Potency: 150})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	assert.Equal(t, []string{
		query.T(world, "Treatment"),
		query.T(world, "Target"), query.ConditionName(world, gc.ConditionType("fracture")),
		query.T(world, "Potency"), "150%",
	}, labels)
}

func TestUpdateSpecFromSpec_治療アイテムは生成せず治す対象を表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// SpecRows と同じ specParts を回すので、raw spec 表示にも治療情報が出る
	spec := gc.EntitySpec{Remedy: &gc.Remedy{Treats: []gc.ConditionType{gc.ConditionType("laceration")}, Potency: 100}}
	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRowsFromSpec(world, spec), nil))

	assert.Equal(t, []string{
		query.T(world, "Treatment"),
		query.T(world, "Target"), query.ConditionName(world, gc.ConditionType("laceration")),
		query.T(world, "Potency"), "100%",
	}, labels)
}

func TestUpdateSpec_本はスキル情報と進捗を表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.Book.Add(e, &gc.Book{
		Effort: gc.IntPool{Current: 30, Max: 100},
		Skill: &gc.SkillBookEffect{
			TargetSkill:   "sword",
			RequiredLevel: 2,
			MaxLevel:      5,
		},
	})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	assert.Equal(t, []string{
		"Book", "Skill", query.SkillName(world, "sword"),
		"Lv", "2 " + theme.IconArrowRight + " 5", "Progress", "30%",
	}, labels)
}

func TestUpdateSpec_進捗が0の本は進捗行を表示しない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.Book.Add(e, &gc.Book{
		Effort: gc.IntPool{Current: 0, Max: 0},
	})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	// 工数未設定の Progress 行とスキル未設定の Skill 行は出ない
	assert.Equal(t, []string{"Book"}, labels)
}

func TestUpdateSpecFromSpec_エンティティを生成せずに近接武器の性能を表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	spec := gc.EntitySpec{
		Melee: &gc.Melee{
			Accuracy: 90, Damage: 12, AttackCount: 1,
			Element: rawschema.ElementTHUNDER, AttackCategory: rawschema.AttackCategorySpear, Cost: 80,
		},
	}

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRowsFromSpec(world, spec), nil))

	assert.Equal(t, []string{
		query.AttackTypeName(world, rawschema.AttackCategorySpear),
		"Attack power", "12", "Accuracy", "90", "Hits", "1", "Attack cost", "80",
		"Element", query.T(world, gc.ElementName(rawschema.ElementTHUNDER)),
	}, labels)
}

func TestUpdateSpec_能力値を表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	// 各項目の値をすべて別々にし、値の一致がどの行由来か一意に特定できるようにする
	world.Components.Abilities.Add(e, &gc.Abilities{
		Vitality:  gc.Ability{Base: 11},
		Strength:  gc.Ability{Base: 12},
		Sensation: gc.Ability{Base: 13},
		Dexterity: gc.Ability{Base: 14},
		Agility:   gc.Ability{Base: 15},
		Defense:   gc.Ability{Base: 16},
	})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	assert.Contains(t, labels, query.T(world, "Vitality"), "体力ラベルが表示される")
	assert.Contains(t, labels, "11", "体力の値が表示される")
	assert.Contains(t, labels, query.T(world, "Strength"), "筋力ラベルが表示される")
	assert.Contains(t, labels, "12", "筋力の値が表示される")
	assert.Contains(t, labels, query.T(world, "Sensation"), "感覚ラベルが表示される")
	assert.Contains(t, labels, "13", "感覚の値が表示される")
	assert.Contains(t, labels, query.T(world, "Dexterity"), "器用ラベルが表示される")
	assert.Contains(t, labels, "14", "器用の値が表示される")
	assert.Contains(t, labels, query.T(world, "Agility"), "敏捷ラベルが表示される")
	assert.Contains(t, labels, "15", "敏捷の値が表示される")
	assert.Contains(t, labels, query.T(world, "Defense"), "防御ラベルが表示される")
	assert.Contains(t, labels, "16", "防御の値が表示される")
}

func TestUpdateSpec_鮮度を表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	// StageLength=10 に対し RotAccrued=15 は [10,20) の範囲なので劣化段階になる
	world.Components.Perishable.Add(e, &gc.Perishable{
		RotAccrued:     15,
		RotUpdatedTurn: query.GetGameTime(world).TotalTurns,
		StageLength:    10,
		Rate:           1,
	})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	assert.Contains(t, labels, query.T(world, "Freshness"), "鮮度ラベルが表示される")
	assert.Contains(t, labels, query.FreshnessName(world, rawschema.Stale), "劣化段階が表示される")
}

func TestUpdateSpecFromSpec_エンティティを生成せずに複数コンポーネントを同時に表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	spec := gc.EntitySpec{
		Fire: &gc.Fire{
			Accuracy: 70, Damage: 30, AttackCount: 1,
			Element: rawschema.ElementNONE, AttackCategory: rawschema.AttackCategoryRifle, Cost: 150,
			Magazine: 3, MagazineSize: 5, ReloadEffort: 20,
		},
		Wearable: &gc.Wearable{
			Defense:           15,
			EquipmentCategory: rawschema.EquipmentCategoryTORSO,
			InsulationCold:    3,
		},
		ProvidesHealing:   &gc.ProvidesHealing{Kind: gc.HealNumeral, Amount: 42},
		ProvidesNutrition: &gc.ProvidesNutrition{Amount: 25},
		Book: &gc.Book{
			Effort: gc.IntPool{Current: 30, Max: 100},
		},
		Value:  &gc.Value{Value: 1200},
		Weight: &gc.Weight{},
	}

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRowsFromSpec(world, spec), nil))

	// Fire・Wearable・Book が先に並び、基本属性の Healing・Nutrition・Value・Weight は
	// 末尾の「基本」見出しにまとまる
	assert.Equal(t, []string{
		query.AttackTypeName(world, rawschema.AttackCategoryRifle),
		"Attack power", "30", "Accuracy", "70", "Hits", "1", "Attack cost", "150",
		"Optimal range", "8", "Max range", "16", "Magazine", "3/5", "Reload", "20",
		query.T(world, gc.EquipmentCategoryName(rawschema.EquipmentCategoryTORSO)),
		"Defense", "+15", "Cold resist", "+3",
		"Book", "Progress", "30%",
		"Basic",
		"Vitality", "42",
		"Nutrition", "25",
		"Value", consts.Currency(1200).String(),
		"Weight", "0㎎",
	}, labels)
}

func TestUpdateSpec_材質があり重量がなければ燃料行を表示しない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.Material.Add(e, &gc.Material{Kind: "wood"})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	assert.Equal(t, []string{"Basic", "Material", query.T(world, "Wood")}, labels)
}

func TestUpdateSpec_可燃性の材質と重量があれば燃料行を表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.Material.Add(e, &gc.Material{Kind: "wood"})
	world.Components.Weight.Add(e, &gc.Weight{Milligram: 1_000_000}) // 1kg

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	assert.Equal(t, []string{
		"Basic", "Material", query.T(world, "Wood"), "Fuel", world.Resources.MaterialDefs.HeatOf("wood", 1_000_000).String(),
		"Weight", consts.Milligram(1_000_000).String(),
	}, labels)
}

func TestUpdateSpec_不燃の材質は重量があっても燃料行を表示しない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.Material.Add(e, &gc.Material{Kind: "glass"})
	world.Components.Weight.Add(e, &gc.Weight{Milligram: 1_000_000})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	assert.Equal(t, []string{
		"Basic", "Material", query.T(world, "Glass"),
		"Weight", consts.Milligram(1_000_000).String(),
	}, labels)
}

func TestUpdateSpecFromSpec_材質はあるが重量がなければ燃料行を表示しない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	spec := gc.EntitySpec{Material: &gc.Material{Kind: "coal"}}

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRowsFromSpec(world, spec), nil))

	assert.Equal(t, []string{"Basic", "Material", query.T(world, "Coal")}, labels)
}

func TestUpdateSpecFromSpec_可燃性の材質と重量があれば燃料行を表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	spec := gc.EntitySpec{
		Material: &gc.Material{Kind: "coal"},
		Weight:   &gc.Weight{Milligram: 1_000_000},
	}

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRowsFromSpec(world, spec), nil))

	assert.Equal(t, []string{
		"Basic", "Material", query.T(world, "Coal"), "Fuel", world.Resources.MaterialDefs.HeatOf("coal", 1_000_000).String(),
		"Weight", consts.Milligram(1_000_000).String(),
	}, labels)
}

func TestUpdateSpec_分解できるアイテムは戻る素材と個数の行を表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	e := world.ECS.NewEntity()
	world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "hammer"})
	world.Components.Material.Add(e, &gc.Material{Kind: "metal"})
	world.Components.Weight.Add(e, &gc.Weight{Milligram: 4_000_000})

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRows(world, e), nil))

	assert.Equal(t, []string{
		"Basic", "Material", query.T(world, "Metal"),
		query.T(world, "Disassembly"), query.T(world, "Scrap Iron") + " x4",
		"Weight", consts.Milligram(4_000_000).String(),
	}, labels)
}

func TestUpdateSpecFromSpec_分解できるアイテムは戻る素材と個数の行を表示する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	spec := gc.EntitySpec{
		ItemSource: &gc.ItemSource{ID: "hammer"},
		Material:   &gc.Material{Kind: "metal"},
		Weight:     &gc.Weight{Milligram: 4_000_000},
	}

	labels := uicore.CollectLabels(entityspec.BuildSpecPanel(entityspec.SpecRowsFromSpec(world, spec), nil))

	assert.Equal(t, []string{
		"Basic", "Material", query.T(world, "Metal"),
		query.T(world, "Disassembly"), query.T(world, "Scrap Iron") + " x4",
		"Weight", consts.Milligram(4_000_000).String(),
	}, labels)
}
