package activity

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecuteDriveAction_上の入力で車体と設備とプレイヤーを前へ1歩動かし燃料を使う(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)
	chest, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, vehicle, chest, world.Components.GridElement.Get(vehicle).Add(plane.Coord[consts.Tile]{X: -2, Y: 3}))
	require.NoError(t, err)
	loose, err := lifecycle.SpawnFieldItem(world, "bread", 9, 12, 1)
	require.NoError(t, err)
	lifecycle.StartDriving(world, vehicle)
	fuel := query.VehicleFuelTotal(world, vehicle)
	cost := query.DriveFuelCost(query.VehicleWeight(world, vehicle))

	handled, err := ExecuteDriveAction(world, gc.DirectionUp)
	require.NoError(t, err)
	require.True(t, handled)

	north := plane.Coord[consts.Tile]{Y: -1}
	assert.Equal(t, []plane.Coord[consts.Tile]{center.Add(north), center.Add(north), {X: 9, Y: 12}}, []plane.Coord[consts.Tile]{
		world.Components.GridElement.Get(vehicle).Coord,
		world.Components.GridElement.Get(player).Coord,
		world.Components.GridElement.Get(loose).Coord,
	}, "乗り物とプレイヤーは動き、車体にただ置いた物は残る")
	assert.True(t, query.PlayerOnVehicleBody(world, vehicle), "枠は一緒に動き、プレイヤーは車体の上にいる")
	assert.Len(t, query.PartsAt(world, vehicle, plane.Coord[consts.Tile]{X: 8, Y: 12}), 1, "容器も相対位置を保って動く")
	assert.Equal(t, fuel-cost, query.VehicleFuelTotal(world, vehicle), "1歩ぶんの燃料を使う")
}

func TestExecuteDriveAction_運転できないときは動かず燃料も使わない(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	tests := []struct {
		name  string
		setup func(t *testing.T, world w.World, vehicle ecs.Entity)
		log   i18n.Msgid
	}{
		{
			name: "燃料が足りない",
			setup: func(_ *testing.T, world w.World, vehicle ecs.Entity) {
				world.Components.EnergyStore.Get(vehicle).Amount = 0
			},
			log: "The vehicle is out of fuel.",
		},
		{
			name: "行き先に通れない置物がある",
			setup: func(t *testing.T, world w.World, _ ecs.Entity) {
				t.Helper()
				_, err := lifecycle.SpawnTile(world, consts.TileNameWall, 9, 9, nil)
				require.NoError(t, err)
				query.InvalidateSpatialIndex(world)
			},
			log: "The vehicle cannot move that way.",
		},
		{
			name: "車体の中の敵の方へ動く",
			setup: func(t *testing.T, world w.World, _ ecs.Entity) {
				t.Helper()
				_, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 9, Y: 11}, "fireball")
				require.NoError(t, err)
				query.InvalidateSpatialIndex(world)
			},
			log: "The vehicle cannot move that way.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, center, "ash")
			require.NoError(t, err)
			vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
			require.NoError(t, err)
			lifecycle.StartDriving(world, vehicle)
			tt.setup(t, world, vehicle)
			fuel := query.VehicleFuelTotal(world, vehicle)

			handled, err := ExecuteDriveAction(world, gc.DirectionUp)
			require.NoError(t, err)
			require.True(t, handled)

			assert.Equal(t, center, world.Components.GridElement.Get(vehicle).Coord)
			assert.Equal(t, fuel, query.VehicleFuelTotal(world, vehicle))
			assert.Equal(t, []string{query.T(world, tt.log)}, query.GetGameLog(world).GetHistory())
		})
	}
}

