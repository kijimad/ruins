package mapspawner

import (
	"math/rand/v2"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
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
		{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}, Name: "存在しないNPC"},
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
		{Coord: consts.Coord[consts.Tile]{X: 3, Y: 4}, Name: "merchant"},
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
		{Coord: consts.Coord[consts.Tile]{X: 2, Y: 2}, Name: "glow_bug"},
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
		{Coord: consts.Coord[consts.Tile]{X: 2, Y: 3}, Name: "merchant"},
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
		{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}, Name: "wooden_sword", Count: 0},
	}

	err := spawnItems(world, plan, 0, 0)
	require.ErrorIs(t, err, errInvalidItemCount)
}

func TestSpawnItems_未知のアイテム名はエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.Items = []mapplanner.ItemSpec{
		{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}, Name: "存在しないアイテム", Count: 1},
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
		{Coord: consts.Coord[consts.Tile]{X: 4, Y: 4}, Name: "wooden_sword", Count: 1},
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
		{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}, Name: "存在しない飾り"},
	}

	err := spawnDecors(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "存在しない飾り", Collection: "Decors"}, notFound)
}

// TestSpawnDoors_doorの行が無いとエラー は、扉の生成が RawMaster に door の
// prop 行を要求することを固定する。SpawnDoor は world.Resources.RawMaster を直接見るため、
// plan の RawMaster ではなく world 側を空にして失敗を起こす。
func TestSpawnDoors_doorの行が無いとエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.RawMaster = rawschema.Raws{}
	plan := newTestSpawnPlan(world)
	plan.Doors = []mapplanner.DoorSpec{
		{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}, Orientation: gc.DoorOrientationHorizontal},
	}

	err := spawnDoors(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "door", Collection: "Props"}, notFound)
}

// TestSpawnPortals_warp_nextの行が無いとエラー は、ポータルの生成が RawMaster に
// warp_next の prop 行を要求することを固定する。SpawnDoor と同様に world 側を空にする。
func TestSpawnPortals_warp_nextの行が無いとエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.RawMaster = rawschema.Raws{}
	plan := newTestSpawnPlan(world)
	plan.NextPortals = []consts.Coord[consts.Tile]{{X: 1, Y: 1}}

	err := spawnPortals(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "warp_next", Collection: "Props"}, notFound)
}

// TestSpawnTile_PassableもSpawnも無いタイルはエラー は、spawn 仕様を持たないタイルの
// うち Passable も無い枝を通すことを固定する。既存の TestSpawnAt_タイル生成エラーを
// 伝播する は Passable 有りの枝だけを通すため、この分岐は別に用意する。枝ごとに
// エラー文言のカテゴリ表記が変わるが、lintrule の ErrorStringContains に従い文言では
// 判定せず、同じ sentinel を返すことだけを固定する。
func TestSpawnTile_PassableもSpawnも無いタイルはエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	tile := rawschema.Tile{Id: "存在しないタイル"}

	_, err := spawnTile(world, plan, tile, gc.TileIdx(0), 1, 1)
	require.ErrorIs(t, err, errUnsupportedTile)
}

// TestSpawnNPCs_中立NPCが対話データを持たないとエラー は、FactionType が中立でも
// dialog 行を持たない member の生成が失敗することを固定する。FindMember と
// NewMemberSpec は同じ raw 行から faction を読むため、通常の raw.toml では起きない
// 組み合わせを直接 RawMaster に仕込んで経路を通す。このエラーは sentinel を
// 持たないため、lintrule の ErrorStringContains に従い文言では判定しない。対話データの
// 検査は実体を作る前にあるので、実体が1つも残らないことで、作った後の失敗と見分ける。
func TestSpawnNPCs_中立NPCが対話データを持たないとエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.RawMaster = rawschema.Raws{
		Members: &[]rawschema.Member{
			{Id: "no_dialog_neutral", FactionType: new(rawschema.FactionNeutral)},
		},
	}
	plan := newTestSpawnPlan(world)
	plan.NPCs = []mapplanner.NPCSpec{
		{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}, Name: "no_dialog_neutral"},
	}

	err := spawnNPCs(world, plan, 0, 0)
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
		Storage: &rawschema.StorageRaw{LootTableId: new("存在しないテーブル")},
	}
	storageEntity := world.ECS.NewEntity()

	err := populateStorageLoot(world, plan, storageEntity, propRaw)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "存在しないテーブル", Collection: "ItemTables"}, notFound)
}

// newTestLootRaws は populateStorageLoot の危険度・アイテム解決の分岐を狙うための
// 最小のItemTable/ItemGroupを持つRawMasterを生成する。エントリは実在しない
// "nonexistent_item" を参照するため、実際のスポーンではworld側のRawMasterで解決に失敗する。
func newTestLootRaws() rawschema.Raws {
	return rawschema.Raws{
		ItemTables: &[]rawschema.ItemTable{
			{
				Id: "test_item_table",
				Entries: []rawschema.ItemTableEntry{
					{Id: "test_item_group", Weight: 1, MinDanger: 1, MaxDanger: 5},
				},
			},
		},
		ItemGroups: &[]rawschema.ItemGroup{
			{
				Id: "test_item_group",
				Entries: []rawschema.ItemGroupEntry{
					{Id: "nonexistent_item", Weight: 1, Pack: "1d1"},
				},
			},
		},
	}
}

