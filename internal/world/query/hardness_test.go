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
	world.Components.PropSource.Add(machine, &gc.PropSource{ID: "vending_machine"})
	crate := world.ECS.NewEntity()
	world.Components.Prop.Add(crate, &gc.Prop{})
	world.Components.PropSource.Add(crate, &gc.PropSource{ID: "wooden_crate"})
	notProp := world.ECS.NewEntity()
	world.Components.ItemSource.Add(notProp, &gc.ItemSource{ID: "vending_machine"})

	assert.Equal(t, []int{15, 0, 0}, []int{
		PropHardness(world, machine), PropHardness(world, crate), PropHardness(world, notProp),
	})
}
