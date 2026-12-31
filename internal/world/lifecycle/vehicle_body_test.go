package lifecycle_test

import (
	"math/rand/v2"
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

func TestSpawnVehicle_停めた乗り物と行の形のフレームを作る(t *testing.T) {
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
	assert.Equal(t, gc.EnergyStore{Kind: rawschema.EnergyKindHeat, Amount: 3000}, *world.Components.EnergyStore.Get(vehicle), "熱を行の燃料タンクの容量で満タンにためる")
	assert.Equal(t, center, world.Components.GridElement.Get(vehicle).Coord)
	_, isCategorized := world.Components.CategoryOf(gc.FieldLookCategoryKey, vehicle)
	assert.False(t, isCategorized, "キャラクターでも置物でもないので見回しに出ない")

	si := query.GetSpatialIndex(world)
	_, onChar := si.CharacterAt(center)
	assert.Equal(t, []bool{false, false}, []bool{onChar, si.IsBlocked(center)}, "中心のマスを塞がない")

	assert.Equal(t, []int{12, 0}, []int{len(query.BodyTiles(world, vehicle)), len(query.BodyFacilities(world, vehicle))}, "幅3×長さ4のフレームで、部品は付いていない")
	assert.True(t, query.InVehicleBody(world, vehicle, center), "位置は車体のマス")
}

func TestSpawnVehicle_自転車は前に車輪を後ろに車輪と座席とペダルを付けて燃料タンクを持たない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	at := plane.Coord[consts.Tile]{X: 7, Y: 8}

	vehicle, err := lifecycle.SpawnVehicle(world, "bicycle", at)
	require.NoError(t, err)

	parts := map[plane.Coord[consts.Tile]][]rawschema.ItemId{}
	for _, c := range []plane.Coord[consts.Tile]{at, at.Add(plane.Coord[consts.Tile]{Y: 1})} {
		for _, p := range query.PartsAt(world, vehicle, c) {
			parts[c] = append(parts[c], world.Components.ItemSource.Get(p).ID)
		}
	}
	assert.Equal(t, map[plane.Coord[consts.Tile]][]rawschema.ItemId{
		at:                                     {"bicycle_wheel"},
		at.Add(plane.Coord[consts.Tile]{Y: 1}): {"bicycle_wheel", "bicycle_pedals", "bicycle_saddle"},
	}, parts, "前を北にして、前のマスに車輪、後ろのマスに下から車輪とペダルと座席")
	assert.Equal(t, []bool{false, true}, []bool{world.Components.EnergyStore.Has(vehicle), query.Drivable(world, vehicle)})
}

func TestSpawnVehicle_引けない部品があれば何も置かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	raws := world.Resources.RawMaster
	raws.Vehicles = &[]rawschema.Vehicle{{Id: "cube", Name: "Cube", FrameSpriteKey: "cube_frame", Body: []rawschema.VehicleBodyTile{
		{Parts: &[]rawschema.ItemId{"bicycle_wheel"}},
		{Dy: 1, Parts: &[]rawschema.ItemId{"no_such_part"}},
	}}}
	world.Resources.RawMaster = raws

	_, err := lifecycle.SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 7, Y: 8})

	require.Error(t, err)
	vehicles := ecs.NewFilter1[gc.Vehicle](world.ECS).Query()
	parts := ecs.NewFilter1[gc.Deployable](world.ECS).Query()
	counts := []int{vehicles.Count(), parts.Count()}
	vehicles.Close()
	parts.Close()
	assert.Equal(t, []int{0, 0}, counts, "乗り物も、引ける1つ目の部品も置かない")
}

func TestReplaceWreck_残骸を運転に要る部品の欠けた乗り物に置き換える(t *testing.T) {
	t.Parallel()
	for seed := range uint64(20) {
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 2, Y: 2}, "ash")
		require.NoError(t, err)
		wreck, err := lifecycle.SpawnProp(world, "broken_bicycle", 10, 10)
		require.NoError(t, err)

		vehicle, ok, err := lifecycle.ReplaceWreck(world, wreck, nil, rand.New(rand.NewPCG(seed, 0)))
		require.NoError(t, err)
		require.True(t, ok)

		for _, p := range query.BodyFacilities(world, vehicle) {
			c := world.Components.Charge.Get(p)
			require.True(t, c.Current >= 1 && c.Current <= c.Max, "残る部品の耐久は1から上限まで")
		}
		assert.Equal(t, []any{false, plane.Coord[consts.Tile]{X: 10, Y: 10}, rawschema.VehicleId("bicycle"), false, 2}, []any{
			world.ECS.Alive(wreck),
			world.Components.GridElement.Get(vehicle).Coord,
			world.Components.VehicleSource.Get(vehicle).ID,
			query.Drivable(world, vehicle),
			len(query.BodyTiles(world, vehicle)),
		}, "残骸は消え、残骸のマスを位置にした2マスの自転車が、運転に要る部品を欠いて停まる")
	}
}

func TestReplaceWreck_車体が空かなければ残骸を消すだけにする(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
	require.NoError(t, err)
	wreck, err := lifecycle.SpawnProp(world, "broken_bicycle", 10, 10)
	require.NoError(t, err)
	for y := range consts.Tile(40) {
		for x := range consts.Tile(40) {
			if (x == 0 && y == 0) || (x == 10 && y == 10) {
				continue
			}
			_, err := lifecycle.SpawnTile(world, consts.TileNameWall, x, y, nil)
			require.NoError(t, err)
		}
	}
	query.InvalidateSpatialIndex(world)

	_, ok, err := lifecycle.ReplaceWreck(world, wreck, nil, rand.New(rand.NewPCG(1, 0)))

	require.NoError(t, err)
	assert.Equal(t, []any{false, false, 0}, []any{ok, world.ECS.Alive(wreck), len(query.VehiclesOnStage(world))})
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
	assert.True(t, query.InVehicleBody(world, vehicle, plane.Coord[consts.Tile]{X: 5, Y: 6}), "枠は一緒に動く")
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

func TestTurnVehicle_運転する者の立つマスを中心に回る(t *testing.T) {
	t.Parallel()
	at := func(x, y consts.Tile) plane.Coord[consts.Tile] { return plane.Coord[consts.Tile]{X: x, Y: y} }
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, at(8, 13), "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "cube", at(10, 10))
	require.NoError(t, err)
	lifecycle.StartDriving(world, vehicle)

	lifecycle.TurnVehicle(world, vehicle, at(1, 0))

	assert.Equal(t, []any{true, at(11, 15), at(8, 13)}, []any{
		query.InVehicleBody(world, vehicle, at(8, 13)),
		world.Components.GridElement.Get(vehicle).Coord,
		world.Components.GridElement.Get(player).Coord,
	}, "立つマスは車体に残り、乗り物の位置は立つマスを中心に回った枠のマスへ移り、運転する者は動かない")
}

func TestTurnVehicle_停めた乗り物は位置を中心に回る(t *testing.T) {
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
	assert.ElementsMatch(t, want, query.BodyTiles(world, vehicle), "北を向いた幅3×長さ4の車体が、東を向いて位置から西へ伸びる長さ4×幅3になる")
}
