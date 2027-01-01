package systems

import (
	"slices"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnemySpawnerSystem_現れる夜明けに的の北の荒れ地のチャンクに巣の建物とスポナーと最初の敵を置き北に現れたと知らせる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 15), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	center := query.RaidTargets(world)[0]
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn

	require.NoError(t, (&EnemySpawnerSystem{}).Update(world))

	spawners := spawnerEntities(world)
	require.Len(t, spawners, 1)
	spawner := spawners[0]
	at := world.Components.GridElement.Get(spawner).Coord
	north := int(center.Y)/30 - int(at.Y)/30
	assert.GreaterOrEqual(t, north, spawnerMinChunks, "北へ5チャンク以上離す")
	assert.LessOrEqual(t, north, spawnerMaxChunks, "北へ7チャンクまで")
	assert.True(t, overworld.IsWastelandChunk(world, consts.Chunk(at.X/30), consts.Chunk(at.Y/30)), "荒れ地のチャンクに置く")
	assert.Equal(t, []consts.Tile{14, 11}, []consts.Tile{at.X % 30, at.Y % 30}, "巣の建物の絵をチャンクの中央にそろえる")
	for _, d := range []plane.Coord[consts.Tile]{{X: -1, Y: -1}, {Y: -1}, {X: 1, Y: -1}, {X: -1}, {X: 1}, {X: -1, Y: 1}, {Y: 1}, {X: 1, Y: 1}} {
		c := at.Add(d)
		assert.False(t, query.GetSpatialIndex(world).IsBlocked(c), "周りの8マスは通れる: %v", c)
	}

	crates := 0
	pq := ecs.NewFilter3[gc.Prop, gc.PropSource, gc.GridElement](world.ECS).Query()
	for pq.Next() {
		_, id, g := pq.Get()
		if id.ID == "ammo_crate" && plane.Chebyshev(at, g.Coord) <= 10 {
			crates++
		}
	}
	assert.Equal(t, 3, crates, "巣の建物ごと置き、報酬の箱がスポナーの周りにある")

	sp := world.Components.EnemySpawner.Get(spawner)
	initial := max(1, spawnerCap(world, spawner)/spawnerInitialShare)
	assert.Equal(t, initial, nestCount(world, spawner))
	assert.Equal(t, query.FirstRaidTurn(spawnerAppearTurn), sp.NextRaid)
	nest := 0
	q := ecs.NewFilter2[gc.SoloAI, gc.GridElement](world.ECS).Query()
	for q.Next() {
		solo, g := q.Get()
		if solo.Movement != rawschema.Territorial || solo.Origin != at {
			continue
		}
		nest++
		assert.LessOrEqual(t, plane.Chebyshev(at, g.Coord), int(consts.TerritorialRadius), "縄張りの中に湧く")
	}
	assert.Equal(t, initial, nest)
	assert.Equal(t, []string{"Something has taken root to the north. A swarm may come from it."}, logTexts(world))
}

func TestEnemySpawnerSystem_次に足す時に1体足し上限で止まる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 5), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at, ok := findSpawnerTile(world, world.Components.GridElement.Get(player).Coord)
	require.True(t, ok)
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn
	spawner, err := lifecycle.SpawnProp(world, "enemy_spawner", at.X, at.Y)
	require.NoError(t, err)
	turn := spawnerAppearTurn + 1
	world.Components.EnemySpawner.Get(spawner).NextSpawn = turn
	query.GetGameTime(world).TotalTurns = turn

	require.NoError(t, (&EnemySpawnerSystem{}).Update(world))
	sp := world.Components.EnemySpawner.Get(spawner)
	assert.Equal(t, 1, nestCount(world, spawner))
	assert.Equal(t, turn+lifecycle.SpawnerAddEvery, sp.NextSpawn)

	require.NoError(t, addNestEnemies(world, spawner, spawnerCap(world, spawner)-1))
	require.Equal(t, spawnerCap(world, spawner), nestCount(world, spawner))
	query.GetGameTime(world).TotalTurns = sp.NextSpawn
	require.NoError(t, (&EnemySpawnerSystem{}).Update(world))
	assert.Equal(t, spawnerCap(world, spawner), nestCount(world, spawner), "巣の敵が上限まで生きていれば足さない")
}

