package systems

import (
	"testing"

	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// spawnerAppearTurn は5日目の夜明けの経過ターン
var spawnerAppearTurn = gc.StartTurnAt(5, gc.TimeDawn)

func TestRaidSystem_次の襲撃のターンちょうどに巣の範囲の敵を襲撃に出し寝ているプレイヤーを起こす(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 5), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at := world.Components.GridElement.Get(player).Add(plane.Coord[consts.Tile]{Y: -20})
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn
	spawner, err := lifecycle.SpawnProp(world, "enemy_spawner", at.X, at.Y)
	require.NoError(t, err)
	guards := make([]ecs.Entity, 0, spawnerCap(world, spawner)/spawnerGuardShare)
	for i := range spawnerCap(world, spawner) / spawnerGuardShare {
		g, err := lifecycle.SpawnNestEnemy(world, spawner, at.Add(plane.Coord[consts.Tile]{X: 1, Y: consts.Tile(i) - 1}), "stray_dog")
		require.NoError(t, err)
		guards = append(guards, g)
	}
	inside, err := lifecycle.SpawnNestEnemy(world, spawner, at.Add(plane.Coord[consts.Tile]{X: 5}), "stray_dog")
	require.NoError(t, err)
	outside, err := lifecycle.SpawnEnemy(world, at.Add(plane.Coord[consts.Tile]{X: 12}), "stray_dog")
	require.NoError(t, err)
	stranger, err := lifecycle.SpawnEnemy(world, at.Add(plane.Coord[consts.Tile]{X: -3}), "stray_dog")
	require.NoError(t, err)
	world.Components.SoloAI.Get(stranger).Movement = rawschema.Stationary
	away, err := lifecycle.SpawnNestEnemy(world, spawner, at.Add(plane.Coord[consts.Tile]{Y: 12}), "stray_dog")
	require.NoError(t, err)
	wanderer, err := lifecycle.SpawnNestEnemy(world, spawner, at.Add(plane.Coord[consts.Tile]{Y: 14}), "stray_dog")
	require.NoError(t, err)
	world.Components.SoloAI.Get(wanderer).Movement = rawschema.Wander
	lost, err := lifecycle.SpawnNestEnemy(world, spawner, at.Add(plane.Coord[consts.Tile]{X: -1, Y: 1}), "stray_dog")
	require.NoError(t, err)
	world.Components.SoloAI.Get(lost).Movement = rawschema.Wander
	fallen, err := lifecycle.SpawnNestEnemy(world, spawner, at.Add(plane.Coord[consts.Tile]{X: -1}), "stray_dog")
	require.NoError(t, err)
	world.Components.Dead.Add(fallen, &gc.Dead{})
	world.Components.Activity.Add(player, activity.NewSleepActivity())
	world.Components.Sleeping.Add(player, &gc.Sleeping{})
	raid := query.FirstRaidTurn(spawnerAppearTurn)
	next, ok := query.NextRaidTurn(world, 0)
	require.True(t, ok)
	require.Equal(t, raid, next, "デバッグの飛び先は次の襲撃のターンちょうど")
	query.GetGameTime(world).TotalTurns = next

	require.NoError(t, (&RaidSystem{}).Update(world))

	assert.Equal(t, rawschema.Converge, world.Components.SoloAI.Get(inside).Movement, "守りより遠い巣の範囲の敵は襲撃に出る")
	assert.NotEqual(t, rawschema.Converge, world.Components.SoloAI.Get(outside).Movement, "範囲の外の敵は出ない")
	assert.Equal(t, rawschema.Stationary, world.Components.SoloAI.Get(stranger).Movement, "範囲の中でも巣の敵でなければ出ない")
	sp := world.Components.EnemySpawner.Get(spawner)
	assert.Equal(t, rawschema.Territorial, world.Components.SoloAI.Get(away).Movement, "範囲の外にいる巣の敵は出ない")
	assert.Equal(t, rawschema.Converge, world.Components.SoloAI.Get(lost).Movement, "範囲の中でうろつく巣の敵は、近くても守りにせず襲撃に出す")
	for _, g := range guards {
		assert.Equal(t, rawschema.Territorial, world.Components.SoloAI.Get(g).Movement, "スポナーに近い巣の敵は守りとして残る")
	}
	assert.Equal(t, len(guards)+2, nestCount(world, spawner), "巣に残るのは、守りと範囲の外の巣の敵。うろつく巣の敵も数え、倒れた巣の敵と襲撃に出た敵は数えない")
	assert.Equal(t, raid+query.SpawnerRaidEvery, sp.NextRaid, "次の襲撃は5日後")
	assert.False(t, world.Components.Sleeping.Has(player), "襲撃で目を覚ます")
	assert.Contains(t, logTexts(world), "They are coming out of the dark.")
}

