package mapspawner

import (
	"math"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSpawnAt_オフセット配置 は SpawnAt が全エンティティをオフセット領域へ配置することを固定する。
func TestSpawnAt_オフセット配置(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	const wdt, hgt consts.Tile = 20, 20
	plan, err := mapplanner.Plan(world, wdt, hgt, 1, mapplanner.LayoutPlannerType("small_room"))
	require.NoError(t, err)

	const offX, offY consts.Tile = 100, 50
	_, err = SpawnAt(world, plan, offX, offY)
	require.NoError(t, err)

	query := ecs.NewFilter1[gc.GridElement](world.ECS).Query()
	count := 0
	for query.Next() {
		g := world.Components.GridElement.Get(query.Entity())
		assert.GreaterOrEqual(t, g.X, offX, "X はオフセット以上")
		assert.Less(t, g.X, offX+wdt, "X はオフセット+幅未満")
		assert.GreaterOrEqual(t, g.Y, offY, "Y はオフセット以上")
		assert.Less(t, g.Y, offY+hgt, "Y はオフセット+高さ未満")
		count++
	}
	assert.GreaterOrEqual(t, count, int(wdt*hgt), "少なくとも全タイルぶんのエンティティが配置される")
}

// TestSpawn_オフセットなしは原点配置 は従来どおり原点から配置することを固定する。
func TestSpawn_オフセットなしは原点配置(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	const wdt, hgt consts.Tile = 20, 20
	plan, err := mapplanner.Plan(world, wdt, hgt, 1, mapplanner.LayoutPlannerType("small_room"))
	require.NoError(t, err)

	_, err = Spawn(world, plan)
	require.NoError(t, err)

	query := ecs.NewFilter1[gc.GridElement](world.ECS).Query()
	// 最小座標を求めるためのセンチネル。どの実タイル座標より大きい値を初期値に置く
	minX, minY := consts.Tile(math.MaxInt32), consts.Tile(math.MaxInt32)
	for query.Next() {
		g := world.Components.GridElement.Get(query.Entity())
		minX = min(minX, g.X)
		minY = min(minY, g.Y)
		assert.Less(t, g.X, wdt, "オフセットなしでは X は幅未満")
		assert.Less(t, g.Y, hgt, "オフセットなしでは Y は高さ未満")
	}
	assert.Equal(t, consts.Tile(0), minX, "原点 X=0 のタイルが存在する")
	assert.Equal(t, consts.Tile(0), minY, "原点 Y=0 のタイルが存在する")
}

// TestSpawnAt_タイル生成エラーを伝播する は SpawnAt が内部ステップのエラーを
// そのまま呼び出し元へ返し、Level をゼロ値のまま打ち切ることを固定する。
func TestSpawnAt_タイル生成エラーを伝播する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := &mapplanner.MetaPlan{
		Level:     gc.Level{TileWidth: 1, TileHeight: 1},
		RawMaster: &world.Resources.RawMaster,
		Tiles:     []rawschema.Tile{{Id: "存在しないタイル", Passable: &rawschema.Passable{}}},
	}

	level, err := SpawnAt(world, plan, 0, 0)
	require.ErrorIs(t, err, errUnsupportedTile)
	assert.Equal(t, gc.Level{}, level, "エラー時はゼロ値のLevelを返す")
}

// TestSpawnAt_NPC生成エラーを伝播する は spawnNPCs のエラーが SpawnAt を
// 打ち切り、呼び出し元へそのまま返ることを固定する。
func TestSpawnAt_NPC生成エラーを伝播する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.NPCs = []mapplanner.NPCSpec{
		{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}, Name: "存在しないNPC"},
	}

	level, err := SpawnAt(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "存在しないNPC", Collection: "Members"}, notFound)
	assert.Equal(t, gc.Level{}, level, "エラー時はゼロ値のLevelを返す")
}