func TestEnemySpawnerSystem_倒された巣の敵の分を次に足す時に足し直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 5), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at, ok := findSpawnerTile(world, world.Components.GridElement.Get(player).Coord)
	require.True(t, ok)
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn
	spawner, err := lifecycle.SpawnProp(world, "enemy_spawner", at.X, at.Y)
	require.NoError(t, err)
	require.NoError(t, addNestEnemies(world, spawner, spawnerCap(world, spawner)))
	before := nestCount(world, spawner)
	var victim ecs.Entity
	q := ecs.NewFilter1[gc.SoloAI](world.ECS).Query()
	for q.Next() {
		if q.Get().Origin == at {
			victim = q.Entity()
		}
	}
	require.NotEqual(t, ecs.Entity{}, victim)
	world.Components.Dead.Add(victim, &gc.Dead{})
	require.Equal(t, before-1, nestCount(world, spawner))
	query.GetGameTime(world).TotalTurns = world.Components.EnemySpawner.Get(spawner).NextSpawn

	require.NoError(t, (&EnemySpawnerSystem{}).Update(world))

	assert.Equal(t, before, nestCount(world, spawner), "生きている数が上限を下回れば足す。スポナーを壊さない限り巣は埋め戻る")
}

func TestEnemySpawnerSystem_襲撃に出た敵は数えず巣を足し直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 5), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at, ok := findSpawnerTile(world, world.Components.GridElement.Get(player).Coord)
	require.True(t, ok)
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn
	spawner, err := lifecycle.SpawnProp(world, "enemy_spawner", at.X, at.Y)
	require.NoError(t, err)
	require.NoError(t, addNestEnemies(world, spawner, spawnerCap(world, spawner)))
	before := nestCount(world, spawner)
	sent := sendRaid(world, spawner)
	require.Positive(t, sent)
	require.Equal(t, before-sent, nestCount(world, spawner), "襲撃に出た敵は巣の数に入らない")
	query.GetGameTime(world).TotalTurns = world.Components.EnemySpawner.Get(spawner).NextSpawn

	require.NoError(t, (&EnemySpawnerSystem{}).Update(world))

	assert.Equal(t, before-sent+1, nestCount(world, spawner), "襲撃の群れが生き残っていても、出払った分を足し直す")
	assert.Len(t, raiderTiles(world), sent, "襲撃の群れは残ったまま")
}

func TestEnemySpawnerSystem_過ぎた足す時は1回だけ足して今より後へ進める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 5), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	at, ok := findSpawnerTile(world, world.Components.GridElement.Get(player).Coord)
	require.True(t, ok)
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn
	spawner, err := lifecycle.SpawnProp(world, "enemy_spawner", at.X, at.Y)
	require.NoError(t, err)
	turn := spawnerAppearTurn + 1 + 3*lifecycle.SpawnerAddEvery
	world.Components.EnemySpawner.Get(spawner).NextSpawn = spawnerAppearTurn + 1
	query.GetGameTime(world).TotalTurns = turn

	require.NoError(t, (&EnemySpawnerSystem{}).Update(world))

	sp := world.Components.EnemySpawner.Get(spawner)
	assert.Equal(t, 1, nestCount(world, spawner))
	assert.Equal(t, turn+lifecycle.SpawnerAddEvery, sp.NextSpawn)
}

func TestEnemySpawnerSystem_地上にいなければ現れない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 25, Y: 25}, "ash")
	require.NoError(t, err)
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn

	require.NoError(t, (&EnemySpawnerSystem{}).Update(world))

	assert.Empty(t, spawnerEntities(world))
}

func TestFindSpawnerTile_帯が小さく北に余地が無ければ北の端の1チャンクに置く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 5), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)

	at, ok := findSpawnerTile(world, world.Components.GridElement.Get(player).Coord)

	require.True(t, ok)
	assert.Less(t, at.Y, consts.Tile(30), "北の端の1チャンクに置く")
	assert.GreaterOrEqual(t, int(world.Components.GridElement.Get(player).Y-at.Y), int(spawnerFallbackGap), "的の目の前には置かない")
}