func TestExecuteDriveAction_部品が欠けていれば動かず理由を出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetUserSettings(world).Language = "en"
	front := plane.Coord[consts.Tile]{X: 10, Y: 10}
	_, err := lifecycle.SpawnPlayer(world, front, "ash")
	require.NoError(t, err)
	bike, err := lifecycle.SpawnVehicle(world, "bicycle", front)
	require.NoError(t, err)
	lifecycle.Destroy(world, query.PartsAt(world, bike, front.Add(plane.Coord[consts.Tile]{Y: 1}))[:2])
	lifecycle.StartDriving(world, bike)

	handled, err := ExecuteDriveAction(world, gc.DirectionUp)
	require.NoError(t, err)
	require.True(t, handled)

	assert.Equal(t, front, world.Components.GridElement.Get(bike).Coord)
	assert.Equal(t, []string{"The vehicle lacks strength for its weight: Power 0/58, Rotation 40/58"}, query.GetGameLog(world).GetHistory())
}

func TestExecuteDriveAction_部品が揃っていても乗る者が重ければ動かない(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		bodyKg   int
		moved    bool
		wantLogs []string
	}{
		{name: "体重50kgなら進む", bodyKg: 50, moved: true, wantLogs: []string{}},
		{name: "体重80kgなら要る値に届かず止まる", bodyKg: 80, wantLogs: []string{"The vehicle lacks strength for its weight: Power 80/92, Rotation 80/92, Control 80/92"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			query.GetUserSettings(world).Language = "en"
			front := plane.Coord[consts.Tile]{X: 10, Y: 10}
			player, err := lifecycle.SpawnPlayer(world, front, "ash")
			require.NoError(t, err)
			world.Components.Weight.Get(player).Milligram = consts.Milligram(tt.bodyKg * consts.MilligramPerKg)
			bike, err := lifecycle.SpawnVehicle(world, "bicycle", front)
			require.NoError(t, err)
			lifecycle.StartDriving(world, bike)

			handled, err := ExecuteDriveAction(world, gc.DirectionUp)
			require.NoError(t, err)
			require.True(t, handled)

			assert.Equal(t, []any{tt.moved, tt.wantLogs}, []any{world.Components.GridElement.Get(bike).Coord != front, query.GetGameLog(world).GetHistory()})
		})
	}
}

func TestExecuteDriveAction_運転の1歩は動いた先の車体で一番大きい移動コストを足す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)
	_, err = lifecycle.SpawnProp(world, "chair", 8, 9)
	require.NoError(t, err)
	lifecycle.StartDriving(world, vehicle)

	apBefore := world.Components.TurnBased.Get(player).AP.Current
	handled, err := ExecuteDriveAction(world, gc.DirectionUp)
	require.NoError(t, err)
	require.True(t, handled)

	assert.Equal(t, consts.StandardActionCost+100, apBefore-world.Components.TurnBased.Get(player).AP.Current, "車体の角が椅子の上を通る")
}

func TestExecuteMoveAction_車体から外れていれば車体を停めて歩く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center.Add(plane.Coord[consts.Tile]{X: 1, Y: 1}), "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)
	lifecycle.StartDriving(world, vehicle)

	handled, err := ExecuteDriveAction(world, gc.DirectionRight)
	require.NoError(t, err)
	require.False(t, handled, "車体の上にいないので運転の入力にしない")
	require.NoError(t, ExecuteMoveAction(world, gc.DirectionRight))

	assert.Equal(t, []plane.Coord[consts.Tile]{center, {X: 12, Y: 11}}, []plane.Coord[consts.Tile]{
		world.Components.GridElement.Get(vehicle).Coord,
		world.Components.GridElement.Get(player).Coord,
	}, "車体は動かず、プレイヤーが歩く")
	assert.True(t, world.Components.Deployed.Has(vehicle), "車体を停める")
}

func TestExecuteInteraction_遺跡へ入るときは運転している乗り物を停める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)
	lifecycle.StartDriving(world, vehicle)
	entrance, err := lifecycle.SpawnDungeonEntrance(world, "dungeon_entrance", center.X, center.Y, "亡者の森")
	require.NoError(t, err)

	_, err = ExecuteInteraction(player, entrance, gc.InteractionDungeonEnter, world)
	require.NoError(t, err)

	assert.True(t, world.Components.Deployed.Has(vehicle))
}

