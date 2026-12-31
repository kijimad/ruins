package gameaction

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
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
			rear := query.BodyFrames(world, bike)[1]
			for _, id := range tt.items {
				_, err := lifecycle.SpawnBackpackItem(world, id, 1)
				require.NoError(t, err)
			}

			target := rear
			if tt.loose {
				target, err = lifecycle.SpawnBackpackItem(world, "bicycle_rear", 1)
				require.NoError(t, err)
			}

			err = RemovePart(world, player, target)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, []any{true, 0}, []any{world.Components.Prop.Has(rear), len(query.MissingSlots(world, bike))}, "部品は付いたまま")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []any{player, 1}, []any{world.Components.LocationInBackpack.Get(rear).Owner, len(query.MissingSlots(world, bike))})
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
		{name: "道具があり種類の合う部品なら付ける", part: "bicycle_rear", tool: true},
		{name: "道具が無ければ付けない", part: "bicycle_rear", wantErr: errCannotMount},
		{name: "種類の違う部品は付けない", part: "bicycle_front", tool: true, wantErr: lifecycle.ErrFrameKindMismatch},
		{name: "欠けたマスに物が落ちていれば付けない", part: "bicycle_rear", tool: true, litter: true, wantErr: lifecycle.ErrSlotFilled},
		{name: "ほかの者の持ち物の部品は付けない", part: "bicycle_rear", tool: true, othersPart: true, wantErr: lifecycle.ErrNotFrame},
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
			lifecycle.Destroy(world, []ecs.Entity{query.BodyFrames(world, bike)[1]})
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
				assert.Equal(t, []any{true, 1}, []any{world.Components.LocationInBackpack.Has(part), len(query.MissingSlots(world, bike))}, "部品は持ち物のまま")
				_, wrench := query.FindStackInInventory(world, player, "monkey_wrench")
				assert.Equal(t, tt.tool, wrench, "道具は使わない")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []any{rearAt, true}, []any{world.Components.GridElement.Get(part).Coord, query.Drivable(world, bike)})
		})
	}
}

func TestWeldPart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		items      []rawschema.ItemId
		mechanic   int
		current    int
		inBackpack bool
		offBody    bool
		wantErr    error
	}{
		{name: "溶接機と材料と知識があれば耐久を満たし材料を使う", items: []rawschema.ItemId{"welder", "scrap_iron"}, mechanic: 1, current: 3},
		{name: "溶接機が無ければ直さない", items: []rawschema.ItemId{"scrap_iron"}, mechanic: 1, current: 3, wantErr: errCannotWeld},
		{name: "知識が足りなければ直さない", items: []rawschema.ItemId{"welder", "scrap_iron"}, current: 3, wantErr: errCannotWeld},
		{name: "傷んでいなければ直さない", items: []rawschema.ItemId{"welder", "scrap_iron"}, mechanic: 1, current: 40, wantErr: ErrPartIntact},
		{name: "持ち物の部品も付けずに直す", items: []rawschema.ItemId{"welder", "scrap_iron"}, mechanic: 1, current: 3, inBackpack: true},
		{name: "立っていない車体の部品は直さない", items: []rawschema.ItemId{"welder", "scrap_iron"}, mechanic: 1, current: 3, offBody: true, wantErr: errNotPart},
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
			frame := query.BodyFrames(world, bike)[0]
			if tt.inBackpack {
				frame, err = lifecycle.SpawnBackpackItem(world, "bicycle_front", 1)
				require.NoError(t, err)
			}
			if tt.offBody {
				world.Components.GridElement.Get(player).Coord = plane.Coord[consts.Tile]{X: 2, Y: 2}
			}
			world.Components.Charge.Get(frame).Current = tt.current
			for _, id := range tt.items {
				_, err := lifecycle.SpawnBackpackItem(world, id, 1)
				require.NoError(t, err)
			}
			world.Components.Skills.Get(player).Get("mechanic").Value = tt.mechanic

			err = WeldPart(world, player, frame)

			_, scrap := query.FindStackInInventory(world, player, "scrap_iron")
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, []any{tt.current, true}, []any{world.Components.Charge.Get(frame).Current, scrap}, "耐久も材料も変わらない")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, []any{40, false}, []any{world.Components.Charge.Get(frame).Current, scrap}, "耐久を上限まで満たし、材料を使う")
		})
	}
}

func TestInstallPart_乗り物の位置のマスの部品が欠けても付けられる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	at := plane.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, at.Add(plane.Coord[consts.Tile]{Y: 1}), "ash")
	require.NoError(t, err)
	bike, err := lifecycle.SpawnVehicle(world, "bicycle", at)
	require.NoError(t, err)
	lifecycle.Destroy(world, []ecs.Entity{query.BodyFrames(world, bike)[0]})
	_, err = lifecycle.SpawnBackpackItem(world, "monkey_wrench", 1)
	require.NoError(t, err)
	front, err := lifecycle.SpawnBackpackItem(world, "bicycle_front", 1)
	require.NoError(t, err)
	active, ok := query.ActiveVehicle(world)
	require.False(t, ok && active == bike, "前提: 部品の欠けた乗り物は今の乗り物にしない")

	require.NoError(t, InstallPart(world, player, bike, front, at))

	active, ok = query.ActiveVehicle(world)
	assert.Equal(t, []any{2, true, bike, true}, []any{len(query.BodyTiles(world, bike)), query.Drivable(world, bike), active, ok},
		"位置のマスに部品が無くても車体は2マスのままで、付け直すと運転できる今の乗り物になる")
}