func TestIsNestSite(t *testing.T) {
	t.Parallel()
	const size = 20
	at := func(x, y int) plane.Coord[consts.Tile] {
		return plane.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}
	}
	tests := []struct {
		name  string
		setup func(t *testing.T, world w.World)
		want  bool
	}{
		{"開けた所なら置ける", func(*testing.T, w.World) {}, true},
		{"扉があれば置かない", func(t *testing.T, world w.World) {
			t.Helper()
			_, err := lifecycle.SpawnDoor(world, "door", at(15, 15), gc.DoorOrientationHorizontal)
			require.NoError(t, err)
		}, false},
		{"通れない地形のタイルがあれば置かない", func(t *testing.T, world w.World) {
			t.Helper()
			_, err := lifecycle.SpawnTile(world, "wall_rubble_1", 15, 15, nil)
			require.NoError(t, err)
		}, false},
		{"キャラクターがいれば置かない", func(t *testing.T, world w.World) {
			t.Helper()
			_, err := lifecycle.SpawnEnemy(world, at(15, 15), "stray_dog")
			require.NoError(t, err)
		}, false},
		{"乗り物があれば置かない", func(t *testing.T, world w.World) {
			t.Helper()
			_, err := lifecycle.SpawnVehicle(world, "test_van", at(15, 15))
			require.NoError(t, err)
		}, false},
		{"床のアイテムがあれば置かない", func(t *testing.T, world w.World) {
			t.Helper()
			_, err := lifecycle.SpawnFieldItem(world, "wooden_sword", 15, 15, 1)
			require.NoError(t, err)
		}, false},
		{"ほかのスポナーが近ければ置かない", func(t *testing.T, world w.World) {
			t.Helper()
			query.GetGameTime(world).TotalTurns = 0
			_, err := lifecycle.SpawnProp(world, "enemy_spawner", 40, 20)
			require.NoError(t, err)
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t, testutil.WithStageLevel(gc.Level{TileWidth: 60, TileHeight: 60}))
			tt.setup(t, world)
			assert.Equal(t, tt.want, isNestSite(world, entitiesByTile(world), 10, 10, size, size, filledContainers(world)))
		})
	}

	t.Run("帯の端からはみ出せば置かない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t, testutil.WithStageLevel(gc.Level{TileWidth: 60, TileHeight: 60}))
		assert.False(t, isNestSite(world, entitiesByTile(world), 45, 10, size, size, filledContainers(world)))
	})
}

func TestEnemySpawnerSystem_巣の建物を置ける区画が無ければ開けた地面にスポナーだけを置く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 15), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	center := query.RaidTargets(world)[0]
	// 北の帯に床のアイテムを細かく撒き、どの区画にも巣の建物を置けなくする。アイテムは通れるので開けた地面は残る
	for y := center.Y - 8*30; y < center.Y-4*30; y += 6 {
		for x := consts.Tile(0); x < 5*30; x += 6 {
			if y > 0 {
				_, err := lifecycle.SpawnFieldItem(world, "wooden_sword", x, y, 1)
				require.NoError(t, err)
			}
		}
	}
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn

	require.NoError(t, (&EnemySpawnerSystem{}).Update(world))

	spawners := spawnerEntities(world)
	require.Len(t, spawners, 1)
	crates := 0
	q := ecs.NewFilter1[gc.PropSource](world.ECS).Query()
	for q.Next() {
		if q.Get().ID == "ammo_crate" {
			crates++
		}
	}
	assert.Equal(t, 0, crates, "巣の建物は置かない")
}

// TestEnemySpawnerSystem_実データでは災厄に巣のスポナーを引く は、災厄で現れる置物の湧かせる敵と巣の施設を実データで固定する
func TestEnemySpawnerSystem_実データでは災厄に巣のスポナーを引く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	prop, ok := raw.SelectCalamitySpawner(world.Resources.RawMaster, world.Resources.Config.RNG)
	require.True(t, ok)
	assert.Equal(t, rawschema.PropId("enemy_spawner"), prop.Id)
	assert.Equal(t, rawschema.EnemySpawnerRaw{EnemyTable: "nest", Facility: "nest", CalamityWeight: new(rawschema.EntryWeight(1))}, *prop.EnemySpawner)
}

func TestEnemySpawnerSystem_災厄で現れるスポナーが無ければ現れない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 15), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))
	props := slices.Clone(*world.Resources.RawMaster.Props)
	for i := range props {
		if props[i].EnemySpawner != nil {
			sp := *props[i].EnemySpawner
			sp.CalamityWeight = nil
			props[i].EnemySpawner = &sp
		}
	}
	world.Resources.RawMaster.Props = &props
	query.GetGameTime(world).TotalTurns = spawnerAppearTurn

	require.NoError(t, (&EnemySpawnerSystem{}).Update(world))

	assert.Empty(t, spawnerEntities(world))
}