func TestRaidSystem_次の襲撃のターンを過ぎていたら襲撃せず次の周期へ進める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 5), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at := world.Components.GridElement.Get(player).Add(plane.Coord[consts.Tile]{Y: -20})
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn
	spawner, err := lifecycle.SpawnProp(world, "enemy_spawner", at.X, at.Y)
	require.NoError(t, err)
	for i := range spawnerCap(world, spawner) / spawnerGuardShare {
		_, err := lifecycle.SpawnNestEnemy(world, spawner, at.Add(plane.Coord[consts.Tile]{X: 1, Y: consts.Tile(i) - 1}), "stray_dog")
		require.NoError(t, err)
	}
	enemy, err := lifecycle.SpawnNestEnemy(world, spawner, at.Add(plane.Coord[consts.Tile]{X: 5}), "stray_dog")
	require.NoError(t, err)
	raid := query.FirstRaidTurn(spawnerAppearTurn)
	query.GetGameTime(world).TotalTurns = raid + 1

	require.NoError(t, (&RaidSystem{}).Update(world))

	assert.Equal(t, rawschema.Territorial, world.Components.SoloAI.Get(enemy).Movement, "過ぎた襲撃は起こさない")
	assert.Equal(t, raid+query.SpawnerRaidEvery, world.Components.EnemySpawner.Get(spawner).NextRaid, "次の周期の襲撃の時へ進める")

	query.GetGameTime(world).TotalTurns = raid + query.SpawnerRaidEvery
	require.NoError(t, (&RaidSystem{}).Update(world))
	assert.Equal(t, rawschema.Converge, world.Components.SoloAI.Get(enemy).Movement, "次の周期には襲撃に来る")
}

func TestRaidSystem_同じターンに壊れたスポナーは襲撃に出さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 5), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at := world.Components.GridElement.Get(player).Add(plane.Coord[consts.Tile]{Y: -20})
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn
	spawner, err := lifecycle.SpawnProp(world, "enemy_spawner", at.X, at.Y)
	require.NoError(t, err)
	enemy, err := lifecycle.SpawnNestEnemy(world, spawner, at.Add(plane.Coord[consts.Tile]{X: 3}), "stray_dog")
	require.NoError(t, err)
	world.Components.Dead.Add(spawner, &gc.Dead{})
	query.GetGameTime(world).TotalTurns = query.FirstRaidTurn(spawnerAppearTurn)

	require.NoError(t, (&RaidSystem{}).Update(world))

	assert.Equal(t, rawschema.Territorial, world.Components.SoloAI.Get(enemy).Movement)
	assert.Empty(t, logTexts(world))
}

func TestRaidSystem_スポナーが2つなら2つとも襲撃に来る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 5), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	base := world.Components.GridElement.Get(player).Coord
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn
	first, err := lifecycle.SpawnProp(world, "enemy_spawner", base.X-15, base.Y-20)
	require.NoError(t, err)
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn + query.SpawnerRaidEvery
	second, err := lifecycle.SpawnProp(world, "enemy_spawner", base.X+15, base.Y-20)
	require.NoError(t, err)
	for i := range spawnerCap(world, first) / spawnerGuardShare {
		_, err := lifecycle.SpawnNestEnemy(world, first, world.Components.GridElement.Get(first).Add(plane.Coord[consts.Tile]{X: 1, Y: consts.Tile(i) - 1}), "stray_dog")
		require.NoError(t, err)
	}
	for i := range spawnerCap(world, second) / spawnerGuardShare {
		_, err := lifecycle.SpawnNestEnemy(world, second, world.Components.GridElement.Get(second).Add(plane.Coord[consts.Tile]{X: 1, Y: consts.Tile(i) - 1}), "stray_dog")
		require.NoError(t, err)
	}
	a, err := lifecycle.SpawnNestEnemy(world, first, base.Add(plane.Coord[consts.Tile]{X: -10, Y: -20}), "stray_dog")
	require.NoError(t, err)
	b, err := lifecycle.SpawnNestEnemy(world, second, base.Add(plane.Coord[consts.Tile]{X: 10, Y: -20}), "stray_dog")
	require.NoError(t, err)
	// 1つ目の最初の襲撃を飛ばして2回目に合わせる。2つ目の最初の襲撃と同じ日になる
	query.GetGameTime(world).TotalTurns = query.FirstRaidTurn(spawnerAppearTurn) + 1
	require.NoError(t, (&RaidSystem{}).Update(world))
	query.GetGameTime(world).TotalTurns = query.FirstRaidTurn(spawnerAppearTurn + query.SpawnerRaidEvery)

	require.NoError(t, (&RaidSystem{}).Update(world))

	assert.Equal(t, rawschema.Converge, world.Components.SoloAI.Get(a).Movement)
	assert.Equal(t, rawschema.Converge, world.Components.SoloAI.Get(b).Movement)
}

