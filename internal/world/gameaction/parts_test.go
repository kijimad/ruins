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

func TestReplacePart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		items   []rawschema.ItemId
		wantErr error
	}{
		{name: "道具と予備の部品があれば取り替える", items: []rawschema.ItemId{"monkey_wrench", "bicycle_rear"}},
		{name: "道具が無ければ取り替えない", items: []rawschema.ItemId{"bicycle_rear"}, wantErr: errCannotReplace},
		{name: "予備の部品が無ければ取り替えない", items: []rawschema.ItemId{"monkey_wrench"}, wantErr: ErrNoSparePart},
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
			old := query.BodyFrames(world, bike)[1]
			world.Components.Charge.Get(old).Current = 0
			for _, id := range tt.items {
				_, err := lifecycle.SpawnBackpackItem(world, id, 1)
				require.NoError(t, err)
			}

			spare, err := ReplacePart(world, player, old)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, []any{true, true}, []any{world.Components.Prop.Has(old), query.FrameBroken(world, old)}, "壊れた部品が付いたまま")
				return
			}
			require.NoError(t, err)
			_, wrench := query.FindStackInInventory(world, player, "monkey_wrench")
			assert.Equal(t, []any{true, true, true}, []any{
				world.Components.Item.Has(old),
				world.Components.Prop.Has(spare),
				wrench,
			}, "壊れた部品は持ち物へ入り、予備の部品が付き、道具は残る")
			assert.Empty(t, query.BrokenFrames(world, bike))
		})
	}
}

func TestWeldPart(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		items    []rawschema.ItemId
		mechanic int
		current  int
		wantErr  error
	}{
		{name: "溶接機と材料と知識があれば耐久を満たし材料を使う", items: []rawschema.ItemId{"welder", "scrap_iron"}, mechanic: 1, current: 3},
		{name: "溶接機が無ければ直さない", items: []rawschema.ItemId{"scrap_iron"}, mechanic: 1, current: 3, wantErr: errCannotWeld},
		{name: "知識が足りなければ直さない", items: []rawschema.ItemId{"welder", "scrap_iron"}, current: 3, wantErr: errCannotWeld},
		{name: "傷んでいなければ直さない", items: []rawschema.ItemId{"welder", "scrap_iron"}, mechanic: 1, current: 40, wantErr: ErrPartIntact},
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
