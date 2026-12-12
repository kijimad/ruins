package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// spawnTestCube はプレイヤーを離れた所に置き、操縦盤を seat に置いたキューブを作る
func spawnTestCube(t *testing.T, world w.World, seat consts.Coord[consts.Tile]) ecs.Entity {
	t.Helper()
	cube, err := lifecycle.SpawnCube(world, seat)
	require.NoError(t, err)
	return cube
}

func at(x, y int) consts.Coord[consts.Tile] {
	return consts.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}
}

func TestBodyTiles_操縦盤からつながる枠のマスが車体になる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube := spawnTestCube(t, world, at(10, 10))
	_, err := lifecycle.SpawnProp(world, "carpet", 20, 20)
	require.NoError(t, err)

	assert.ElementsMatch(t, []consts.Coord[consts.Tile]{
		at(8, 10), at(9, 10), at(10, 10),
		at(8, 11), at(9, 11), at(10, 11),
		at(8, 12), at(9, 12), at(10, 12),
		at(8, 13), at(9, 13), at(10, 13),
	}, query.BodyTiles(world, cube), "幅3×長さ4で、操縦盤は前の列の右端")
}

func TestBodySpaceFree(t *testing.T) {
	t.Parallel()
	east := at(1, 0)
	tests := []struct {
		name  string
		setup func(t *testing.T, world w.World)
		dir   consts.Coord[consts.Tile]
		want  bool
	}{
		{"空きなら走れる", func(*testing.T, w.World) {}, east, true},
		{"行き先が壁なら走れない", func(t *testing.T, world w.World) {
			t.Helper()
			_, err := lifecycle.SpawnTile(world, consts.TileNameWall, 11, 12, nil)
			require.NoError(t, err)
		}, east, false},
		{"行き先に敵がいれば走れない", func(t *testing.T, world w.World) {
			t.Helper()
			_, err := lifecycle.SpawnEnemy(world, at(11, 12), "fireball")
			require.NoError(t, err)
		}, east, false},
		{"他のキューブの車体に入る向きへは走れない", func(t *testing.T, world w.World) {
			t.Helper()
			spawnTestCube(t, world, at(13, 10))
		}, east, false},
		{"他のキューブの車体の隣へは走れない", func(t *testing.T, world w.World) {
			t.Helper()
			spawnTestCube(t, world, at(14, 10))
		}, east, false},
		{"他のキューブの車体と1マス離れていれば走れる", func(t *testing.T, world w.World) {
			t.Helper()
			spawnTestCube(t, world, at(15, 10))
		}, east, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, at(10, 10), "ash")
			require.NoError(t, err)
			cube := spawnTestCube(t, world, at(10, 10))
			tt.setup(t, world)
			query.InvalidateSpatialIndex(world)

			assert.Equal(t, tt.want, query.BodySpaceFree(world, cube, query.BodyTiles(world, cube), tt.dir))
		})
	}
}

func TestFindBodySpace(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnFieldItem(world, "iron", 10, 10, 1)
	require.NoError(t, err)
	shape := query.DefaultBodyShape()

	got, ok := query.FindBodySpace(world, gc.InvalidEntity, at(10, 10), shape, 3)
	require.True(t, ok)
	assert.Equal(t, at(9, 9), got, "落ちている物が車体に入らない、一番近い輪の最初の操縦盤の位置")

	_, ok = query.FindBodySpace(world, gc.InvalidEntity, at(10, 10), shape, 0)
	assert.False(t, ok, "輪の数の内に無ければ見つからない")
}

func TestCanAddFrame_CanRemoveFrame(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
	require.NoError(t, err)
	cube := spawnTestCube(t, world, at(10, 10))
	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, item, at(8, 13))
	require.NoError(t, err)

	add := []bool{
		query.CanAddFrame(world, cube, at(11, 10)),
		query.CanAddFrame(world, cube, at(12, 10)),
		query.CanAddFrame(world, cube, at(10, 11)),
	}
	assert.Equal(t, []bool{true, false, false}, add, "隣なら置ける。離れたマスと車体のマスには置けない")

	remove := []bool{
		query.CanRemoveFrame(world, cube, at(9, 13)),
		query.CanRemoveFrame(world, cube, at(10, 10)),
		query.CanRemoveFrame(world, cube, at(8, 13)),
		query.CanRemoveFrame(world, cube, at(9, 11)),
	}
	assert.Equal(t, []bool{true, false, false, true}, remove, "操縦盤と設備のマスは外せない。外しても車体がつながっていれば外せる")
}

