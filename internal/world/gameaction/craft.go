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
	errRecipeNotFound        = errors.New("recipe not found")
	errInsufficientMaterials = errors.New("insufficient materials")
)

// Craft は crafter のバックパックの素材を使ってアイテムをクラフトし、crafter のバックパックへ入れる
func Craft(world w.World, crafter ecs.Entity, name string) (ecs.Entity, error) {
	canCraft, err := CanCraft(world, crafter, name)
	if err != nil {
		return gc.InvalidEntity, err
	}
	if !canCraft {
		return gc.InvalidEntity, errInsufficientMaterials
	}

	craftCostPct, smithQualityPct := craftMods(world, crafter)

	// 完成品を生成する前に素材を消費する。生成が先だと、CraftCost が100%を超えて消費が
	// 失敗したとき完成品だけが手元に残る。CanCraft と同じ実消費量を先に引くことで整合させる
	if err := consumeMaterials(world, crafter, name, craftCostPct); err != nil {
		return gc.InvalidEntity, fmt.Errorf("failed to consume materials: %w", err)
	}

	resultEntity, err := lifecycle.SpawnItemInBackpack(world, name, 1, crafter)
	if err != nil {
		return gc.InvalidEntity, fmt.Errorf("failed to generate item: %w", err)
	}
	randomize(world, resultEntity, smithQualityPct)

	return resultEntity, nil
}

// CanCraft は所持数と実消費量を比較してクラフト可能か判定する。実消費量は CraftCost 倍率込みで、
// consumeMaterials と同じ式にして判定と消費のズレをなくす
func CanCraft(world w.World, crafter ecs.Entity, name string) (bool, error) {
	required := requiredMaterials(world, name)
	if len(required) == 0 {
		return false, fmt.Errorf("%w: %s", errRecipeNotFound, name)
	}

	craftCostPct, _ := craftMods(world, crafter)
	for _, recipeInput := range required {
		entity, found := query.FindStackInInventory(world, crafter, recipeInput.ID)
		if !found {
			return false, nil
		}
		count := query.GetEntityCount(world, entity)
		if count < craftConsumedAmount(craftCostPct, recipeInput.Amount) {
			return false, nil
		}
	}

	return true, nil
}

// craftMods は crafter のクラフト倍率を返す
func craftMods(world w.World, crafter ecs.Entity) (craftCost, smithQuality consts.Percent) {
	return query.ProficiencyValue(world, crafter, rawschema.ProficiencyIdCraftCost),
		query.ProficiencyValue(world, crafter, rawschema.ProficiencyIdSmithQuality)
}

// craftConsumedAmount は CraftCost 倍率を掛けた実消費量。最低でも1は消費する
func craftConsumedAmount(craftCostPct consts.Percent, amount int) int {
	return max(craftCostPct.ApplyInt(amount), 1)
}

// consumeMaterials はアイテムクラフトに必要な素材を消費する。
// craftCostPctは素材消費量の倍率%で、100が基準。低いほど素材が節約できる。
func consumeMaterials(world w.World, crafter ecs.Entity, goal string, craftCostPct consts.Percent) error {
	for _, recipeInput := range requiredMaterials(world, goal) {
		consumed := craftConsumedAmount(craftCostPct, recipeInput.Amount)
		err := lifecycle.ChangeStackCount(world, crafter, recipeInput.ID, -consumed)
		if err != nil {
			return err
		}
	}
	return nil
}

// requiredMaterials は指定したレシピに必要な素材一覧
func requiredMaterials(world w.World, need string) []gc.RecipeInput {
	rawMaster := world.Resources.RawMaster

	spec, err := raw.NewRecipeSpec(rawMaster, need)
	if err != nil {
		return []gc.RecipeInput{}
	}

	if spec.Recipe == nil {
		return []gc.RecipeInput{}
	}

	return spec.Recipe.Inputs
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
