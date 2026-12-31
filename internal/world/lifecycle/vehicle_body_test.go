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

func TestSpawnVehicle_停めた乗り物と枠と前の列の右端の操縦盤を作る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 7, Y: 8}

	vehicle, err := lifecycle.SpawnVehicle(world, "cube", center)
	require.NoError(t, err)

	assert.Equal(t, []bool{true, true, true, true, true}, []bool{
		world.Components.Vehicle.Has(vehicle),
		world.Components.Deployed.Has(vehicle),
		world.Components.LocationOnField.Has(vehicle),
		world.Components.StorageCapacity.Has(vehicle),
		world.Components.StageBound.Has(vehicle),
	}, "車体の位置、停めた状態、燃料タンクの収納を持ち、帯へ束縛される")
	assert.Equal(t, gc.EnergyStore{Kind: rawschema.EnergyKindHeat, Amount: gc.EnergyAmount(consts.VehicleFuelCapacityBase)}, *world.Components.EnergyStore.Get(vehicle), "熱を基準容量で満タンにためる")
	assert.Equal(t, center, world.Components.GridElement.Get(vehicle).Coord)
	_, isCategorized := world.Components.CategoryOf(gc.FieldLookCategoryKey, vehicle)
	assert.False(t, isCategorized, "キャラクターでも置物でもないので見回しに出ない")

	si := query.GetSpatialIndex(world)
	_, onChar := si.CharacterAt(center)
	assert.Equal(t, []bool{false, false}, []bool{onChar, si.IsBlocked(center)}, "中心のマスを塞がない")

	frames := 0
	for _, f := range query.BodyFacilities(world, vehicle) {
		if world.Components.VehicleFrame.Has(f) {
			frames++
		}
	}
	assert.Equal(t, 12, frames, "幅3×長さ4の枠")
	seat, ok := query.VehicleControlsOf(world, vehicle)
	require.True(t, ok)
	assert.Equal(t, center, world.Components.GridElement.Get(seat).Coord, "操縦盤は乗り物の位置")
	assert.Equal(t, []gc.InteractionKind{}, world.Components.Interactable.Get(seat).Interactions, "メニューは操縦盤でなく車体から開く")
}

func TestStartDriving_StopDriving(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle, err := lifecycle.SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 7, Y: 8})
	require.NoError(t, err)

	lifecycle.StartDriving(world, vehicle)
	got := make([]bool, 0, 2)
	got = append(got, world.Components.Deployed.Has(vehicle))
	lifecycle.StopDriving(world, vehicle)
	got = append(got, world.Components.Deployed.Has(vehicle))

	assert.Equal(t, []bool{false, true}, got, "運転を始めると停めた印が外れ、やめると付く")
}

func TestShiftVehicle_車体の設備と容器の中身だけを動かす(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle, err := lifecycle.SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 7, Y: 8})
	require.NoError(t, err)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{}, "ash")
	require.NoError(t, err)
	chest, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, vehicle, chest, world.Components.GridElement.Get(vehicle).Add(plane.Coord[consts.Tile]{X: -2, Y: 3}))
	require.NoError(t, err)
	_, err = lifecycle.SpawnStorageItem(world, "garlic_bread", 1, chest)
	require.NoError(t, err)
	loose, err := lifecycle.SpawnFieldItem(world, "bread", 6, 9, 1)
	require.NoError(t, err)
	outside, err := lifecycle.SpawnProp(world, "carpet", 9, 8)
	require.NoError(t, err)

	lifecycle.ShiftVehicle(world, vehicle, plane.Coord[consts.Tile]{X: 0, Y: -2})

	coords := make([]plane.Coord[consts.Tile], 0, 3)
	coords = append(coords, world.Components.GridElement.Get(vehicle).Coord)
	for _, e := range []ecs.Entity{loose, outside} {
		coords = append(coords, world.Components.GridElement.Get(e).Coord)
	}
	assert.Equal(t, []plane.Coord[consts.Tile]{{X: 7, Y: 6}, {X: 6, Y: 9}, {X: 9, Y: 8}}, coords,
		"乗り物は動き、車体にただ置いた物と車体の外の置物は残る")
	seat, ok := query.FacilityAt(world, plane.Coord[consts.Tile]{X: 7, Y: 6})
	require.True(t, ok, "操縦盤は一緒に動く")
	assert.True(t, world.Components.VehicleControls.Has(seat))
	storage, ok := query.FacilityAt(world, plane.Coord[consts.Tile]{X: 5, Y: 9})
	require.True(t, ok, "容器は相対位置を保って動く")
	assert.Len(t, query.GetStorageItems(world, storage), 1, "容器の中身は容器に属したまま")
}

func TestShiftVehicle_床に落とした設備のアイテムは車体の設備にしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle, err := lifecycle.SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 7, Y: 8})
	require.NoError(t, err)
	weight := query.VehicleWeight(world, vehicle)
	dropped, err := lifecycle.SpawnFieldItem(world, "deployable_storage", 6, 9, 1)
	require.NoError(t, err)
	require.True(t, world.Components.Deployable.Has(dropped), "前提: 設備のアイテム")

	assert.Equal(t, weight, query.VehicleWeight(world, vehicle), "重さに数えない")
	lifecycle.ShiftVehicle(world, vehicle, plane.Coord[consts.Tile]{X: 0, Y: -2})
	assert.Equal(t, plane.Coord[consts.Tile]{X: 6, Y: 9}, world.Components.GridElement.Get(dropped).Coord, "車体と一緒に動かない")
}

func TestTurnVehicle_操縦盤を移すと新しい操縦盤のマスを中心に回る(t *testing.T) {
	t.Parallel()
	at := func(x, y consts.Tile) plane.Coord[consts.Tile] { return plane.Coord[consts.Tile]{X: x, Y: y} }
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "cube", at(10, 10))
	require.NoError(t, err)
	controls, ok := query.VehicleControlsOf(world, vehicle)
	require.True(t, ok)
	require.NoError(t, lifecycle.MoveFacility(world, vehicle, controls, at(8, 13)))

	lifecycle.TurnVehicle(world, vehicle, at(1, 0))

	assert.Equal(t, []bool{true, true}, []bool{
		query.InVehicleBody(world, vehicle, at(8, 13)),
		query.InVehicleBody(world, vehicle, at(11, 15)),
	}, "操縦盤のマスは動かず、前の右の角は操縦盤を中心に回ったマスへ移る")
}

func TestTurnVehicle_東へ向き直ると枠のマスが操縦盤を中心に回る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)

	lifecycle.TurnVehicle(world, vehicle, plane.Coord[consts.Tile]{X: 1})

	var want []plane.Coord[consts.Tile]
	for x := consts.Tile(7); x <= 10; x++ {
		for y := consts.Tile(8); y <= 10; y++ {
			want = append(want, plane.Coord[consts.Tile]{X: x, Y: y})
		}
	}
	assert.ElementsMatch(t, want, query.BodyTiles(world, vehicle), "北を向いた幅3×長さ4の車体が、東を向いて操縦盤から西へ伸びる長さ4×幅3になる")
}