func TestTurnSweep_回り終えたマスと回る途中に通るマスを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube := spawnTestCube(t, world, at(10, 10))

	assert.ElementsMatch(t, []consts.Coord[consts.Tile]{
		at(7, 8), at(8, 8), at(9, 8), at(10, 8),
		at(7, 9), at(8, 9), at(9, 9), at(10, 9),
		at(6, 10), at(7, 10), at(8, 10), at(9, 10), at(10, 10),
		at(6, 11), at(7, 11), at(8, 11), at(9, 11), at(10, 11),
		at(7, 12), at(8, 12), at(9, 12),
		at(8, 13), at(9, 13),
	}, query.TurnSweep(world, cube, at(1, 0)), "東を向くと、後ろへ伸びた車体が西へ伸び、後ろの左の角は西の外側を掃く")
}

func TestTurnSweep_後ろへ長い車体の遠い角が通るマスを飛ばさない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, at(10, 10), "ash")
	require.NoError(t, err)
	cube := spawnTestCube(t, world, at(10, 10))
	for y := 14; y <= 22; y++ {
		item, err := lifecycle.SpawnBackpackItem(world, "cube_frame", 1)
		require.NoError(t, err)
		require.NoError(t, lifecycle.PlaceFrame(world, cube, item, at(10, y)))
	}

	assert.Contains(t, query.TurnSweep(world, cube, at(1, 0)), at(8, 22), "操縦盤から12マス後ろの端が、回り始めてすぐに通るマス")
}

func TestCubeWeight_車体の設備と容器の中身を合算する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	require.NoError(t, lifecycle.LoadDefaultCubeCargo(world, cube))

	var want consts.Milligram
	for _, f := range query.BodyFacilities(world, cube) {
		want += query.GetEntityWeight(world, f)
		for _, item := range query.GetStorageItems(world, f) {
			want += query.GetEntityWeight(world, item)
		}
	}
	require.Positive(t, want, "前提: 操縦盤と容器と貨物に重さがある")
	assert.Equal(t, want, query.CubeWeight(world, cube))
}

func TestActiveCube_運転しているキューブか無ければプレイヤーに一番近いキューブを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 20, Y: 10}, "ash")
	require.NoError(t, err)
	far, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 5, Y: 10})
	require.NoError(t, err)
	near, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 17, Y: 10})
	require.NoError(t, err)

	parked, ok := query.ActiveCube(world)
	require.True(t, ok)
	lifecycle.StartDriving(world, far)
	driven, ok := query.ActiveCube(world)
	require.True(t, ok)

	assert.Equal(t, []ecs.Entity{near, far}, []ecs.Entity{parked, driven})
}

func TestCanRemoveFrame_外すと車体が分かれる枠は外せない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
	require.NoError(t, err)
	cube := spawnTestCube(t, world, at(10, 10))
	// 2列目の両端を外すと、真ん中のマスだけが前と後ろをつなぐ
	for _, c := range []consts.Coord[consts.Tile]{at(8, 11), at(10, 11)} {
		require.NoError(t, lifecycle.RemoveFrame(world, cube, c, player))
	}

	assert.False(t, query.CanRemoveFrame(world, cube, at(9, 11)))
}

func TestCanAddFrame_枠の数の上限で止まる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
	require.NoError(t, err)
	cube := spawnTestCube(t, world, at(10, 10))
	for i := len(query.BodyTiles(world, cube)); i < query.CubeFrameMax; i++ {
		item, err := lifecycle.SpawnBackpackItem(world, "cube_frame", 1)
		require.NoError(t, err)
		require.NoError(t, lifecycle.PlaceFrame(world, cube, item, at(11+i-12, 10)))
	}
	require.Len(t, query.BodyTiles(world, cube), query.CubeFrameMax)

	assert.False(t, query.CanAddFrame(world, cube, at(11, 11)), "隣でも上限に届いたら置けない")
}

func TestTurnCube_操縦盤を移すと新しい操縦盤のマスを中心に回る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
	require.NoError(t, err)
	cube := spawnTestCube(t, world, at(10, 10))
	controls, ok := query.CubeControlsOf(world, cube)
	require.True(t, ok)
	require.NoError(t, lifecycle.MoveFacility(world, cube, controls, at(8, 13)))

	lifecycle.TurnCube(world, cube, at(1, 0))

	assert.Equal(t, []bool{true, true}, []bool{
		query.InCubeBody(world, cube, at(8, 13)),
		query.InCubeBody(world, cube, at(11, 15)),
	}, "操縦盤のマスは動かず、前の右の角は操縦盤を中心に回ったマスへ移る")
}

func TestCanAddFrame_落ちている物のあるマスには置けない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
	require.NoError(t, err)
	cube := spawnTestCube(t, world, at(10, 10))
	_, err = lifecycle.SpawnFieldItem(world, "cube_frame", 11, 11, 1)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)

	assert.Equal(t, []bool{false, true}, []bool{
		query.CanAddFrame(world, cube, at(11, 11)),
		query.CanAddFrame(world, cube, at(11, 12)),
	}, "物のあるマスは置けず、隣の空いたマスは置ける")
}
