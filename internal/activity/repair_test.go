package activity

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepairBehavior_Validate_足りない物を並べた理由を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetUserSettings(world).Language = "en"
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	bike, err := lifecycle.SpawnProp(world, "broken_bicycle", 11, 10)
	require.NoError(t, err)
	_, err = lifecycle.SpawnBackpackItem(world, "rusted_chain", 1)
	require.NoError(t, err)

	err = (&RepairBehavior{}).Validate(NewRepairActivity(bike), player, world)

	var ue *UserError
	require.ErrorAs(t, err, &ue)
	assert.Equal(t, "Not enough to repair: Brown Gear 0/1, Prying 0/1, Mechanic 0/1", ue.Msg)
}

func TestRepairBehavior_Validate_手の届かない物は直さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	bike, err := lifecycle.SpawnProp(world, "broken_bicycle", 13, 10)
	require.NoError(t, err)

	err = (&RepairBehavior{}).Validate(NewRepairActivity(bike), player, world)

	require.ErrorIs(t, err, errRepairOutOfReach)
}

func TestRepairBehavior_Validate_停める所が無ければ理由を返し直さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetUserSettings(world).Language = "en"
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	bike, err := lifecycle.SpawnProp(world, "broken_bicycle", 11, 10)
	require.NoError(t, err)
	for _, id := range []rawschema.ItemId{"rusted_chain", "brown_gear", "monkey_wrench"} {
		_, err := lifecycle.SpawnBackpackItem(world, id, 1)
		require.NoError(t, err)
	}
	world.Components.Skills.Get(player).Get("mechanic").Value = 1
	// 自転車の後ろの半分が入るマスを残さない
	for y := range consts.Tile(40) {
		for x := range consts.Tile(40) {
			if (x == 10 && y == 10) || (x == 11 && y == 10) {
				continue
			}
			_, err := lifecycle.SpawnTile(world, consts.TileNameWall, x, y, nil)
			require.NoError(t, err)
		}
	}
	query.InvalidateSpatialIndex(world)

	err = (&RepairBehavior{}).Validate(NewRepairActivity(bike), player, world)

	var ue *UserError
	require.ErrorAs(t, err, &ue)
	assert.Equal(t, "There is no room to repair Broken Bicycle.", ue.Msg)
}

func TestExecuteInteraction_Repair_壊れた自転車を直して乗り物にする(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	bike, err := lifecycle.SpawnProp(world, "broken_bicycle", 11, 10)
	require.NoError(t, err)
	for _, id := range []rawschema.ItemId{"rusted_chain", "brown_gear", "monkey_wrench"} {
		_, err := lifecycle.SpawnBackpackItem(world, id, 1)
		require.NoError(t, err)
	}
	world.Components.Skills.Get(player).Get("mechanic").Value = 1
	require.Contains(t, world.Components.Interactable.Get(bike).Interactions, gc.InteractionRepair, "前提: 壊れた自転車は直す相互作用を持つ")

	_, err = ExecuteInteraction(player, bike, gc.InteractionRepair, world)
	require.NoError(t, err)

	vehicles := query.VehiclesOnStage(world)
	require.Len(t, vehicles, 1)
	assert.Equal(t, []any{false, rawschema.VehicleId("bicycle"), 2}, []any{
		world.ECS.Alive(bike),
		world.Components.VehicleSource.Get(vehicles[0]).ID,
		len(query.BodyTiles(world, vehicles[0])),
	}, "置物は消え、2マスの自転車が停まる")
}