func TestPopulateStorageLoot_LootCount表記が不正ならエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	raws := newTestLootRaws()
	plan := newTestSpawnPlan(world)
	plan.RawMaster = &raws
	plan.RNG = rand.New(rand.NewPCG(1, 1))
	plan.Danger = 1

	propRaw := rawschema.Prop{
		Storage: &rawschema.StorageRaw{
			LootTableId: new("test_item_table"),
			LootCount:   new("不正な表記"),
		},
	}
	storageEntity := world.ECS.NewEntity()

	err := populateStorageLoot(world, plan, storageEntity, propRaw)
	require.ErrorIs(t, err, errInvalidLootCount)
}

func TestPopulateStorageLoot_危険度が最小値未満ならエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	raws := newTestLootRaws()
	plan := newTestSpawnPlan(world)
	plan.RawMaster = &raws
	plan.RNG = rand.New(rand.NewPCG(1, 1))
	plan.Danger = 0 // MinDanger(1)未満

	propRaw := rawschema.Prop{
		Storage: &rawschema.StorageRaw{LootTableId: new("test_item_table")},
	}
	storageEntity := world.ECS.NewEntity()

	err := populateStorageLoot(world, plan, storageEntity, propRaw)
	require.ErrorIs(t, err, errDrawLoot)
}

func TestPopulateStorageLoot_危険度がテーブル範囲外ならアイテムを収納しない(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	raws := newTestLootRaws()
	plan := newTestSpawnPlan(world)
	plan.RawMaster = &raws
	plan.RNG = rand.New(rand.NewPCG(1, 1))
	plan.Danger = 99 // エントリのMaxDanger(5)を超える

	propRaw := rawschema.Prop{
		Storage: &rawschema.StorageRaw{LootTableId: new("test_item_table")},
	}
	storageEntity := world.ECS.NewEntity()

	err := populateStorageLoot(world, plan, storageEntity, propRaw)
	require.NoError(t, err, "候補が無い場合はエラーにせず何も収納しない")

	query := ecs.NewFilter1[gc.LocationInStorage](world.ECS).Query()
	count := 0
	for query.Next() {
		count++
	}
	assert.Equal(t, 0, count, "危険度が範囲外なら何も収納されない")
}

func TestPopulateStorageLoot_何も入らなければ開けない置物にする(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	raws := newTestLootRaws()
	plan := newTestSpawnPlan(world)
	plan.RawMaster = &raws
	plan.RNG = rand.New(rand.NewPCG(1, 1))
	plan.Danger = 99 // エントリのMaxDanger(5)を超え、何も引けない

	propRaw := rawschema.Prop{
		Storage: &rawschema.StorageRaw{LootTableId: new("test_item_table")},
	}
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 0, 0)
	require.NoError(t, err)
	require.Equal(t, []gc.InteractionKind{gc.InteractionMelee, gc.InteractionStorage}, world.Components.Interactable.Get(crate).Interactions, "前提: 木箱は殴れる収納")

	require.NoError(t, populateStorageLoot(world, plan, crate, propRaw))
	assert.Equal(t, []gc.InteractionKind{gc.InteractionMelee}, world.Components.Interactable.Get(crate).Interactions)
}

func TestPopulateStorageLoot_アイテム生成に失敗したらエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	raws := newTestLootRaws()
	plan := newTestSpawnPlan(world)
	plan.RawMaster = &raws // アイテム解決用。実体スポーンはworld側のRawMasterで行われる
	plan.RNG = rand.New(rand.NewPCG(1, 1))
	plan.Danger = 3 // エントリのMinDanger(1)〜MaxDanger(5)の範囲内

	propRaw := rawschema.Prop{
		Storage: &rawschema.StorageRaw{LootTableId: new("test_item_table")},
	}
	storageEntity := world.ECS.NewEntity()

	err := populateStorageLoot(world, plan, storageEntity, propRaw)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "nonexistent_item", Collection: "Items"}, notFound)
}

func TestPopulateStorageLoot_ルートテーブルからアイテムを収納する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.RNG = rand.New(rand.NewPCG(1, 1))
	plan.Danger = 1

	propRaw, err := raw.GetProp(world.Resources.RawMaster, "wooden_crate")
	require.NoError(t, err)
	require.NotNil(t, propRaw.Storage)

	storageEntity := world.ECS.NewEntity()

	err = populateStorageLoot(world, plan, storageEntity, propRaw)
	require.NoError(t, err)

	query := ecs.NewFilter1[gc.LocationInStorage](world.ECS).Query()
	count := 0
	for query.Next() {
		loc := world.Components.LocationInStorage.Get(query.Entity())
		if loc.Owner == storageEntity {
			count++
		}
	}
	// 上限・下限は raw の lootCount 表記から導く。データを変えてもテストが追従する
	require.NotNil(t, propRaw.Storage.LootCount)
	lootDice, err := consts.ParseDice(*propRaw.Storage.LootCount)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, count, lootDice.Min(), "ルート数の下限以上のアイテムが収納される")
	assert.LessOrEqual(t, count, lootDice.Max(), "ルート数の上限以下のアイテムが収納される")
}
