package lifecycle_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpawnCube_停めたキューブと枠と前の列の右端の操縦盤を作る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 7, Y: 8}

	cube, err := lifecycle.SpawnCube(world, center)
	require.NoError(t, err)

	assert.Equal(t, []bool{true, true, true, true, true}, []bool{
		world.Components.Cube.Has(cube),
		world.Components.Deployed.Has(cube),
		world.Components.LocationOnField.Has(cube),
		world.Components.StorageCapacity.Has(cube),
		world.Components.StageBound.Has(cube),
	}, "車体の位置、停めた状態、燃料タンクの収納を持ち、帯へ束縛される")
	assert.Equal(t, gc.EnergyStore{Kind: rawschema.EnergyKindHeat, Amount: gc.EnergyAmount(consts.CubeFuelCapacityBase)}, *world.Components.EnergyStore.Get(cube), "熱を基準容量で満タンにためる")
	assert.Equal(t, center, world.Components.GridElement.Get(cube).Coord)
	_, isCategorized := world.Components.CategoryOf(gc.FieldLookCategoryKey, cube)
	assert.False(t, isCategorized, "キャラクターでも置物でもないので見回しに出ない")

	si := query.GetSpatialIndex(world)
	_, onChar := si.CharacterAt(center)
	assert.Equal(t, []bool{false, false}, []bool{onChar, si.IsBlocked(center)}, "中心のマスを塞がない")

	frames := 0
	for _, f := range query.BodyFacilities(world, cube) {
		if world.Components.CubeFrame.Has(f) {
			frames++
		}
	}
	assert.Equal(t, 12, frames, "幅3×長さ4の枠")
	seat, ok := query.CubeControlsOf(world, cube)
	require.True(t, ok)
	assert.Equal(t, center, world.Components.GridElement.Get(seat).Coord, "操縦盤はキューブの位置")
	assert.Equal(t, []gc.InteractionKind{gc.InteractionOpenCubeMenu}, world.Components.Interactable.Get(seat).Interactions, "操縦盤からメニューを開く")
}

func TestLoadDefaultCubeCargo_容器を置き既定の貨物を入れる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, plane.Coord[consts.Tile]{X: 7, Y: 8})
	require.NoError(t, err)

	require.NoError(t, lifecycle.LoadDefaultCubeCargo(world, cube))

	storage, ok := query.FacilityAt(world, plane.Coord[consts.Tile]{X: 5, Y: 11})
	require.True(t, ok, "容器は車体の後ろの左")
	assert.Equal(t, "deployable_storage", query.GetEntityID(storage, world))
	items := query.GetStorageItems(world, storage)
	require.Len(t, items, 1)
	assert.Equal(t, "garlic_bread", query.GetEntityID(items[0], world))
}

func TestStartDriving_StopDriving(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, plane.Coord[consts.Tile]{X: 7, Y: 8})
	require.NoError(t, err)

	lifecycle.StartDriving(world, cube)
	got := make([]bool, 0, 2)
	got = append(got, world.Components.Deployed.Has(cube))
	lifecycle.StopDriving(world, cube)
	got = append(got, world.Components.Deployed.Has(cube))

	assert.Equal(t, []bool{false, true}, got, "運転を始めると停めた印が外れ、やめると付く")
}

func TestShiftCube_車体の設備と容器の中身だけを動かす(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, plane.Coord[consts.Tile]{X: 7, Y: 8})
	require.NoError(t, err)
	require.NoError(t, lifecycle.LoadDefaultCubeCargo(world, cube))
	loose, err := lifecycle.SpawnFieldItem(world, "bread", 6, 9, 1)
	require.NoError(t, err)
	outside, err := lifecycle.SpawnProp(world, "carpet", 9, 8)
	require.NoError(t, err)

	lifecycle.ShiftCube(world, cube, plane.Coord[consts.Tile]{X: 0, Y: -2})

	coords := make([]plane.Coord[consts.Tile], 0, 3)
	coords = append(coords, world.Components.GridElement.Get(cube).Coord)
	for _, e := range []ecs.Entity{loose, outside} {
		coords = append(coords, world.Components.GridElement.Get(e).Coord)
	}
	assert.Equal(t, []plane.Coord[consts.Tile]{{X: 7, Y: 6}, {X: 6, Y: 9}, {X: 9, Y: 8}}, coords,
		"キューブは動き、車体にただ置いた物と車体の外の置物は残る")
	seat, ok := query.FacilityAt(world, plane.Coord[consts.Tile]{X: 7, Y: 6})
	require.True(t, ok, "操縦盤は一緒に動く")
	assert.True(t, world.Components.CubeControls.Has(seat))
	storage, ok := query.FacilityAt(world, plane.Coord[consts.Tile]{X: 5, Y: 9})
	require.True(t, ok, "容器は相対位置を保って動く")
	assert.Len(t, query.GetStorageItems(world, storage), 1, "容器の中身は容器に属したまま")
}

