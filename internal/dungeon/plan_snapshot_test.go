package dungeon

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpawnPlanSnapshot_範囲の外の段はエラー(t *testing.T) {
	t.Parallel()

	for _, index := range []int{-1, 1 << 20} {
		world := testutil.InitTestWorld(t)
		_, err := SpawnPlanSnapshot(world, mapplanner.LayoutPlannerType("small_room"), 1, index)
		require.ErrorIs(t, err, errSnapshotOutOfRange, "index=%d", index)
	}
}

func TestSpawnPlanSnapshot_テンプレートの計画は自分の寸法で全てのマスを見せる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 4, Y: 4}, "ash")
	require.NoError(t, err)

	got, err := SpawnPlanSnapshot(world, mapplanner.LayoutPlannerType("office_building"), 1, 0)
	require.NoError(t, err)

	require.NotEqual(t, plane.Coord[consts.Tile]{X: consts.MapTileWidth, Y: consts.MapTileHeight}, plane.Coord[consts.Tile]{X: got.Width, Y: got.Height}, "前提: テンプレートは渡した寸法と違う寸法を持つ")
	assert.Len(t, query.GetVisionState(world).VisibleTiles, int(got.Width)*int(got.Height), "計画の寸法の全てのマスを見せる")
	assert.Positive(t, got.Count)
	assert.NotEmpty(t, got.Label)
	assert.Equal(t, hiddenPlayerCoord, world.Components.GridElement.Get(player).Coord, "プレイヤーは地図の外へ出す")
}

func TestSpawnPlanSnapshot_置いた後は空間の索引を作り直させる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetSpatialIndex(world)
	si := query.GetSingleton[gc.SpatialIndex](world, world.Components.SpatialIndex)
	require.True(t, si.Built, "前提: 置く前に索引を作ってある")

	_, err := SpawnPlanSnapshot(world, mapplanner.LayoutPlannerType("small_room"), 1, 0)
	require.NoError(t, err)

	assert.False(t, si.Built, "置く前に作った索引を使い続けない")
}

// TestClearPlanSnapshot_プレイヤーと持ち物以外を消す は、地図生成の可視化で置いた物のうち
// プレイヤー本体・持ち物・装備品は残し、地図上の物だけを消すことを検証する。
func TestClearPlanSnapshot_プレイヤーと持ち物以外を消す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)

	backpackItem, err := lifecycle.SpawnBackpackItem(world, "bread", 1)
	require.NoError(t, err)

	weapon, err := lifecycle.SpawnBackpackItem(world, "iron_sword", 1)
	require.NoError(t, err)
	lifecycle.MoveToEquip(world, weapon, player, gc.SlotHand1)

	fieldItem, err := lifecycle.SpawnFieldItem(world, "bread", 5, 5, 1)
	require.NoError(t, err)
	require.True(t, world.Components.SpriteRender.Has(backpackItem), "前提: 持ち物は SpriteRender を持ち、除外の分岐を通る")
	require.True(t, world.Components.SpriteRender.Has(weapon), "前提: 装備品は SpriteRender を持ち、除外の分岐を通る")

	query.GetSpatialIndex(world)
	si := query.GetSingleton[gc.SpatialIndex](world, world.Components.SpatialIndex)
	require.True(t, si.Built, "前提: 消す前に索引を作ってある")

	ClearPlanSnapshot(world)

	assert.True(t, world.ECS.Alive(player), "プレイヤー本体は消さない")
	assert.True(t, world.ECS.Alive(backpackItem), "バックパックの持ち物は消さない")
	assert.True(t, world.ECS.Alive(weapon), "装備品は消さない")
	assert.False(t, world.ECS.Alive(fieldItem), "地図上に置いた物は消す")
	assert.False(t, si.Built, "消した後は空間の索引を作り直させる")
}
