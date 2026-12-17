package gameaction

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConsumeCharge_尽きる前は残る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	broom, err := lifecycle.SpawnFieldItem(world, "broom", 3, 4, 1)
	require.NoError(t, err)

	ConsumeCharge(world, broom, 1)

	require.True(t, world.ECS.Alive(broom))
	assert.Equal(t, 79, world.Components.Charge.Get(broom).Current)
}

func TestConsumeCharge_耐久を超えて減らしても尽きて消える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	broom, err := lifecycle.SpawnFieldItem(world, "broom", 3, 4, 1)
	require.NoError(t, err)

	ConsumeCharge(world, broom, 1000)

	assert.False(t, world.ECS.Alive(broom))
}

func TestConsumeCharge_ほかの者の武器が尽きてもログを出さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	enemy := world.ECS.NewEntity()
	broom, err := lifecycle.SpawnFieldItem(world, "broom", 3, 4, 1)
	require.NoError(t, err)
	lifecycle.MoveToEquip(world, broom, enemy, gc.SlotHand1)
	before := query.GetGameLog(world).Count()

	ConsumeCharge(world, broom, 80)

	assert.False(t, world.ECS.Alive(broom))
	assert.Equal(t, before, query.GetGameLog(world).Count())
}

func TestConsumeCharge_減っていく途中はログを出さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	broom, err := lifecycle.SpawnFieldItem(world, "broom", 3, 4, 1)
	require.NoError(t, err)
	lifecycle.MoveToEquip(world, broom, player, gc.SlotHand2)
	logs := query.GetGameLog(world).Count()

	ConsumeCharge(world, broom, 1)

	assert.Equal(t, logs, query.GetGameLog(world).Count(), "減ってもログは出さない")
}

func TestConsumeCharge_プレイヤーの物が尽きるとログを出す(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		place func(world w.World, item, player ecs.Entity) error
	}{
		{name: "手持ち欄の武器は使い切ると消える", place: func(world w.World, item, player ecs.Entity) error {
			lifecycle.MoveToEquip(world, item, player, gc.SlotHand1)
			return nil
		}},
		{name: "バックパックの武器も使い切ると消える", place: lifecycle.MoveToBackpack},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			item, err := lifecycle.SpawnFieldItem(world, "iron_sword", 3, 4, 1)
			require.NoError(t, err)
			require.NoError(t, tt.place(world, item, player))
			world.Components.Charge.Get(item).Current = 1
			name := query.GetEntityName(item, world)
			logs := query.GetGameLog(world).Count()

			ConsumeCharge(world, item, 1)

			assert.False(t, world.ECS.Alive(item))
			require.Equal(t, logs+1, query.GetGameLog(world).Count())
			assert.Equal(t, query.T(world, "%s is used up.", name), query.GetGameLog(world).GetRecentEntries(1)[0].Text())
		})
	}
}
