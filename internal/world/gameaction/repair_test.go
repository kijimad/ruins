package gameaction

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRepairCheck_壊れた自転車に要る物を材料と道具と知識の順に並べる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetUserSettings(world).Language = "en"
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	bike, err := lifecycle.SpawnProp(world, "broken_bicycle", 11, 10)
	require.NoError(t, err)
	_, err = lifecycle.SpawnBackpackItem(world, "rusted_chain", 1)
	require.NoError(t, err)

	check, ok := RepairCheck(world, player, bike)
	require.True(t, ok)

	assert.Equal(t, []RequirementLine{
		{Label: "Rusted Chain 1/1", Met: true},
		{Label: "Brown Gear 0/1", Met: false},
		{Label: "Prying 0/1", Met: false},
		{Label: "Mechanic 0/1", Met: false},
	}, check.Lines(world))
	assert.False(t, check.Met())
}

func TestRepairCheck_直し方を持たない物は確かめない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	carpet, err := lifecycle.SpawnProp(world, "carpet", 11, 10)
	require.NoError(t, err)

	_, ok := RepairCheck(world, player, carpet)
	assert.False(t, ok)
}

func TestRepair(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		items    []rawschema.ItemId
		mechanic int
		wantErr  error
	}{
		{name: "揃っていれば材料を使い、置物のマスを位置にして乗り物を停める", items: []rawschema.ItemId{"rusted_chain", "brown_gear", "monkey_wrench"}, mechanic: 1},
		{name: "知識が足りなければ直さない", items: []rawschema.ItemId{"rusted_chain", "brown_gear", "monkey_wrench"}, wantErr: errCannotRepair},
		{name: "部品が足りなければ直さない", items: []rawschema.ItemId{"rusted_chain", "monkey_wrench"}, mechanic: 1, wantErr: errCannotRepair},
		{name: "道具が無ければ直さない", items: []rawschema.ItemId{"rusted_chain", "brown_gear"}, mechanic: 1, wantErr: errCannotRepair},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
			require.NoError(t, err)
			bike, err := lifecycle.SpawnProp(world, "broken_bicycle", 12, 10)
			require.NoError(t, err)
			for _, id := range tt.items {
				_, err := lifecycle.SpawnBackpackItem(world, id, 1)
				require.NoError(t, err)
			}
			world.Components.Skills.Get(player).Get("mechanic").Value = tt.mechanic

			vehicle, err := Repair(world, player, bike)

			_, chain := query.FindStackInInventory(world, player, "rusted_chain")
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, []bool{true, true}, []bool{world.ECS.Alive(bike), chain}, "置物も材料も残る")
				return
			}
			require.NoError(t, err)
			_, wrench := query.FindStackInInventory(world, player, "monkey_wrench")
			assert.Equal(t, []any{false, false, true, plane.Coord[consts.Tile]{X: 12, Y: 10}, rawschema.VehicleId("bicycle"), true}, []any{
				world.ECS.Alive(bike),
				chain,
				wrench,
				world.Components.GridElement.Get(vehicle).Coord,
				world.Components.VehicleSource.Get(vehicle).ID,
				world.Components.Deployed.Has(vehicle),
			}, "置物は消え、材料は使い、道具は残り、置物のあったマスを位置にした自転車が停まる")
		})
	}
}

func TestRepair_停める所が無ければ何も変えない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	bike, err := lifecycle.SpawnProp(world, "broken_bicycle", 12, 10)
	require.NoError(t, err)
	for _, id := range []rawschema.ItemId{"rusted_chain", "brown_gear", "monkey_wrench"} {
		_, err := lifecycle.SpawnBackpackItem(world, id, 1)
		require.NoError(t, err)
	}
	world.Components.Skills.Get(player).Get("mechanic").Value = 1
	// 自転車の後ろの半分が入るマスを残さない
	for y := range consts.Tile(40) {
		for x := range consts.Tile(40) {
			if (x == 10 && y == 10) || (x == 12 && y == 10) {
				continue
			}
			_, err := lifecycle.SpawnTile(world, consts.TileNameWall, x, y, nil)
			require.NoError(t, err)
		}
	}
	query.InvalidateSpatialIndex(world)

	_, err = Repair(world, player, bike)

	require.ErrorIs(t, err, ErrNoSpaceForRepair)
	_, chain := query.FindStackInInventory(world, player, "rusted_chain")
	assert.Equal(t, []bool{true, true}, []bool{world.ECS.Alive(bike), chain}, "置物も材料も残る")
}

func TestRepair_乗り物を作れなければ何も変えない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	bike, err := lifecycle.SpawnProp(world, "broken_bicycle", 12, 10)
	require.NoError(t, err)
	for _, id := range []rawschema.ItemId{"rusted_chain", "brown_gear", "monkey_wrench"} {
		_, err := lifecycle.SpawnBackpackItem(world, id, 1)
		require.NoError(t, err)
	}
	world.Components.Skills.Get(player).Get("mechanic").Value = 1
	raws := world.Resources.RawMaster
	raws.Vehicles = &[]rawschema.Vehicle{{Id: "bicycle", Name: "Bicycle", Body: []rawschema.VehicleBodyTile{
		{Frame: "bicycle_front"},
		{Dy: 1, Frame: "no_such_frame"},
	}}}
	world.Resources.RawMaster = raws

	_, err = Repair(world, player, bike)

	require.Error(t, err)
	_, chain := query.FindStackInInventory(world, player, "rusted_chain")
	assert.Equal(t, []bool{true, true}, []bool{world.ECS.Alive(bike), chain}, "置物も材料も残る")
}
