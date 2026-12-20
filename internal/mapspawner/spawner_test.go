package mapspawner

import (
	"math/rand/v2"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestSpawnPlan は spawnNPCs/spawnItems/spawnProps を直接呼ぶためのテスト用MetaPlanを生成する。
// RawMaster は world 共有のものをそのまま使う。
func newTestSpawnPlan(world w.World) *mapplanner.MetaPlan {
	return &mapplanner.MetaPlan{
		Level:     gc.Level{TileWidth: 10, TileHeight: 10},
		RawMaster: &world.Resources.RawMaster,
		RNG:       rand.New(rand.NewPCG(1, 2)),
	}
}

func TestSpawnNPCs_未知のNPC名はエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.NPCs = []mapplanner.NPCSpec{
		{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}, Name: "存在しないNPC"},
	}

	err := spawnNPCs(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "存在しないNPC", Collection: "Members"}, notFound)
}

func TestSpawnNPCs_中立NPCを生成する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.NPCs = []mapplanner.NPCSpec{
		{Coord: plane.Coord[consts.Tile]{X: 3, Y: 4}, Name: "merchant"},
	}

	err := spawnNPCs(world, plan, 0, 0)
	require.NoError(t, err)

	query := ecs.NewFilter1[gc.FactionNeutral](world.ECS).Query()
	count := 0
	for query.Next() {
		count++
	}
	assert.Equal(t, 1, count, "中立NPCが1体生成される")
}

func TestSpawnNPCs_敵NPCを生成する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.NPCs = []mapplanner.NPCSpec{
		{Coord: plane.Coord[consts.Tile]{X: 2, Y: 2}, Name: "glow_bug"},
	}

	err := spawnNPCs(world, plan, 0, 0)
	require.NoError(t, err)

	query := ecs.NewFilter1[gc.FactionEnemy](world.ECS).Query()
	count := 0
	for query.Next() {
		count++
	}
	assert.Equal(t, 1, count, "敵NPCが1体生成される")
}

func TestSpawnNPCs_オフセットが座標に加算される(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.NPCs = []mapplanner.NPCSpec{
		{Coord: plane.Coord[consts.Tile]{X: 2, Y: 3}, Name: "merchant"},
	}

	err := spawnNPCs(world, plan, 100, 200)
	require.NoError(t, err)

	query := ecs.NewFilter1[gc.GridElement](world.ECS).Query()
	found := false
	for query.Next() {
		g := world.Components.GridElement.Get(query.Entity())
		if g.X == 102 && g.Y == 203 {
			found = true
		}
	}
	assert.True(t, found, "NPC座標はオフセット分ずれる")
}

func TestSpawnItems_個数0以下はエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.Items = []mapplanner.ItemSpec{
		{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}, Name: "wooden_sword", Count: 0},
	}

	err := spawnItems(world, plan, 0, 0)
	require.ErrorIs(t, err, errInvalidItemCount)
}

func TestSpawnItems_未知のアイテム名はエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.Items = []mapplanner.ItemSpec{
		{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}, Name: "存在しないアイテム", Count: 1},
	}

	err := spawnItems(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "存在しないアイテム", Collection: "Items"}, notFound)
}

func TestSpawnItems_有効なアイテムを生成する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.Items = []mapplanner.ItemSpec{
		{Coord: plane.Coord[consts.Tile]{X: 4, Y: 4}, Name: "wooden_sword", Count: 1},
	}

	err := spawnItems(world, plan, 10, 20)
	require.NoError(t, err)

	query := ecs.NewFilter1[gc.GridElement](world.ECS).Query()
	found := false
	for query.Next() {
		g := world.Components.GridElement.Get(query.Entity())
		if g.X == 14 && g.Y == 24 {
			found = true
		}
	}
	assert.True(t, found, "アイテムはオフセット込みの座標に生成される")
}

func TestSpawnDecors_未知の飾り名はエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.Decors = []mapplanner.DecorSpec{
		{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}, Name: "存在しない飾り"},
	}

	err := spawnDecors(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "存在しない飾り", Collection: "Decors"}, notFound)
}

