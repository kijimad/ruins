package query

import (
	gc "github.com/kijimaD/ruins/internal/components"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// AbilitiesOf は entity の能力値に、装備している物の補正を足して導く。Abilities を持たなければ ok は偽。
// 退避中のステージに束縛された装備も数える。拾った物は拾ったステージの StageBound を持ったままなので、
// 現ステージだけを数えると別のステージへ移ったとたんに補正が消える。持ち主で絞るので、ほかの体の装備は混ざらない
func AbilitiesOf(world w.World, entity ecs.Entity) (gc.AbilityTotals, bool) {
	if !world.Components.Abilities.Has(entity) {
		return gc.AbilityTotals{}, false
	}
	var modifiers gc.AbilityTotals
	q := ecs.NewFilter2[gc.LocationEquipped, gc.Wearable](world.ECS).Query()
	for q.Next() {
		equipped, wearable := q.Get()
		if equipped.Owner == entity {
			addWearable(&modifiers, wearable)
		}
	}
	return abilitiesWith(world, entity, modifiers)
}

// equipModifiersByOwner は AbilitiesOf と同じ装備の補正を、持ち主ごとに1回の走査で集める。
// 多くの体の能力値を続けて導くときに使い、体ごとに装備を走査し直さない
func equipModifiersByOwner(world w.World) map[ecs.Entity]gc.AbilityTotals {
	byOwner := map[ecs.Entity]gc.AbilityTotals{}
	q := ecs.NewFilter2[gc.LocationEquipped, gc.Wearable](world.ECS).Query()
	for q.Next() {
		equipped, wearable := q.Get()
		modifiers := byOwner[equipped.Owner]
		addWearable(&modifiers, wearable)
		byOwner[equipped.Owner] = modifiers
	}
	return byOwner
}

// abilitiesWith は entity の素の能力値に、集めた補正 modifiers の Modifier を足す
func abilitiesWith(world w.World, entity ecs.Entity, modifiers gc.AbilityTotals) (gc.AbilityTotals, bool) {
	if !world.Components.Abilities.Has(entity) {
		return gc.AbilityTotals{}, false
	}
	abils := world.Components.Abilities.Get(entity)
	modifiers.Vitality.Base = abils.Vitality.Base
	modifiers.Strength.Base = abils.Strength.Base
	modifiers.Sensation.Base = abils.Sensation.Base
	modifiers.Dexterity.Base = abils.Dexterity.Base
	modifiers.Agility.Base = abils.Agility.Base
	modifiers.Defense.Base = abils.Defense.Base
	return modifiers, true
}

func addWearable(totals *gc.AbilityTotals, wearable *gc.Wearable) {
	totals.Defense.Modifier += wearable.Defense
	totals.Vitality.Modifier += wearable.EquipBonus.Vitality
	totals.Strength.Modifier += wearable.EquipBonus.Strength
	totals.Sensation.Modifier += wearable.EquipBonus.Sensation
	totals.Dexterity.Modifier += wearable.EquipBonus.Dexterity
	totals.Agility.Modifier += wearable.EquipBonus.Agility
}
