package query

import (
	gc "github.com/kijimaD/ruins/internal/components"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// AbilitiesOf は entity の能力値に、装備している物の補正を足して導く。Abilities を持たなければ ok は偽
func AbilitiesOf(world w.World, entity ecs.Entity) (gc.AbilityTotals, bool) {
	if !world.Components.Abilities.Has(entity) {
		return gc.AbilityTotals{}, false
	}
	abils := world.Components.Abilities.Get(entity)
	totals := gc.AbilityTotals{
		Vitality:  gc.AbilityValue{Base: abils.Vitality.Base},
		Strength:  gc.AbilityValue{Base: abils.Strength.Base},
		Sensation: gc.AbilityValue{Base: abils.Sensation.Base},
		Dexterity: gc.AbilityValue{Base: abils.Dexterity.Base},
		Agility:   gc.AbilityValue{Base: abils.Agility.Base},
		Defense:   gc.AbilityValue{Base: abils.Defense.Base},
	}
	q := ActiveFilter2[gc.LocationEquipped, gc.Wearable](world).Query()
	for q.Next() {
		equipped, wearable := q.Get()
		if equipped.Owner != entity {
			continue
		}
		totals.Defense.Modifier += wearable.Defense
		totals.Vitality.Modifier += wearable.EquipBonus.Vitality
		totals.Strength.Modifier += wearable.EquipBonus.Strength
		totals.Sensation.Modifier += wearable.EquipBonus.Sensation
		totals.Dexterity.Modifier += wearable.EquipBonus.Dexterity
		totals.Agility.Modifier += wearable.EquipBonus.Agility
	}
	return totals, true
}
