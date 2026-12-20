package query

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
)

func TestPropHardness(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	machine := world.ECS.NewEntity()
	world.Components.Prop.Add(machine, &gc.Prop{})
	world.Components.RawID.Add(machine, &gc.RawID{ID: "vending_machine"})
	crate := world.ECS.NewEntity()
	world.Components.Prop.Add(crate, &gc.Prop{})
	world.Components.RawID.Add(crate, &gc.RawID{ID: "wooden_crate"})
	notProp := world.ECS.NewEntity()
	world.Components.RawID.Add(notProp, &gc.RawID{ID: "vending_machine"})

	assert.Equal(t, []int{15, 0, 0}, []int{
		PropHardness(world, machine), PropHardness(world, crate), PropHardness(world, notProp),
	})
}
