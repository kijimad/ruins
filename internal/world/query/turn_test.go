package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCanPlayerAct(t *testing.T) {
	t.Parallel()

	t.Run("プレイヤーターンかつAP>=0なら行動可能", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
		require.NoError(t, err)

		// TurnBasedコンポーネントを追加する
		world.Components.TurnBased.Set(player, &gc.TurnBased{
			AP: gc.IntPool{Max: 100, Current: 100},
		})

		state := query.GetTurnState(world)
		require.NotNil(t, state)
		state.Phase = gc.TurnPhasePlayer

		assert.True(t, query.CanPlayerAct(world))
	})

	t.Run("AIフェーズでは行動不可", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
		require.NoError(t, err)

		world.Components.TurnBased.Set(player, &gc.TurnBased{
			AP: gc.IntPool{Max: 100, Current: 100},
		})

		state := query.GetTurnState(world)
		require.NotNil(t, state)
		state.Phase = gc.TurnPhaseAI

		assert.False(t, query.CanPlayerAct(world))
	})

	t.Run("APが負の場合は行動不可", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
		require.NoError(t, err)

		world.Components.TurnBased.Set(player, &gc.TurnBased{
			AP: gc.IntPool{Max: 100, Current: -1},
		})

		state := query.GetTurnState(world)
		require.NotNil(t, state)
		state.Phase = gc.TurnPhasePlayer

		assert.False(t, query.CanPlayerAct(world))
	})

	t.Run("プレイヤーエンティティが存在しない場合は行動不可", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		assert.False(t, query.CanPlayerAct(world))
	})

	t.Run("プレイヤーがTurnBasedを持たない場合は行動不可", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})

		state := query.GetTurnState(world)
		require.NotNil(t, state)
		state.Phase = gc.TurnPhasePlayer

		assert.False(t, query.CanPlayerAct(world))
	})
}

func TestConsumeActionPoints(t *testing.T) {
	t.Parallel()

	t.Run("APを消費できる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
		require.NoError(t, err)

		world.Components.TurnBased.Set(player, &gc.TurnBased{
			AP: gc.IntPool{Max: 100, Current: 100},
		})

		ok := query.ConsumeActionPoints(world, player, 30)
		assert.True(t, ok)

		tb := world.Components.TurnBased.Get(player)
		assert.Equal(t, 70, tb.AP.Current)
	})

	t.Run("TurnBasedがないエンティティではfalseを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// TurnBasedを持たないエンティティを直接作成する
		entity := world.Components.Name.NewEntity(&gc.Name{Name: "dummy"})

		ok := query.ConsumeActionPoints(world, entity, 10)
		assert.False(t, ok)
	})
}

func TestRestoreAllActionPoints(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	tb := world.Components.TurnBased.Get(player)
	initialMax := tb.AP.Max
	tb.AP.Current = 0

	query.RestoreAllActionPoints(world)

	tb = world.Components.TurnBased.Get(player)
	assert.Positive(t, tb.AP.Current, "APが回復している")
	assert.LessOrEqual(t, tb.AP.Current, initialMax, "APは最大値を超えない")
}

func TestRestoreAllActionPoints_持ち主ごとに集めた装備と重さで1体ずつ導いた値と同じになる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	light := world.ECS.NewEntity()
	world.Components.Abilities.Add(light, &gc.Abilities{Agility: gc.Ability{Base: 5}})
	world.Components.TurnBased.Add(light, &gc.TurnBased{})
	ring := world.ECS.NewEntity()
	world.Components.Wearable.Add(ring, &gc.Wearable{EquipBonus: gc.EquipBonus{Agility: 10}})
	world.Components.LocationEquipped.Add(ring, &gc.LocationEquipped{Owner: light})
	heavy := world.ECS.NewEntity()
	world.Components.Abilities.Add(heavy, &gc.Abilities{Agility: gc.Ability{Base: 5}})
	world.Components.TurnBased.Add(heavy, &gc.TurnBased{})
	load := world.ECS.NewEntity()
	world.Components.Weight.Add(load, &gc.Weight{Milligram: consts.MustParseWeight("15 kg")})
	world.Components.LocationInBackpack.Add(load, &gc.LocationInBackpack{Owner: heavy})
	want := map[string][2]int{
		"light": {query.CalculateMaxActionPoints(world, light), query.CalculateSpeed(world, light)},
		"heavy": {query.CalculateMaxActionPoints(world, heavy), query.CalculateSpeed(world, heavy)},
	}

	query.RestoreAllActionPoints(world)

	lightTB, heavyTB := world.Components.TurnBased.Get(light), world.Components.TurnBased.Get(heavy)
	assert.Equal(t, want, map[string][2]int{
		"light": {lightTB.AP.Max, lightTB.Speed},
		"heavy": {heavyTB.AP.Max, heavyTB.Speed},
	})
	assert.Equal(t, map[string][2]int{"light": {145, 130}, "heavy": {115, 98}}, want)
}
