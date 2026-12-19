package query

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
)

func TestAbilitiesOf_自分の装備の補正を足す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	owner := world.ECS.NewEntity()
	world.Components.Abilities.Add(owner, &gc.Abilities{
		Vitality:  gc.Ability{Base: 1},
		Strength:  gc.Ability{Base: 2},
		Sensation: gc.Ability{Base: 3},
		Dexterity: gc.Ability{Base: 4},
		Agility:   gc.Ability{Base: 5},
		Defense:   gc.Ability{Base: 6},
	})
	other := world.ECS.NewEntity()
	world.Components.Abilities.Add(other, &gc.Abilities{})

	armor := world.ECS.NewEntity()
	world.Components.Wearable.Add(armor, &gc.Wearable{Defense: 10, EquipBonus: gc.EquipBonus{Vitality: 1, Strength: 2, Sensation: 3, Dexterity: 4, Agility: 5}})
	world.Components.LocationEquipped.Add(armor, &gc.LocationEquipped{Owner: owner})
	othersArmor := world.ECS.NewEntity()
	world.Components.Wearable.Add(othersArmor, &gc.Wearable{Defense: 100})
	world.Components.LocationEquipped.Add(othersArmor, &gc.LocationEquipped{Owner: other})

	got, ok := AbilitiesOf(world, owner)
	assert.True(t, ok)
	assert.Equal(t, gc.AbilityTotals{
		Vitality:  gc.AbilityValue{Base: 1, Modifier: 1},
		Strength:  gc.AbilityValue{Base: 2, Modifier: 2},
		Sensation: gc.AbilityValue{Base: 3, Modifier: 3},
		Dexterity: gc.AbilityValue{Base: 4, Modifier: 4},
		Agility:   gc.AbilityValue{Base: 5, Modifier: 5},
		Defense:   gc.AbilityValue{Base: 6, Modifier: 10},
	}, got)
}

func TestAbilitiesOf_能力値を持たなければ偽(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	got, ok := AbilitiesOf(world, world.ECS.NewEntity())
	assert.False(t, ok)
	assert.Equal(t, gc.AbilityTotals{}, got)
}