func TestExecuteDriveAction_右の入力は立つマスを中心に右へ90度向き直り動かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)
	chest, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, vehicle, chest, world.Components.GridElement.Get(vehicle).Add(plane.Coord[consts.Tile]{X: -2, Y: 3}))
	require.NoError(t, err)
	lifecycle.StartDriving(world, vehicle)
	fuel := query.VehicleFuelTotal(world, vehicle)
	cost := query.DriveFuelCost(query.VehicleWeight(world, vehicle))

	handled, err := ExecuteDriveAction(world, gc.DirectionRight)
	require.NoError(t, err)
	require.True(t, handled)

	assert.Equal(t, plane.Coord[consts.Tile]{X: 1}, query.VehicleFacing(world, vehicle), "東を向く")
	assert.Equal(t, []plane.Coord[consts.Tile]{center, center}, []plane.Coord[consts.Tile]{
		world.Components.GridElement.Get(vehicle).Coord,
		world.Components.GridElement.Get(player).Coord,
	}, "乗り物の位置とプレイヤーは動かない")
	assert.Len(t, query.PartsAt(world, vehicle, plane.Coord[consts.Tile]{X: 7, Y: 8}), 1, "後ろの左の容器は、立つマスを中心に回ったマスへ移る")
	assert.Equal(t, fuel-cost, query.VehicleFuelTotal(world, vehicle), "向き直りも1歩と同じ燃料を使う")
}

func TestExecuteDriveAction_向き直った先が塞がっていれば回らず燃料も使わない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	_, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)
	// 東を向くと、車体は立つマスから西へ伸び、北の2行も車体になる
	_, err = lifecycle.SpawnTile(world, consts.TileNameWall, 8, 8, nil)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)
	lifecycle.StartDriving(world, vehicle)
	fuel := query.VehicleFuelTotal(world, vehicle)

	handled, err := ExecuteDriveAction(world, gc.DirectionRight)
	require.NoError(t, err)
	require.True(t, handled)

	assert.Equal(t, plane.Coord[consts.Tile]{Y: -1}, query.VehicleFacing(world, vehicle), "北を向いたまま")
	assert.Equal(t, fuel, query.VehicleFuelTotal(world, vehicle))
	assert.Equal(t, []string{query.T(world, "The vehicle cannot move that way.")}, query.GetGameLog(world).GetHistory())
}

func TestExecuteDriveAction_回る途中に塞ぐ物があれば回らない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	_, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)
	// 後ろの左の角が回る途中に通るマス。回り終えた車体には入らない
	_, err = lifecycle.SpawnTile(world, consts.TileNameWall, 6, 11, nil)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)
	lifecycle.StartDriving(world, vehicle)

	handled, err := ExecuteDriveAction(world, gc.DirectionRight)
	require.NoError(t, err)
	require.True(t, handled)

	assert.Equal(t, plane.Coord[consts.Tile]{Y: -1}, query.VehicleFacing(world, vehicle), "北を向いたまま")
	assert.Equal(t, []string{query.T(world, "The vehicle cannot move that way.")}, query.GetGameLog(world).GetHistory())
}

func TestDriveVehicle_停めた乗り物は動かさない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	_, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)

	moved := driveVehicle(world, vehicle, plane.Coord[consts.Tile]{Y: -1})

	assert.Equal(t, []any{false, center}, []any{moved, world.Components.GridElement.Get(vehicle).Coord}, "車体の上にいても、運転を始めていなければ動かない")
}