// TestSpawnAt_アイテム生成エラーを伝播する は spawnItems のエラーが SpawnAt を
// 打ち切り、呼び出し元へそのまま返ることを固定する。
func TestSpawnAt_アイテム生成エラーを伝播する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.Items = []mapplanner.ItemSpec{
		{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}, Name: "存在しないアイテム", Count: 1},
	}

	level, err := SpawnAt(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "存在しないアイテム", Collection: "Items"}, notFound)
	assert.Equal(t, gc.Level{}, level, "エラー時はゼロ値のLevelを返す")
}

// TestSpawnAt_Props生成エラーを伝播する は spawnProps のエラーが SpawnAt を
// 打ち切り、呼び出し元へそのまま返ることを固定する。
func TestSpawnAt_Props生成エラーを伝播する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.Props = []mapplanner.PropsSpec{
		{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}, Name: "存在しないprops"},
	}

	level, err := SpawnAt(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "存在しないprops", Collection: "Props"}, notFound)
	assert.Equal(t, gc.Level{}, level, "エラー時はゼロ値のLevelを返す")
}

// TestSpawnAt_地面の飾り生成エラーを伝播する は spawnDecors のエラーが SpawnAt を
// 打ち切り、呼び出し元へそのまま返ることを固定する。
func TestSpawnAt_地面の飾り生成エラーを伝播する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.Decors = []mapplanner.DecorSpec{
		{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}, Name: "存在しない飾り"},
	}

	level, err := SpawnAt(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "存在しない飾り", Collection: "Decors"}, notFound)
	assert.Equal(t, gc.Level{}, level, "エラー時はゼロ値のLevelを返す")
}

// TestSpawnAt_扉生成エラーを伝播する は spawnDoors のエラーが SpawnAt を
// 打ち切り、呼び出し元へそのまま返ることを固定する。
func TestSpawnAt_扉生成エラーを伝播する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.RawMaster = rawschema.Raws{}
	plan := newTestSpawnPlan(world)
	plan.Doors = []mapplanner.DoorSpec{
		{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}, Orientation: gc.DoorOrientationHorizontal},
	}

	level, err := SpawnAt(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "door", Collection: "Props"}, notFound)
	assert.Equal(t, gc.Level{}, level, "エラー時はゼロ値のLevelを返す")
}

// TestSpawnAt_ポータル生成エラーを伝播する は spawnPortals のエラーが SpawnAt を
// 打ち切り、呼び出し元へそのまま返ることを固定する。
func TestSpawnAt_ポータル生成エラーを伝播する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.RawMaster = rawschema.Raws{}
	plan := newTestSpawnPlan(world)
	plan.NextPortals = []consts.Coord[consts.Tile]{{X: 1, Y: 1}}

	level, err := SpawnAt(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "warp_next", Collection: "Props"}, notFound)
	assert.Equal(t, gc.Level{}, level, "エラー時はゼロ値のLevelを返す")
}

func TestSpawn_同じ種なら見つかる物の残量も同じになる(t *testing.T) {
	t.Parallel()
	charges := func(seed uint64) []int {
		world := testutil.InitTestWorld(t)
		plan, err := mapplanner.Plan(world, 20, 20, seed, mapplanner.LayoutPlannerType("small_room"))
		require.NoError(t, err)
		plan.Items = append(plan.Items, mapplanner.ItemSpec{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}, Name: "battery", Count: 8})

		_, err = Spawn(world, plan)
		require.NoError(t, err)

		var got []int
		q := ecs.NewFilter2[gc.Charge, gc.RawID](world.ECS).Query()
		for q.Next() {
			if world.Components.RawID.Get(q.Entity()).ID == "battery" {
				got = append(got, world.Components.Charge.Get(q.Entity()).Current)
			}
		}
		return got
	}

	first, second := charges(3), charges(3)
	assert.Len(t, first, 8)
	assert.Equal(t, first, second)
}