func TestRaidSystem_襲撃の日の夜明けにスポナーがあれば予告する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 5), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	raidDawn := gc.StartTurnAt(7, gc.TimeDawn)

	query.GetGameTime(world).TotalTurns = raidDawn
	require.NoError(t, (&RaidSystem{}).Update(world))
	assert.Empty(t, logTexts(world), "スポナーが無ければ予告しない")

	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn
	spawnerAt := world.Components.GridElement.Get(player).Add(plane.Coord[consts.Tile]{Y: -20})
	_, err = lifecycle.SpawnProp(world, "enemy_spawner", spawnerAt.X, spawnerAt.Y)
	require.NoError(t, err)
	query.GetGameTime(world).TotalTurns = raidDawn
	require.NoError(t, (&RaidSystem{}).Update(world))
	assert.Equal(t, []string{"Something is gathering in the snow. They will come tonight."}, logTexts(world))
}

func TestRaidSystem_地上にいなければ何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 25, Y: 25}, "ash")
	require.NoError(t, err)
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn
	spawner, err := lifecycle.SpawnProp(world, "enemy_spawner", 10, 10)
	require.NoError(t, err)
	enemy, err := lifecycle.SpawnNestEnemy(world, spawner, plane.Coord[consts.Tile]{X: 12, Y: 10}, "stray_dog")
	require.NoError(t, err)

	query.GetGameTime(world).TotalTurns = gc.StartTurnAt(7, gc.TimeDawn)
	require.NoError(t, (&RaidSystem{}).Update(world))
	query.GetGameTime(world).TotalTurns = query.FirstRaidTurn(spawnerAppearTurn)
	require.NoError(t, (&RaidSystem{}).Update(world))

	assert.Empty(t, logTexts(world), "予告も出さない")
	assert.Equal(t, rawschema.Territorial, world.Components.SoloAI.Get(enemy).Movement, "襲撃にも出さない")
}

func TestRaidSystem_夜が明けても襲撃に出た敵は襲撃の動きのまま残る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 5), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at := world.Components.GridElement.Get(player).Add(plane.Coord[consts.Tile]{Y: -20})
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn
	spawner, err := lifecycle.SpawnProp(world, "enemy_spawner", at.X, at.Y)
	require.NoError(t, err)
	for i := range spawnerCap(world, spawner) / spawnerGuardShare {
		_, err := lifecycle.SpawnNestEnemy(world, spawner, at.Add(plane.Coord[consts.Tile]{X: 1, Y: consts.Tile(i) - 1}), "stray_dog")
		require.NoError(t, err)
	}
	enemy, err := lifecycle.SpawnNestEnemy(world, spawner, at.Add(plane.Coord[consts.Tile]{X: 5}), "stray_dog")
	require.NoError(t, err)
	query.GetGameTime(world).TotalTurns = query.FirstRaidTurn(spawnerAppearTurn)
	require.NoError(t, (&RaidSystem{}).Update(world))

	query.GetGameTime(world).TotalTurns = gc.StartTurnAt(8, gc.TimeDawn)
	require.NoError(t, (&RaidSystem{}).Update(world))

	assert.Equal(t, rawschema.Converge, world.Components.SoloAI.Get(enemy).Movement)
}

func TestRunTurnEndSystems_登録したスポナーと襲撃のシステムが働く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 5), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	updaters, _ := InitializeSystems(world)
	world.Updaters = map[string]w.Updater{}
	for _, name := range []string{(&EnemySpawnerSystem{}).String(), (&RaidSystem{}).String()} {
		sys, ok := updaters[name]
		require.True(t, ok, "InitializeSystems に %s を登録する", name)
		world.Updaters[name] = sys
	}

	query.GetGameTime(world).TotalTurns = spawnerAppearTurn
	require.NoError(t, runTurnEndSystems(world))
	require.NotEmpty(t, spawnerEntities(world), "スポナーが現れる")

	query.GetGameTime(world).TotalTurns = query.FirstRaidTurn(spawnerAppearTurn)
	require.NoError(t, runTurnEndSystems(world))
	assert.NotEmpty(t, raiderTiles(world), "襲撃に来る")
}

func spawnerEntities(world w.World) []ecs.Entity {
	var out []ecs.Entity
	q := ecs.NewFilter1[gc.EnemySpawner](world.ECS).Query()
	for q.Next() {
		out = append(out, q.Entity())
	}
	return out
}

func raiderTiles(world w.World) []plane.Coord[consts.Tile] {
	var out []plane.Coord[consts.Tile]
	q := ecs.NewFilter2[gc.SoloAI, gc.GridElement](world.ECS).Query()
	for q.Next() {
		solo, g := q.Get()
		if solo.Movement == rawschema.Converge {
			out = append(out, g.Coord)
		}
	}
	return out
}

func logTexts(world w.World) []string {
	entries := query.GetGameLog(world).GetRecentEntries(20)
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Text())
	}
	return out
}
