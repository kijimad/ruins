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
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestDoorPlan は扉の向き判定を検証するための3x3マップを持つMetaPlanを生成する。
// WWW
// WDW
// WWW
// 中央がドアで左右が壁のため、縦向きと判定される
func newTestDoorPlan(world w.World) *mapplanner.MetaPlan {
	tiles := make([]rawschema.Tile, 9)
	for i := range tiles {
		tiles[i] = rawschema.Tile{}
	}
	tiles[4] = rawschema.Tile{Passable: &rawschema.Passable{}}

	return &mapplanner.MetaPlan{
		Level:     gc.Level{TileWidth: 3, TileHeight: 3},
		RawMaster: &world.Resources.RawMaster,
		Tiles:     tiles,
	}
}

func TestSpawnProps_未知のprops名はエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.Props = []mapplanner.PropsSpec{
		{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}, Name: "存在しないprops"},
	}

	err := spawnProps(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "存在しないprops", Collection: "Props"}, notFound)
}

func TestSpawnDecors_地面の飾りをオフセット込みで置く(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.Decors = []mapplanner.DecorSpec{
		{Coord: plane.Coord[consts.Tile]{X: 2, Y: 3}, Name: "weeds"},
	}

	require.NoError(t, spawnDecors(world, plan, 10, 20))

	got := []string{}
	q := ecs.NewFilter2[gc.GridElement, gc.Decor](world.ECS).Query()
	for q.Next() {
		e := q.Entity()
		assert.False(t, world.Components.Prop.Has(e))
		assert.Equal(t, plane.Coord[consts.Tile]{X: 12, Y: 23}, world.Components.GridElement.Get(e).Coord)
		got = append(got, string(world.Components.DecorSource.Get(e).ID))
	}
	assert.Equal(t, []string{"weeds"}, got)
}

func TestSpawnProps_有効なpropsをオフセット込みで生成する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.Props = []mapplanner.PropsSpec{
		{Coord: plane.Coord[consts.Tile]{X: 2, Y: 3}, Name: "alarm_clock"},
	}

	err := spawnProps(world, plan, 10, 20)
	require.NoError(t, err)

	query := ecs.NewFilter1[gc.GridElement](world.ECS).Query()
	found := false
	for query.Next() {
		g := world.Components.GridElement.Get(query.Entity())
		if g.X == 12 && g.Y == 23 {
			found = true
		}
	}
	assert.True(t, found, "propsはオフセット込みの座標に生成される")
}

func TestSpawnProps_扉は向きを設定して閉じた状態で生成される(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestDoorPlan(world)
	plan.Props = []mapplanner.PropsSpec{
		{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}, Name: "door"},
	}

	err := spawnProps(world, plan, 0, 0)
	require.NoError(t, err)

	query := ecs.NewFilter1[gc.Door](world.ECS).Query()
	found := false
	for query.Next() {
		entity := query.Entity()
		door := world.Components.Door.Get(entity)
		assert.Equal(t, gc.DoorOrientationVertical, door.Orientation, "左右が壁なら縦向きになる")
		assert.False(t, door.IsOpen, "生成直後は閉じている")
		assert.False(t, world.Components.Passage.Get(entity).Passable, "閉じた扉は通れない")
		found = true
	}
	assert.True(t, found, "扉エンティティが生成される")
}

func TestSpawnProps_収納propはルートテーブルからアイテムを収納する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	plan.RNG = rand.New(rand.NewPCG(1, 1))
	plan.Danger = 1
	plan.Props = []mapplanner.PropsSpec{
		{Coord: plane.Coord[consts.Tile]{X: 4, Y: 4}, Name: "wooden_crate"},
	}

	err := spawnProps(world, plan, 0, 0)
	require.NoError(t, err)

	query := ecs.NewFilter1[gc.LocationInStorage](world.ECS).Query()
	count := 0
	for query.Next() {
		count++
	}
	assert.Positive(t, count, "収納アイテムが1つ以上生成される")
}

// 実体は world の RawMaster で作り、収納の中身だけを plan の RawMaster で失敗させる
func TestSpawnProps_収納アイテム生成の失敗を伝播する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	plan := newTestSpawnPlan(world)
	customRaws := rawschema.Raws{
		Props: &[]rawschema.Prop{
			{Id: "wooden_crate", Storage: &rawschema.StorageRaw{LootTableId: new(rawschema.ItemTableId("存在しないテーブル"))}},
		},
	}
	plan.RawMaster = &customRaws
	plan.Props = []mapplanner.PropsSpec{
		{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}, Name: "wooden_crate"},
	}

	err := spawnProps(world, plan, 0, 0)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "存在しないテーブル", Collection: "ItemTables"}, notFound)
}
