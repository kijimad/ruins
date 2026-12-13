package activity

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToggleBehavior_持っている物のスイッチを点け消しする(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	lamp := world.ECS.NewEntity()
	world.Components.ItemSwitch.Add(lamp, &gc.ItemSwitch{})
	world.Components.LocationInBackpack.Add(lamp, &gc.LocationInBackpack{Owner: actor})

	_, err := Execute(NewToggleActivity(lamp), actor, world)
	require.NoError(t, err)
	assert.True(t, world.Components.ItemSwitch.Get(lamp).On, "1回目で点く")
	assert.True(t, world.Components.StatsChanged.Has(actor), "持ち主の灯りを写し直させる")
	assert.True(t, query.GetVisionState(world).ConsumePendingUpdate(), "視界を計算し直させる")

	_, err = Execute(NewToggleActivity(lamp), actor, world)
	require.NoError(t, err)
	assert.False(t, world.Components.ItemSwitch.Get(lamp).On, "2回目で消える")
}

func TestToggleBehavior_Validate(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	noSwitch := world.ECS.NewEntity()
	world.Components.LocationInBackpack.Add(noSwitch, &gc.LocationInBackpack{Owner: actor})
	others := world.ECS.NewEntity()
	world.Components.ItemSwitch.Add(others, &gc.ItemSwitch{})
	world.Components.LocationInBackpack.Add(others, &gc.LocationInBackpack{Owner: world.ECS.NewEntity()})

	tb := &ToggleBehavior{}
	require.Error(t, tb.Validate(NewToggleActivity(noSwitch), actor, world), "スイッチを持たない物は点け消しできない")
	require.Error(t, tb.Validate(NewToggleActivity(others), actor, world), "ほかの者の物は点け消しできない")
}

func TestToggleBehavior_尽きた物を点けると燃料が切れているとログに出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	lamp := world.ECS.NewEntity()
	world.Components.Name.Add(lamp, &gc.Name{Name: "Lamp"})
	world.Components.ItemSwitch.Add(lamp, &gc.ItemSwitch{})
	world.Components.Charge.Add(lamp, &gc.Charge{Max: 1500, Current: 0})
	world.Components.LocationInBackpack.Add(lamp, &gc.LocationInBackpack{Owner: actor})

	_, err := Execute(NewToggleActivity(lamp), actor, world)
	require.NoError(t, err)
	entries := query.GetGameLog(world).GetRecentEntries(2)
	require.Len(t, entries, 2)
	assert.Equal(t, query.T(world, "You switched on %s.", "Lamp"), entries[0].Text())
	assert.Equal(t, query.T(world, "%s has no fuel.", "Lamp"), entries[1].Text())
}

func TestToggleBehavior_車体に置いた設備は点け消しでき持ち物の中では点けられない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	placed, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, placed, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	carried, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)

	tb := &ToggleBehavior{}
	require.Error(t, tb.Validate(NewToggleActivity(carried), player, world), "持ち物の設備は点けられない")
	_, err = Execute(NewToggleActivity(placed), player, world)
	require.NoError(t, err)
	assert.True(t, query.IsSwitchedOn(world, placed), "車体に置いた設備は点けられる")
}