func TestExecuteDriveAction_矢印は車体から見た前後と左右の向き直りになる(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	north := plane.Coord[consts.Tile]{Y: -1}
	east := plane.Coord[consts.Tile]{X: 1}
	tests := []struct {
		name   string
		facing plane.Coord[consts.Tile]
		input  gc.Direction
		want   []plane.Coord[consts.Tile]
	}{
		{name: "下は向きを変えずに後ろへ1歩", facing: north, input: gc.DirectionDown, want: []plane.Coord[consts.Tile]{{X: 10, Y: 11}, north}},
		{name: "左は左へ90度向き直る", facing: north, input: gc.DirectionLeft, want: []plane.Coord[consts.Tile]{center, {X: -1}}},
		{name: "東を向いていれば上は東へ1歩", facing: east, input: gc.DirectionUp, want: []plane.Coord[consts.Tile]{{X: 11, Y: 10}, east}},
		{name: "東を向いていれば右は南へ向き直る", facing: east, input: gc.DirectionRight, want: []plane.Coord[consts.Tile]{center, {Y: 1}}},
		{name: "斜めは何もしない", facing: north, input: gc.DirectionUpRight, want: []plane.Coord[consts.Tile]{center, north}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, center, "ash")
			require.NoError(t, err)
			vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
			require.NoError(t, err)
			lifecycle.TurnVehicle(world, vehicle, tt.facing)
			query.InvalidateSpatialIndex(world)
			lifecycle.StartDriving(world, vehicle)

			handled, err := ExecuteDriveAction(world, tt.input)
			require.NoError(t, err)

			assert.True(t, handled)
			assert.Equal(t, tt.want, []plane.Coord[consts.Tile]{world.Components.GridElement.Get(vehicle).Coord, query.VehicleFacing(world, vehicle)})
		})
	}
}

func TestExecuteDriveAction_運転していなければ受けない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	_, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)

	handled, err := ExecuteDriveAction(world, gc.DirectionUp)
	require.NoError(t, err)

	assert.False(t, handled, "停めた乗り物の車体の上では、矢印はふつうの歩きになる")
}

func TestExecuteDriveAction_自転車は後ろの半分からも燃料を使わずに運転し立つマスを中心に向き直る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	front := plane.Coord[consts.Tile]{X: 10, Y: 10}
	rear := front.Add(plane.Coord[consts.Tile]{Y: 1})
	player, err := lifecycle.SpawnPlayer(world, rear, "ash")
	require.NoError(t, err)
	bike, err := lifecycle.SpawnVehicle(world, "bicycle", front)
	require.NoError(t, err)
	_, err = ExecuteInteraction(player, bike, gc.InteractionDrive, world)
	require.NoError(t, err)

	handled, err := ExecuteDriveAction(world, gc.DirectionUp)
	require.NoError(t, err)
	require.True(t, handled)
	afterStep := []plane.Coord[consts.Tile]{world.Components.GridElement.Get(bike).Coord, world.Components.GridElement.Get(player).Coord}

	handled, err = ExecuteDriveAction(world, gc.DirectionRight)
	require.NoError(t, err)
	require.True(t, handled)

	north := plane.Coord[consts.Tile]{Y: -1}
	assert.Equal(t, []plane.Coord[consts.Tile]{front.Add(north), rear.Add(north)}, afterStep, "燃料タンクが無くても前へ1歩進む")
	assert.ElementsMatch(t, []plane.Coord[consts.Tile]{front, front.Add(plane.Coord[consts.Tile]{X: 1})}, query.BodyTiles(world, bike),
		"後ろの半分に立って東へ向き直ると、前の半分が立つマスの東へ回る")
	assert.Equal(t, []plane.Coord[consts.Tile]{front.Add(plane.Coord[consts.Tile]{X: 1}), front}, []plane.Coord[consts.Tile]{
		world.Components.GridElement.Get(bike).Coord,
		world.Components.GridElement.Get(player).Coord,
	}, "乗り物の位置は前の半分と一緒に回り、運転する者は動かない")
}
