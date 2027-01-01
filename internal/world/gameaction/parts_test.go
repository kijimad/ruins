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

func TestRemovePart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		items   []rawschema.ItemId
		loose   bool
		wantErr error
	}{
		{name: "道具があれば外して持ち物へ入れる", items: []rawschema.ItemId{"monkey_wrench"}},
		{name: "道具が無ければ外さない", wantErr: errCannotMount},
		{name: "車体に付いていない部品は外さず道具も使わない", items: []rawschema.ItemId{"monkey_wrench"}, loose: true, wantErr: errNotPart},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			at := plane.Coord[consts.Tile]{X: 10, Y: 10}
			player, err := lifecycle.SpawnPlayer(world, at, "ash")
			require.NoError(t, err)
			bike, err := lifecycle.SpawnVehicle(world, "bicycle", at)
			require.NoError(t, err)
			pedals := query.PartsAt(world, bike, at.Add(plane.Coord[consts.Tile]{Y: 1}))[1]
			for _, id := range tt.items {
				_, err := lifecycle.SpawnBackpackItem(world, id, 1)
				require.NoError(t, err)
			}
			target := pedals
			if tt.loose {
				target, err = lifecycle.SpawnBackpackItem(world, "bicycle_pedals", 1)
				require.NoError(t, err)
			}

			err = RemovePart(world, player, target)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, []any{true, true}, []any{world.Components.Prop.Has(pedals), query.Drivable(world, bike)}, "部品は付いたまま")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []any{player, false, 2}, []any{
				world.Components.LocationInBackpack.Get(pedals).Owner, query.Drivable(world, bike), len(query.BodyTiles(world, bike)),
			}, "外したペダルは持ち物へ入り、運転できなくなり、車体は2マスのまま")
		})
	}
}

func TestInstallPart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		part       rawschema.ItemId
		tool       bool
		litter     bool
		othersPart bool
		wantErr    error
	}{
		{name: "道具があり付く場所の空いた部品なら付ける", part: "bicycle_pedals", tool: true},
		{name: "道具が無ければ付けない", part: "bicycle_pedals", wantErr: errCannotMount},
		{name: "付く場所が埋まっていれば付けない", part: "bicycle_saddle", tool: true, wantErr: lifecycle.ErrLocationTaken},
		{name: "マスに物が落ちていれば付けない", part: "bicycle_pedals", tool: true, litter: true, wantErr: lifecycle.ErrLocationTaken},
		{name: "ほかの者の持ち物の部品は付けない", part: "bicycle_pedals", tool: true, othersPart: true, wantErr: errNotPart},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			at := plane.Coord[consts.Tile]{X: 10, Y: 10}
			rearAt := at.Add(plane.Coord[consts.Tile]{Y: 1})
			player, err := lifecycle.SpawnPlayer(world, at, "ash")
			require.NoError(t, err)
			bike, err := lifecycle.SpawnVehicle(world, "bicycle", at)
			require.NoError(t, err)
			lifecycle.Destroy(world, query.PartsAt(world, bike, rearAt)[1:2])
			part, err := lifecycle.SpawnBackpackItem(world, tt.part, 1)
			require.NoError(t, err)
			if tt.tool {
				_, err := lifecycle.SpawnBackpackItem(world, "monkey_wrench", 1)
				require.NoError(t, err)
			}
			if tt.litter {
				_, err := lifecycle.SpawnFieldItem(world, "stone", rearAt.X, rearAt.Y, 1)
				require.NoError(t, err)
			}
			if tt.othersPart {
				npc, err := lifecycle.SpawnNeutralNPC(world, plane.Coord[consts.Tile]{X: 3, Y: 3}, "merchant")
				require.NoError(t, err)
				world.Components.LocationInBackpack.Get(part).Owner = npc
			}

			err = InstallPart(world, player, bike, part, rearAt)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, []any{true, false}, []any{world.Components.LocationInBackpack.Has(part), query.Drivable(world, bike)}, "部品は持ち物のまま")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []any{rearAt, true}, []any{world.Components.GridElement.Get(part).Coord, query.Drivable(world, bike)})
		})
	}
}

func TestMovePart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		other   bool
		wantErr error
	}{
		{name: "同じ車体の空いたマスへ移す"},
		{name: "別の車体の部品は移さない", other: true, wantErr: errNotPart},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			at := plane.Coord[consts.Tile]{X: 10, Y: 10}
			player, err := lifecycle.SpawnPlayer(world, at, "ash")
			require.NoError(t, err)
			bike, err := lifecycle.SpawnVehicle(world, "bicycle", at)
			require.NoError(t, err)
			_, err = lifecycle.SpawnBackpackItem(world, "monkey_wrench", 1)
			require.NoError(t, err)
			owner, ownerAt := bike, at
			if tt.other {
				ownerAt = plane.Coord[consts.Tile]{X: 20, Y: 10}
				owner, err = lifecycle.SpawnVehicle(world, "bicycle", ownerAt)
				require.NoError(t, err)
			}
			saddle, ok := query.PartAtLocation(world, owner, ownerAt.Add(plane.Coord[consts.Tile]{Y: 1}), rawschema.PartLocationCenter)
			require.True(t, ok)
			from := world.Components.GridElement.Get(saddle).Coord

			err = MovePart(world, player, bike, saddle, at)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, from, world.Components.GridElement.Get(saddle).Coord, "部品は元のマスのまま")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, at, world.Components.GridElement.Get(saddle).Coord)
		})
	}
}

