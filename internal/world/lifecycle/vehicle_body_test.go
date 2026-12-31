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

func TestSpawnVehicle_停めた乗り物と行の形の枠を作る(t *testing.T) {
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

	frames := 0
	for _, f := range query.BodyFacilities(world, vehicle) {
		if world.Components.VehicleFrame.Has(f) {
			frames++
		}
	}
	assert.Equal(t, 12, frames, "幅3×長さ4の枠")
	assert.True(t, query.InVehicleBody(world, vehicle, center), "位置は車体のマス")
}

func TestSpawnVehicle_自転車は前と後ろの2マスで燃料タンクを持たない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	at := plane.Coord[consts.Tile]{X: 7, Y: 8}

	vehicle, err := lifecycle.SpawnVehicle(world, "bicycle", at)
	require.NoError(t, err)

	frames := map[plane.Coord[consts.Tile]]rawschema.ItemId{}
	for _, f := range query.BodyFacilities(world, vehicle) {
		frames[world.Components.GridElement.Get(f).Coord] = world.Components.ItemSource.Get(f).ID
	}
	assert.Equal(t, map[plane.Coord[consts.Tile]]rawschema.ItemId{
		at:                                     "bicycle_front",
		at.Add(plane.Coord[consts.Tile]{Y: 1}): "bicycle_rear",
	}, frames, "前を北にして、位置に前の半分、その南に後ろの半分")
	assert.False(t, world.Components.EnergyStore.Has(vehicle))
}

func TestSpawnVehicle_引けない枠があれば何も置かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	raws := world.Resources.RawMaster
	raws.Vehicles = &[]rawschema.Vehicle{{Id: "cube", Name: "Cube", Body: []rawschema.VehicleBodyTile{
		{Frame: "cube_frame"},
		{Dy: 1, Frame: "no_such_frame"},
	}}}
	world.Resources.RawMaster = raws

	_, err := lifecycle.SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 7, Y: 8})

	require.Error(t, err)
	vehicles := ecs.NewFilter1[gc.Vehicle](world.ECS).Query()
	frames := ecs.NewFilter1[gc.VehicleFrame](world.ECS).Query()
	counts := []int{vehicles.Count(), frames.Count()}
	vehicles.Close()
	frames.Close()
	assert.Equal(t, []int{0, 0}, counts, "乗り物も、引ける1枚目の枠も置かない")
}

func TestRemoveFrame_InstallFrame_部品を外しても車体のマスは残り同じ種類の部品だけを付けられる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	at := plane.Coord[consts.Tile]{X: 7, Y: 8}
	rear := at.Add(plane.Coord[consts.Tile]{Y: 1})
	player, err := lifecycle.SpawnPlayer(world, at, "ash")
	require.NoError(t, err)
	bike, err := lifecycle.SpawnVehicle(world, "bicycle", at)
	require.NoError(t, err)
	old := query.BodyFrames(world, bike)[1]
	world.Components.Charge.Get(old).Current = 12
	front, err := lifecycle.SpawnBackpackItem(world, "bicycle_front", 1)
	require.NoError(t, err)

	require.NoError(t, lifecycle.RemoveFrame(world, old, player))
	afterRemove := []any{
		world.Components.LocationInBackpack.Get(old).Owner,
		world.Components.Charge.Get(old).Current,
		len(query.BodyTiles(world, bike)),
		len(query.MissingSlots(world, bike)),
	}
	mismatch := lifecycle.InstallFrame(world, bike, front, player, rear)
	require.NoError(t, lifecycle.InstallFrame(world, bike, old, player, rear))

	assert.Equal(t, []any{player, 12, 2, 1}, afterRemove, "外した部品は耐久を持ったまま持ち物へ入り、車体は2マスのまま後ろが欠ける")
	require.ErrorIs(t, mismatch, lifecycle.ErrFrameKindMismatch, "前の部品は後ろのマスに付かない")
	assert.Equal(t, []any{rear, true, 0}, []any{
		world.Components.GridElement.Get(old).Coord,
		world.Components.Prop.Has(old),
		len(query.MissingSlots(world, bike)),
	}, "後ろの部品を付け直すと欠けが無くなる")
}

func TestRemoveFrame_設備の載った部品は外さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	at := plane.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 2, Y: 2}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnVehicle(world, "cube", at)
	require.NoError(t, err)
	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, item, at)
	require.NoError(t, err)
	frame, ok := query.FrameAt(world, cube, at)
	require.True(t, ok)

	err = lifecycle.RemoveFrame(world, frame, player)

	require.ErrorIs(t, err, lifecycle.ErrFrameUnderFacility)
	assert.True(t, world.Components.Prop.Has(frame), "部品は車体に付いたまま")
}

func TestReplaceWreck_残骸を部品の欠けた乗り物に置き換える(t *testing.T) {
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

		for _, f := range query.BodyFrames(world, vehicle) {
			c := world.Components.Charge.Get(f)
			require.True(t, c.Current >= 1 && c.Current <= c.Max, "残る部品の耐久は1から上限まで")
		}
		assert.Equal(t, []any{false, plane.Coord[consts.Tile]{X: 10, Y: 10}, rawschema.VehicleId("bicycle"), 1, 2}, []any{
			world.ECS.Alive(wreck),
			world.Components.GridElement.Get(vehicle).Coord,
			world.Components.VehicleSource.Get(vehicle).ID,
			len(query.MissingSlots(world, vehicle)),
			len(query.BodyTiles(world, vehicle)),
		}, "残骸は消え、残骸のマスを位置にした2マスの自転車が、部品を1つ欠いて停まる")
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