func TestShiftCube_床に落とした設備のアイテムは車体の設備にしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, plane.Coord[consts.Tile]{X: 7, Y: 8})
	require.NoError(t, err)
	weight := query.CubeWeight(world, cube)
	dropped, err := lifecycle.SpawnFieldItem(world, "deployable_storage", 6, 9, 1)
	require.NoError(t, err)
	require.True(t, world.Components.Deployable.Has(dropped), "前提: 設備のアイテム")

	assert.Equal(t, weight, query.CubeWeight(world, cube), "重さに数えない")
	lifecycle.ShiftCube(world, cube, plane.Coord[consts.Tile]{X: 0, Y: -2})
	assert.Equal(t, plane.Coord[consts.Tile]{X: 6, Y: 9}, world.Components.GridElement.Get(dropped).Coord, "車体と一緒に動かない")
}

func TestTurnCube_操縦盤を移すと新しい操縦盤のマスを中心に回る(t *testing.T) {
	t.Parallel()
	at := func(x, y consts.Tile) plane.Coord[consts.Tile] { return plane.Coord[consts.Tile]{X: x, Y: y} }
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, at(10, 10))
	require.NoError(t, err)
	controls, ok := query.CubeControlsOf(world, cube)
	require.True(t, ok)
	require.NoError(t, lifecycle.MoveFacility(world, cube, controls, at(8, 13)))

	lifecycle.TurnCube(world, cube, at(1, 0))

	assert.Equal(t, []bool{true, true}, []bool{
		query.InCubeBody(world, cube, at(8, 13)),
		query.InCubeBody(world, cube, at(11, 15)),
	}, "操縦盤のマスは動かず、前の右の角は操縦盤を中心に回ったマスへ移る")
}

func TestTurnCube_東へ向き直ると枠のマスが操縦盤を中心に回る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)

	lifecycle.TurnCube(world, cube, plane.Coord[consts.Tile]{X: 1})

	var want []plane.Coord[consts.Tile]
	for x := consts.Tile(7); x <= 10; x++ {
		for y := consts.Tile(8); y <= 10; y++ {
			want = append(want, plane.Coord[consts.Tile]{X: x, Y: y})
		}
	}
	assert.ElementsMatch(t, want, query.BodyTiles(world, cube), "北を向いた幅3×長さ4の車体が、東を向いて操縦盤から西へ伸びる長さ4×幅3になる")
}

func TestTurnCube_点けた灯りを載せて向き直ると視界を計算し直す(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		on   bool
		want bool
	}{
		{"点けた灯りなら頼む", true, true},
		{"消えた灯りなら頼まない", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			cube, err := lifecycle.SpawnCube(world, plane.Coord[consts.Tile]{X: 10, Y: 10})
			require.NoError(t, err)
			lamp, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
			require.NoError(t, err)
			_, err = lifecycle.PlaceFacility(world, cube, lamp, plane.Coord[consts.Tile]{X: 9, Y: 11})
			require.NoError(t, err)
			world.Components.Switch.Get(lamp).On = tt.on
			query.GetVisionState(world).ConsumePendingUpdate()

			lifecycle.TurnCube(world, cube, plane.Coord[consts.Tile]{X: 1})
			assert.Equal(t, tt.want, query.GetVisionState(world).ConsumePendingUpdate())
		})
	}
}