func TestRepairPart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		items      []rawschema.ItemId
		mechanic   int
		current    int
		inBackpack bool
		wantErr    error
	}{
		{name: "溶接機と材料と知識があれば耐久を満たし材料を使う", items: []rawschema.ItemId{"welder", "scrap_iron"}, mechanic: 1, current: 3},
		{name: "溶接機が無ければ直さない", items: []rawschema.ItemId{"scrap_iron"}, mechanic: 1, current: 3, wantErr: errCannotRepair},
		{name: "溶接機と材料があっても知識が足りなければ直さない", items: []rawschema.ItemId{"welder", "scrap_iron"}, current: 3, wantErr: errCannotRepair},
		{name: "傷んでいなければ直さない", items: []rawschema.ItemId{"welder", "scrap_iron"}, mechanic: 1, current: 40, wantErr: ErrPartIntact},
		{name: "持ち物の部品は直さない", items: []rawschema.ItemId{"welder", "scrap_iron"}, mechanic: 1, current: 3, inBackpack: true, wantErr: errNotPart},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			at := plane.Coord[consts.Tile]{X: 10, Y: 10}
			player, err := lifecycle.SpawnPlayer(world, at, "ash")
			require.NoError(t, err)
			bike, err := lifecycle.SpawnVehicle(world, "bicycle", at)
			require.NoError(t, err)
			part := query.PartsAt(world, bike, at)[0]
			if tt.inBackpack {
				part, err = lifecycle.SpawnBackpackItem(world, "bicycle_wheel", 1)
				require.NoError(t, err)
			}
			world.Components.Charge.Get(part).Current = tt.current
			for _, id := range tt.items {
				_, err := lifecycle.SpawnBackpackItem(world, id, 1)
				require.NoError(t, err)
			}
			world.Components.Skills.Get(player).Get("mechanic").Value = tt.mechanic

			err = RepairPart(world, player, part)

			_, scrap := query.FindStackInInventory(world, player, "scrap_iron")
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, []any{tt.current, true}, []any{world.Components.Charge.Get(part).Current, scrap}, "耐久も材料も変わらない")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []any{40, false}, []any{world.Components.Charge.Get(part).Current, scrap}, "耐久を上限まで満たし、材料を使う")
		})
	}
}

func TestInstallPart_部品をすべて外しても車体は残り付け直すと運転できる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	at := plane.Coord[consts.Tile]{X: 10, Y: 10}
	rearAt := at.Add(plane.Coord[consts.Tile]{Y: 1})
	player, err := lifecycle.SpawnPlayer(world, rearAt, "ash")
	require.NoError(t, err)
	bike, err := lifecycle.SpawnVehicle(world, "bicycle", at)
	require.NoError(t, err)
	_, err = lifecycle.SpawnBackpackItem(world, "monkey_wrench", 1)
	require.NoError(t, err)
	parts := query.BodyFacilities(world, bike)
	for _, p := range parts {
		require.NoError(t, RemovePart(world, player, p))
	}
	empty := []any{len(query.BodyTiles(world, bike)), len(query.BodyFacilities(world, bike)), query.Drivable(world, bike)}

	steps := []struct {
		at plane.Coord[consts.Tile]
		id rawschema.ItemId
	}{{at, "bicycle_wheel"}, {rearAt, "bicycle_wheel"}, {rearAt, "bicycle_saddle"}, {rearAt, "bicycle_pedals"}}
	for _, step := range steps {
		installed := false
		for _, p := range query.InstallableParts(world, player, bike, step.at) {
			if world.Components.ItemSource.Get(p).ID == step.id {
				require.NoError(t, InstallPart(world, player, bike, p, step.at))
				installed = true
				break
			}
		}
		require.True(t, installed, "%s を付けられる", step.id)
	}
	active, ok := query.ActiveVehicle(world)

	assert.Equal(t, []any{2, 0, false}, empty, "部品をすべて外しても車体は2マスのまま残り、運転できない")
	assert.Equal(t, []any{true, bike, true}, []any{query.Drivable(world, bike), active, ok}, "外した部品を付け直すと運転できる今の乗り物になる")
}

func TestInstallPart_部品は乗り物の種類によらずどのフレームにも付く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	at := plane.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, at, "ash")
	require.NoError(t, err)
	van, err := lifecycle.SpawnVehicle(world, "test_van", at)
	require.NoError(t, err)
	_, err = lifecycle.SpawnBackpackItem(world, "monkey_wrench", 1)
	require.NoError(t, err)
	wheel, err := lifecycle.SpawnBackpackItem(world, "bicycle_wheel", 1)
	require.NoError(t, err)

	require.NoError(t, InstallPart(world, player, van, wheel, at))

	assert.Equal(t, []any{at, true}, []any{world.Components.GridElement.Get(wheel).Coord, query.IsPlacedPart(world, wheel)},
		"自転車の車輪もほかの乗り物のフレームに付く")
}
