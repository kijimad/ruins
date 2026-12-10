package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBodySpaceFree(t *testing.T) {
	t.Parallel()
	at := func(x, y int) consts.Coord[consts.Tile] {
		return consts.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}
	}
	east := at(1, 0)
	west := at(-1, 0)

	type setup struct {
		blocked    []consts.Coord[consts.Tile]
		enemy      *consts.Coord[consts.Tile]
		player     *consts.Coord[consts.Tile]
		otherCubes []consts.Coord[consts.Tile]
	}
	run := func(t *testing.T, s setup, dir consts.Coord[consts.Tile]) bool {
		t.Helper()
		world := testutil.InitTestWorld(t)
		si := query.GetSpatialIndex(world)
		si.Built, si.MapWidth, si.MapHeight = true, 12, 12
		si.Blocked = map[gc.GridElement]bool{}
		si.Characters = map[gc.GridElement]ecs.Entity{}
		for _, c := range s.blocked {
			si.Blocked[gc.GridElement{Coord: c}] = true
		}
		if s.enemy != nil {
			si.Characters[gc.GridElement{Coord: *s.enemy}] = world.ECS.NewEntity()
		}
		if s.player != nil {
			p := world.ECS.NewEntity()
			world.Components.Player.Add(p, &gc.Player{})
			world.Components.GridElement.Add(p, &gc.GridElement{Coord: *s.player})
			si.Characters[gc.GridElement{Coord: *s.player}] = p
		}
		self := world.ECS.NewEntity()
		world.Components.Cube.Add(self, &gc.Cube{})
		world.Components.GridElement.Add(self, &gc.GridElement{Coord: at(5, 5)})
		for _, c := range s.otherCubes {
			o := world.ECS.NewEntity()
			world.Components.Cube.Add(o, &gc.Cube{})
			world.Components.GridElement.Add(o, &gc.GridElement{Coord: c})
		}
		return query.BodySpaceFree(world, self, at(5, 5), 1, dir)
	}
	wall := at(7, 5)
	inBody := at(6, 5)

	got := []bool{
		run(t, setup{}, east),
		run(t, setup{blocked: []consts.Coord[consts.Tile]{wall}}, east),
		run(t, setup{blocked: []consts.Coord[consts.Tile]{wall}}, west),
		run(t, setup{enemy: &wall}, east),
		run(t, setup{enemy: &inBody}, east),
		run(t, setup{enemy: &inBody}, west),
		run(t, setup{player: &inBody}, west),
		run(t, setup{otherCubes: []consts.Coord[consts.Tile]{at(9, 5)}}, east),
		run(t, setup{otherCubes: []consts.Coord[consts.Tile]{at(8, 5)}}, east),
		run(t, setup{}, at(0, 0)),
		run(t, setup{otherCubes: []consts.Coord[consts.Tile]{at(7, 5)}}, at(0, 0)),
	}
	assert.Equal(t, []bool{true, false, true, false, false, true, true, true, false, true, false}, got,
		"空きなら走れる。壁と敵がいる向きへは走れない。車体へ入った敵の方へは走れず、敵のいない向きへは走れる。運転しているプレイヤーは塞がない。"+
			"他のキューブの車体に入る向きと、重なる置き場所は拒む")
}

func TestFindBodySpace(t *testing.T) {
	t.Parallel()
	at := func(x, y int) consts.Coord[consts.Tile] {
		return consts.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}
	}
	world := testutil.InitTestWorld(t)
	si := query.GetSpatialIndex(world)
	si.Built, si.MapWidth, si.MapHeight = true, 12, 12
	si.Blocked = map[gc.GridElement]bool{{Coord: at(5, 5)}: true}
	si.Characters = map[gc.GridElement]ecs.Entity{}

	got, ok := query.FindBodySpace(world, gc.InvalidEntity, at(5, 5), 1, 2)
	require.True(t, ok)
	assert.Equal(t, at(3, 3), got, "塞がったマスを含まない一番近い輪の最初の中心")

	_, ok = query.FindBodySpace(world, gc.InvalidEntity, at(5, 5), 1, 1)
	assert.False(t, ok, "輪の数の内に無ければ見つからない")
}

func TestBodyFacilities_FacilityCube_車体の設備と載せたキューブ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	other, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 20, Y: 10})
	require.NoError(t, err)
	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	storage, err := lifecycle.PlaceFacility(world, cube, item, consts.Coord[consts.Tile]{X: 11, Y: 9})
	require.NoError(t, err)

	facilities := query.BodyFacilities(world, cube)
	require.Len(t, facilities, 2)
	seats := 0
	for _, f := range facilities {
		if world.Components.DriverSeat.Has(f) {
			seats++
			assert.Equal(t, consts.Coord[consts.Tile]{X: 10, Y: 10}, world.Components.GridElement.Get(f).Coord, "運転席は車体の中心")
		}
	}
	assert.Equal(t, 1, seats)
	assert.Contains(t, facilities, storage)

	gotCube, ok := query.FacilityCube(world, storage)
	require.True(t, ok)
	assert.Equal(t, cube, gotCube)
	otherSeat := query.BodyFacilities(world, other)
	require.Len(t, otherSeat, 1)
	gotOther, ok := query.FacilityCube(world, otherSeat[0])
	require.True(t, ok)
	assert.Equal(t, other, gotOther)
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
	require.Positive(t, want, "前提: 運転席と容器と貨物に重さがある")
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
