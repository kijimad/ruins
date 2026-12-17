package gameaction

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

func TestApplyHealing(t *testing.T) {
	t.Parallel()

	t.Run("HPが回復する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "bat")
		require.NoError(t, err)
		hp := world.Components.HP.Get(entity)
		hp.Max = 100
		hp.Current = 50

		actual := ApplyHealing(world, entity, 30)
		assert.Equal(t, 30, actual)

		assert.Equal(t, 80, world.Components.HP.Get(entity).Current)
	})

	t.Run("最大HPを超えない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "bat")
		require.NoError(t, err)
		hp := world.Components.HP.Get(entity)
		hp.Max = 100
		hp.Current = 90

		actual := ApplyHealing(world, entity, 50)
		assert.Equal(t, 10, actual, "実際の回復量は10のみ")

		assert.Equal(t, 100, world.Components.HP.Get(entity).Current)
	})

	t.Run("HP満タンなら回復量は0", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// SpawnEnemy が FullRecover で満タンにするため、満タン状態は手で作らない
		entity, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "bat")
		require.NoError(t, err)

		actual := ApplyHealing(world, entity, 10)
		assert.Equal(t, 0, actual)
	})
}

func TestReactToHostileAction(t *testing.T) {
	t.Parallel()

	// AIの状態遷移のみを検証する純ロジックのため、対応するスポーンを介さず
	// SoloAI だけを手付与したエンティティで確認する。
	t.Run("CombatIgnoreはCombatAttackに変化する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		world.Components.SoloAI.Add(entity, &gc.SoloAI{CombatDefault: rawschema.Ignore, CombatCurrent: rawschema.Ignore})

		reactToHostileAction(world, entity)

		solo := world.Components.SoloAI.Get(entity)
		assert.Equal(t, rawschema.Attack, solo.CombatCurrent)
		assert.Equal(t, rawschema.Ignore, solo.CombatDefault)
	})

	t.Run("CombatEvadeは変化しない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		world.Components.SoloAI.Add(entity, &gc.SoloAI{CombatDefault: rawschema.Evade, CombatCurrent: rawschema.Evade})

		reactToHostileAction(world, entity)

		solo := world.Components.SoloAI.Get(entity)
		assert.Equal(t, rawschema.Evade, solo.CombatCurrent)
		assert.Equal(t, rawschema.Evade, solo.CombatDefault)
	})

	t.Run("CombatAttackは変化しない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		world.Components.SoloAI.Add(entity, &gc.SoloAI{CombatDefault: rawschema.Attack, CombatCurrent: rawschema.Attack})

		reactToHostileAction(world, entity)

		solo := world.Components.SoloAI.Get(entity)
		assert.Equal(t, rawschema.Attack, solo.CombatCurrent)
	})

	t.Run("AIがないエンティティではpanicしない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()

		assert.NotPanics(t, func() {
			reactToHostileAction(world, entity)
		})
	})
}

func TestApplyDamage_Prop(t *testing.T) {
	t.Parallel()

	t.Run("ダメージでHPが減少する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		source, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)

		// crate は HP30 の破壊可能プロップ
		prop, err := lifecycle.SpawnProp(world, "crate", 5, 5)
		require.NoError(t, err)

		ApplyDamage(world, prop, 10, source)

		hp := world.Components.HP.Get(prop)
		assert.Equal(t, 20, hp.Current)
		assert.False(t, world.Components.Dead.Has(prop))
	})

	t.Run("HPが0になるとDeadが付与される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		source, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)

		prop, err := lifecycle.SpawnProp(world, "crate", 5, 5)
		require.NoError(t, err)
		// 一撃で倒せるよう残HPを下げる
		world.Components.HP.Get(prop).Current = 10

		ApplyDamage(world, prop, 10, source)

		hp := world.Components.HP.Get(prop)
		assert.Equal(t, 0, hp.Current)
		assert.True(t, world.Components.Dead.Has(prop))
	})

	t.Run("過剰ダメージでもHPは0で止まる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		source, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)

		prop, err := lifecycle.SpawnProp(world, "crate", 5, 5)
		require.NoError(t, err)
		world.Components.HP.Get(prop).Current = 5

		ApplyDamage(world, prop, 100, source)

		hp := world.Components.HP.Get(prop)
		assert.Equal(t, 0, hp.Current)
		assert.True(t, world.Components.Dead.Has(prop))
	})
}

func TestApplyDamage_プレイヤーが置物を壊すと壊れたログが出る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	prop, err := lifecycle.SpawnProp(world, "crate", 2, 1)
	require.NoError(t, err)
	world.Components.HP.Get(prop).Current = 1

	ApplyDamage(world, prop, 1, player)

	assert.Equal(t, []string{query.GetEntityName(prop, world) + query.T(world, " was destroyed.")}, query.GetGameLog(world).GetRecent(1))
}
