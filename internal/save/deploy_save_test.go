package save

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

func TestSaveWorld_停めているか運転しているかをロードで復元する(t *testing.T) {
	t.Parallel()
	sm, err := NewSerializationManager(WithSaveDir(t.TempDir()))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	_, err = lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	driven, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 20, Y: 10})
	require.NoError(t, err)
	lifecycle.StartDriving(world, driven)
	require.NoError(t, sm.SaveWorld(world, "slot1"))

	fresh := testutil.InitTestWorld(t)
	require.NoError(t, sm.LoadWorld(fresh, "slot1"))

	parked := map[consts.Coord[consts.Tile]]bool{}
	q := ecs.NewFilter2[gc.Cube, gc.GridElement](fresh.ECS).Query()
	for q.Next() {
		_, g := q.Get()
		parked[g.Coord] = fresh.Components.Deployed.Has(q.Entity())
	}
	assert.Equal(t, map[consts.Coord[consts.Tile]]bool{{X: 10, Y: 10}: true, {X: 20, Y: 10}: false}, parked)
}

func TestSaveWorld_車体の設備と容器の中身と燃料をロードで復元する(t *testing.T) {
	t.Parallel()
	sm, err := NewSerializationManager(WithSaveDir(t.TempDir()))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	require.NoError(t, lifecycle.LoadDefaultCubeCargo(world, cube))
	*world.Components.Charge.Get(cube) = gc.Charge{Max: 4500, Current: 1234}
	require.NoError(t, sm.SaveWorld(world, "slot1"))

	fresh := testutil.InitTestWorld(t)
	require.NoError(t, sm.LoadWorld(fresh, "slot1"))

	loaded, ok := query.ActiveCube(fresh)
	require.True(t, ok)
	assert.Equal(t, gc.Charge{Max: 4500, Current: 1234}, *fresh.Components.Charge.Get(loaded))
	got := map[consts.Coord[consts.Tile]]string{}
	var contents []string
	frames := 0
	for _, f := range query.BodyFacilities(fresh, loaded) {
		if fresh.Components.CubeFrame.Has(f) {
			frames++
			continue
		}
		got[fresh.Components.GridElement.Get(f).Coord] = query.GetEntityID(f, fresh)
		for _, item := range query.GetStorageItems(fresh, f) {
			contents = append(contents, query.GetEntityID(item, fresh))
		}
	}
	assert.Equal(t, map[consts.Coord[consts.Tile]]string{
		{X: 10, Y: 10}: "deployable_cube_controls",
		{X: 8, Y: 13}:  "deployable_storage",
	}, got, "操縦盤と容器が相対位置を保って戻る")
	assert.Equal(t, 12, frames, "枠も戻る")
	assert.Equal(t, []string{"garlic_bread"}, contents, "容器の中身も戻る")
}

func TestSaveWorld_点けた車体の設備の燃料の量とスイッチをロードで復元する(t *testing.T) {
	t.Parallel()
	sm, err := NewSerializationManager(WithSaveDir(t.TempDir()))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	_, err = lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	heater, err := lifecycle.SpawnBackpackItem(world, "deployable_heater", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, heater, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	world.Components.FacilitySwitch.Get(heater).On = true
	require.NoError(t, sm.SaveWorld(world, "slot1"))

	fresh := testutil.InitTestWorld(t)
	require.NoError(t, sm.LoadWorld(fresh, "slot1"))

	var got []gc.FacilityFuel
	q := ecs.NewFilter2[gc.FacilityFuel, gc.FacilitySwitch](fresh.ECS).Query()
	for q.Next() {
		fuel, sw := q.Get()
		require.True(t, sw.On)
		got = append(got, *fuel)
	}
	assert.Equal(t, []gc.FacilityFuel{{PerMinute: 3}}, got)
}
