package gameaction

import (
	"errors"
	"fmt"
	"math/rand/v2"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// クラフトのエラー。呼び出し側とテストが errors.Is で同定できるよう sentinel にする。
var (
	errRecipeNotFound = errors.New("recipe not found")
	errCannotCraft    = errors.New("insufficient materials or tools")
)

// Craft は actor がアイテムをクラフトする。材料は actor のバックパックから引き、出来た物も actor のバックパックに作る
func Craft(world w.World, actor ecs.Entity, name rawschema.ItemId) (ecs.Entity, error) {
	canCraft, err := CanCraft(world, actor, name, query.ToolGradesInReach(world, actor))
	if err != nil {
		return gc.InvalidEntity, err
	}
	if !canCraft {
		return gc.InvalidEntity, errCannotCraft
	}

	craftCostPct, smithQualityPct := craftMods(world, actor)

	// 完成品を生成する前に素材を消費する。生成が先だと、CraftCost が100%を超えて消費が
	// 失敗したとき完成品だけが手元に残る。CanCraft と同じ実消費量を先に引くことで整合させる
	if err := consumeMaterials(world, actor, name, craftCostPct); err != nil {
		return gc.InvalidEntity, fmt.Errorf("failed to consume materials: %w", err)
	}

	resultEntity, err := lifecycle.SpawnItemInBackpack(world, name, 1, actor)
	if err != nil {
		return gc.InvalidEntity, fmt.Errorf("failed to generate item: %w", err)
	}
	randomize(world, resultEntity, smithQualityPct)

	return resultEntity, nil
}

// CanCraft は actor の所持数と実消費量を比べ、grades の道具の段がレシピの要る道具を満たすかを判定する。
// 実消費量は CraftCost 倍率込みで、consumeMaterials と同じ式にして判定と消費のズレをなくす。
// grades はレシピによらないので、呼び出し側が ToolGradesInReach で1回だけ集めて渡す
func CanCraft(world w.World, actor ecs.Entity, name rawschema.ItemId, grades map[rawschema.ToolCategoryId]int) (bool, error) {
	recipe, ok := recipeOf(world, name)
	if !ok {
		return false, fmt.Errorf("%w: %s", errRecipeNotFound, name)
	}

	craftCostPct, _ := craftMods(world, actor)
	for _, recipeInput := range recipe.Inputs {
		entity, found := query.FindStackInInventory(world, actor, recipeInput.ID)
		if !found {
			return false, nil
		}
		count := query.GetEntityCount(world, entity)
		if count < craftConsumedAmount(craftCostPct, recipeInput.Amount) {
			return false, nil
		}
	}
	for _, tool := range recipe.Tools {
		if !tool.MetBy(grades) {
			return false, nil
		}
	}

	return true, nil
}

// craftMods は actor のクラフト倍率を返す
func craftMods(world w.World, actor ecs.Entity) (craftCost, smithQuality consts.Percent) {
	return query.ProficiencyValue(world, actor, rawschema.ProficiencyIdCraftCost),
		query.ProficiencyValue(world, actor, rawschema.ProficiencyIdSmithQuality)
}

// craftConsumedAmount は CraftCost 倍率を掛けた実消費量。最低でも1は消費する
func craftConsumedAmount(craftCostPct consts.Percent, amount int) int {
	return max(craftCostPct.ApplyInt(amount), 1)
}

// consumeMaterials は actor のバックパックからクラフトに必要な素材を消費する。
// craftCostPctは素材消費量の倍率%で、100が基準。低いほど素材が節約できる。
func consumeMaterials(world w.World, actor ecs.Entity, goal rawschema.ItemId, craftCostPct consts.Percent) error {
	recipe, ok := recipeOf(world, goal)
	if !ok {
		return fmt.Errorf("%w: %s", errRecipeNotFound, goal)
	}
	for _, recipeInput := range recipe.Inputs {
		consumed := craftConsumedAmount(craftCostPct, recipeInput.Amount)
		if err := lifecycle.ChangeStackCount(world, actor, recipeInput.ID, -consumed); err != nil {
			return err
		}
	}
	return nil
}

// recipeOf は name のレシピを返す。レシピが無ければ ok は偽
func recipeOf(world w.World, name rawschema.ItemId) (*gc.Recipe, bool) {
	spec, err := raw.NewRecipeSpec(world.Resources.RawMaster, name)
	if err != nil || spec.Recipe == nil {
		return nil, false
	}
	return spec.Recipe, true
}

// randomize はアイテムにランダム値を設定する。
// smithQualityPctは品質倍率%で、100が基準。高いほどボーナスが大きくなる。
func randomize(world w.World, entity ecs.Entity, smithQualityPct consts.Percent) {
	// 基準からの乖離を10%刻みでボーナス段階に換算する。倍率そのものでなく段数なので int で扱う
	qualityBonus := (int(smithQualityPct) - int(consts.PercentBase)) / 10

	if world.Components.Melee.Has(entity) {
		melee := world.Components.Melee.Get(entity)
		melee.Accuracy += (-10 + rand.IntN(20)) + qualityBonus
		melee.Damage += (-5 + rand.IntN(15)) + qualityBonus
	}
	if world.Components.Fire.Has(entity) {
		fire := world.Components.Fire.Get(entity)
		fire.Accuracy += (-10 + rand.IntN(20)) + qualityBonus
		fire.Damage += (-5 + rand.IntN(15)) + qualityBonus
	}
	if world.Components.Wearable.Has(entity) {
		wearable := world.Components.Wearable.Get(entity)
		wearable.Defense += (-4 + rand.IntN(20)) + qualityBonus
	}
}