// SpawnDoor は plan でなく world の RawMaster を見る
func TestSpawnDoors_doorの行が無いとエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.RawMaster = rawschema.Raws{}
	plan := newTestSpawnPlan(world)
	plan.Doors = []mapplanner.DoorSpec{
		{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}, Name: "door", Orientation: gc.DoorOrientationHorizontal},
	}

	err := spawnDoors(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "door", Collection: "Props"}, notFound)
}

func TestSpawnPortals_warp_nextの行が無いとエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.RawMaster = rawschema.Raws{}
	plan := newTestSpawnPlan(world)
	plan.NextPortals = []mapplanner.PortalSpec{{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}, Name: "warp_next"}}

	err := spawnPortals(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "warp_next", Collection: "Props"}, notFound)
}

func TestSpawnTile_PassableもSpawnも無いタイルはエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	tile := rawschema.Tile{Id: "存在しないタイル"}

	_, err := spawnTile(world, plan, tile, gc.TileIdx(0), 1, 1)
	require.ErrorIs(t, err, errUnsupportedTile)
}

// 対話データの検査は実体を作る前にあるので、実体が残らないことで失敗した段を見分ける
func TestSpawnNPCs_中立NPCが対話データを持たないとエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.RawMaster = rawschema.Raws{
		Members: &[]rawschema.Member{
			{Id: "no_dialog_neutral", FactionType: new(rawschema.FactionNeutral)},
		},
	}
	spec, err := raw.NewMemberSpec(world.Resources.RawMaster, "no_dialog_neutral")
	require.NoError(t, err)
	require.NotNil(t, spec.FactionNeutral)
	require.Nil(t, spec.Dialog)

	plan := newTestSpawnPlan(world)
	plan.NPCs = []mapplanner.NPCSpec{
		{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}, Name: "no_dialog_neutral"},
	}

	err = spawnNPCs(world, plan, 0, 0)
	require.Error(t, err)

	var placed []ecs.Entity
	q := ecs.NewFilter1[gc.GridElement](world.ECS).Query()
	for q.Next() {
		placed = append(placed, q.Entity())
	}
	assert.Empty(t, placed)
}

func TestPopulateStorageLoot_未知のルートテーブルはエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.RNG = rand.New(rand.NewPCG(1, 1))
	plan.Danger = 1

	propRaw := rawschema.Prop{
		Storage: &rawschema.StorageRaw{LootTableId: new(rawschema.ItemTableId("存在しないテーブル"))},
	}
	storageEntity := world.ECS.NewEntity()

	err := populateStorageLoot(world, plan, storageEntity, propRaw)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "存在しないテーブル", Collection: "ItemTables"}, notFound)
}

func TestPopulateStorageLoot_計画の危険度で引く(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	// 実在しない物を引く表。計画の危険度が渡らずに表の範囲の中で引けば、物を作る段で失敗する
	world.Resources.RawMaster = rawschema.Raws{
		ItemTables: &[]rawschema.ItemTable{{
			Id:      "test_item_table",
			Entries: []rawschema.ItemTableEntry{{Id: "test_item_group", Weight: 1, MinDanger: 1, MaxDanger: 5}},
		}},
		ItemGroups: &[]rawschema.ItemGroup{{
			Id:      "test_item_group",
			Entries: []rawschema.ItemGroupEntry{{Id: "nonexistent_item", Weight: 1, Pack: "1d1"}},
		}},
	}
	plan := newTestSpawnPlan(world)
	plan.RNG = rand.New(rand.NewPCG(1, 1))
	plan.Danger = 99

	propRaw := rawschema.Prop{
		Storage: &rawschema.StorageRaw{LootTableId: new(rawschema.ItemTableId("test_item_table"))},
	}
	storageEntity := world.ECS.NewEntity()

	require.NoError(t, populateStorageLoot(world, plan, storageEntity, propRaw))
	assert.False(t, query.HasStorageItems(world, storageEntity))
}
