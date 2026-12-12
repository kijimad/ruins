package activity

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecuteDriveAction_上の入力で車体と設備とプレイヤーを前へ1歩動かし燃料を払う(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := consts.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, center)
	require.NoError(t, err)
	require.NoError(t, lifecycle.LoadDefaultCubeCargo(world, cube))
	loose, err := lifecycle.SpawnFieldItem(world, "bread", 9, 12, 1)
	require.NoError(t, err)
	lifecycle.StartDriving(world, cube)
	fuel := query.CubeFuelTotal(world, cube)
	cost := query.DriveFuelCost(query.CubeWeight(world, cube))

	handled, err := ExecuteDriveAction(world, gc.DirectionUp)
	require.NoError(t, err)
	require.True(t, handled)

	north := consts.Coord[consts.Tile]{Y: -1}
	assert.Equal(t, []consts.Coord[consts.Tile]{center.Add(north), center.Add(north), {X: 9, Y: 12}}, []consts.Coord[consts.Tile]{
		world.Components.GridElement.Get(cube).Coord,
		world.Components.GridElement.Get(player).Coord,
		world.Components.GridElement.Get(loose).Coord,
	}, "キューブとプレイヤーは動き、車体にただ置いた物は残る")
	seat, ok := query.FacilityAt(world, center.Add(north))
	require.True(t, ok)
	assert.True(t, world.Components.CubeControls.Has(seat), "操縦盤は一緒に動き、プレイヤーはその上にいる")
	_, ok = query.FacilityAt(world, consts.Coord[consts.Tile]{X: 8, Y: 12})
	assert.True(t, ok, "容器も相対位置を保って動く")
	assert.Equal(t, fuel-cost, query.CubeFuelTotal(world, cube), "1歩ぶんの燃料を払う")
}

func TestExecuteDriveAction_運転できないときは動かず燃料も払わない(t *testing.T) {
	t.Parallel()
	center := consts.Coord[consts.Tile]{X: 10, Y: 10}
	tests := []struct {
		name  string
		setup func(t *testing.T, world w.World, cube ecs.Entity)
		log   i18n.Msgid
	}{
		{
			name: "燃料が足りない",
			setup: func(_ *testing.T, world w.World, cube ecs.Entity) {
				world.Components.Charge.Get(cube).Current = 0
			},
			log: "The cube is out of fuel.",
		},
		{
			name: "行き先に通れない置物がある",
			setup: func(t *testing.T, world w.World, _ ecs.Entity) {
				t.Helper()
				_, err := lifecycle.SpawnTile(world, consts.TileNameWall, 9, 9, nil)
				require.NoError(t, err)
				query.InvalidateSpatialIndex(world)
			},
			log: "The cube cannot move that way.",
		},
		{
			name: "車体の中の敵の方へ動く",
			setup: func(t *testing.T, world w.World, _ ecs.Entity) {
				t.Helper()
				_, err := lifecycle.SpawnEnemy(world, consts.Coord[consts.Tile]{X: 9, Y: 11}, "fireball")
				require.NoError(t, err)
				query.InvalidateSpatialIndex(world)
			},
			log: "The cube cannot move that way.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, center, "ash")
			require.NoError(t, err)
			cube, err := lifecycle.SpawnCube(world, center)
			require.NoError(t, err)
			lifecycle.StartDriving(world, cube)
			tt.setup(t, world, cube)
			fuel := query.CubeFuelTotal(world, cube)

			handled, err := ExecuteDriveAction(world, gc.DirectionUp)
			require.NoError(t, err)
			require.True(t, handled)

			assert.Equal(t, center, world.Components.GridElement.Get(cube).Coord)
			assert.Equal(t, fuel, query.CubeFuelTotal(world, cube))
			assert.Equal(t, []string{query.T(world, tt.log)}, query.GetGameLog(world).GetHistory())
		})
	}
}

func TestExecuteDriveAction_運転の1歩は動いた先の車体で一番大きい移動コストを足す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := consts.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, center)
	require.NoError(t, err)
	_, err = lifecycle.SpawnProp(world, "chair", 8, 9)
	require.NoError(t, err)
	lifecycle.StartDriving(world, cube)

	apBefore := world.Components.TurnBased.Get(player).AP.Current
	handled, err := ExecuteDriveAction(world, gc.DirectionUp)
	require.NoError(t, err)
	require.True(t, handled)

	assert.Equal(t, consts.StandardActionCost+100, apBefore-world.Components.TurnBased.Get(player).AP.Current, "車体の角が椅子の上を通る")
}

func TestExecuteInteraction_運転している間は操縦盤のほかの設備を使わない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := consts.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, center)
	require.NoError(t, err)
	require.NoError(t, lifecycle.LoadDefaultCubeCargo(world, cube))
	storage, ok := query.FacilityAt(world, consts.Coord[consts.Tile]{X: 8, Y: 13})
	require.True(t, ok)
	lifecycle.StartDriving(world, cube)

	result, err := ExecuteInteraction(player, storage, gc.InteractionStorage, world)
	require.NoError(t, err)

	assert.False(t, result.Success)
	assert.Equal(t, []string{query.T(world, "You cannot use facilities while driving.")}, query.GetGameLog(world).GetHistory())
}

func TestExecuteMoveAction_操縦盤から外れていれば車体を停めて歩く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := consts.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center.Add(consts.Coord[consts.Tile]{X: 1, Y: 1}), "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, center)
	require.NoError(t, err)
	lifecycle.StartDriving(world, cube)

	handled, err := ExecuteDriveAction(world, gc.DirectionRight)
	require.NoError(t, err)
	require.False(t, handled, "操縦盤の上にいないので運転の入力にしない")
	require.NoError(t, ExecuteMoveAction(world, gc.DirectionRight))

	assert.Equal(t, []consts.Coord[consts.Tile]{center, {X: 12, Y: 11}}, []consts.Coord[consts.Tile]{
		world.Components.GridElement.Get(cube).Coord,
		world.Components.GridElement.Get(player).Coord,
	}, "車体は動かず、プレイヤーが歩く")
	assert.True(t, world.Components.Deployed.Has(cube), "車体を停める")
}

func TestExecuteInteraction_運転している間は隣に停めた別のキューブの操縦盤を使わない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := consts.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	driven, err := lifecycle.SpawnCube(world, center)
	require.NoError(t, err)
	parked, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 14, Y: 10})
	require.NoError(t, err)
	lifecycle.StartDriving(world, driven)
	seat, ok := query.CubeControlsOf(world, parked)
	require.True(t, ok)

	result, err := ExecuteInteraction(player, seat, gc.InteractionOpenCubeMenu, world)
	require.NoError(t, err)

	assert.False(t, result.Success)
	assert.Equal(t, []string{query.T(world, "You cannot use facilities while driving.")}, query.GetGameLog(world).GetHistory())
}

func TestExecuteInteraction_遺跡へ入るときは運転しているキューブを停める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := consts.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, center)
	require.NoError(t, err)
	lifecycle.StartDriving(world, cube)
	entrance, err := lifecycle.SpawnDungeonEntrance(world, center.X, center.Y, "亡者の森")
	require.NoError(t, err)

	_, err = ExecuteInteraction(player, entrance, gc.InteractionDungeonEnter, world)
	require.NoError(t, err)

	assert.True(t, world.Components.Deployed.Has(cube))
}

func TestExecuteDriveAction_右の入力は操縦盤を中心に右へ90度向き直り動かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := consts.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, center)
	require.NoError(t, err)
	require.NoError(t, lifecycle.LoadDefaultCubeCargo(world, cube))
	lifecycle.StartDriving(world, cube)
	fuel := query.CubeFuelTotal(world, cube)
	cost := query.DriveFuelCost(query.CubeWeight(world, cube))

	handled, err := ExecuteDriveAction(world, gc.DirectionRight)
	require.NoError(t, err)
	require.True(t, handled)

	assert.Equal(t, consts.Coord[consts.Tile]{X: 1}, query.CubeFacing(world, cube), "東を向く")
	assert.Equal(t, []consts.Coord[consts.Tile]{center, center}, []consts.Coord[consts.Tile]{
		world.Components.GridElement.Get(cube).Coord,
		world.Components.GridElement.Get(player).Coord,
	}, "操縦盤とプレイヤーは動かない")
	_, ok := query.FacilityAt(world, consts.Coord[consts.Tile]{X: 7, Y: 8})
	assert.True(t, ok, "後ろの左の容器は、操縦盤を中心に回ったマスへ移る")
	assert.Equal(t, fuel-cost, query.CubeFuelTotal(world, cube), "向き直りも1歩と同じ燃料を払う")
}

func TestExecuteDriveAction_向き直った先が塞がっていれば回らず燃料も払わない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := consts.Coord[consts.Tile]{X: 10, Y: 10}
	_, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, center)
	require.NoError(t, err)
	// 東を向くと、車体は操縦盤から西へ伸び、北の2行も車体になる
	_, err = lifecycle.SpawnTile(world, consts.TileNameWall, 8, 8, nil)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)
	lifecycle.StartDriving(world, cube)
	fuel := query.CubeFuelTotal(world, cube)

	handled, err := ExecuteDriveAction(world, gc.DirectionRight)
	require.NoError(t, err)
	require.True(t, handled)

	assert.Equal(t, consts.Coord[consts.Tile]{Y: -1}, query.CubeFacing(world, cube), "北を向いたまま")
	assert.Equal(t, fuel, query.CubeFuelTotal(world, cube))
	assert.Equal(t, []string{query.T(world, "The cube cannot move that way.")}, query.GetGameLog(world).GetHistory())
}

func TestExecuteDriveAction_回る途中に塞ぐ物があれば回らない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := consts.Coord[consts.Tile]{X: 10, Y: 10}
	_, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, center)
	require.NoError(t, err)
	// 後ろの左の角が回る途中に通るマス。回り終えた車体には入らない
	_, err = lifecycle.SpawnTile(world, consts.TileNameWall, 6, 11, nil)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)
	lifecycle.StartDriving(world, cube)

	handled, err := ExecuteDriveAction(world, gc.DirectionRight)
	require.NoError(t, err)
	require.True(t, handled)

	assert.Equal(t, consts.Coord[consts.Tile]{Y: -1}, query.CubeFacing(world, cube), "北を向いたまま")
	assert.Equal(t, []string{query.T(world, "The cube cannot move that way.")}, query.GetGameLog(world).GetHistory())
}

func TestDriveCube_停めたキューブは動かさない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := consts.Coord[consts.Tile]{X: 10, Y: 10}
	_, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, center)
	require.NoError(t, err)
	query.InvalidateSpatialIndex(world)

	moved := driveCube(world, cube, consts.Coord[consts.Tile]{Y: -1})

	assert.Equal(t, []any{false, center}, []any{moved, world.Components.GridElement.Get(cube).Coord}, "操縦盤の上にいても、運転を始めていなければ動かない")
}

func TestExecuteDriveAction_矢印は車体から見た前後と左右の向き直りになる(t *testing.T) {
	t.Parallel()
	center := consts.Coord[consts.Tile]{X: 10, Y: 10}
	north := consts.Coord[consts.Tile]{Y: -1}
	east := consts.Coord[consts.Tile]{X: 1}
	tests := []struct {
		name   string
		facing consts.Coord[consts.Tile]
		input  gc.Direction
		want   []consts.Coord[consts.Tile]
	}{
		{name: "下は向きを変えずに後ろへ1歩", facing: north, input: gc.DirectionDown, want: []consts.Coord[consts.Tile]{{X: 10, Y: 11}, north}},
		{name: "左は左へ90度向き直る", facing: north, input: gc.DirectionLeft, want: []consts.Coord[consts.Tile]{center, {X: -1}}},
		{name: "東を向いていれば上は東へ1歩", facing: east, input: gc.DirectionUp, want: []consts.Coord[consts.Tile]{{X: 11, Y: 10}, east}},
		{name: "東を向いていれば右は南へ向き直る", facing: east, input: gc.DirectionRight, want: []consts.Coord[consts.Tile]{center, {Y: 1}}},
		{name: "斜めは何もしない", facing: north, input: gc.DirectionUpRight, want: []consts.Coord[consts.Tile]{center, north}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, center, "ash")
			require.NoError(t, err)
			cube, err := lifecycle.SpawnCube(world, center)
			require.NoError(t, err)
			lifecycle.TurnCube(world, cube, tt.facing)
			query.InvalidateSpatialIndex(world)
			lifecycle.StartDriving(world, cube)

			handled, err := ExecuteDriveAction(world, tt.input)
			require.NoError(t, err)

			assert.True(t, handled)
			assert.Equal(t, tt.want, []consts.Coord[consts.Tile]{world.Components.GridElement.Get(cube).Coord, query.CubeFacing(world, cube)})
		})
	}
}

func TestExecuteDriveAction_運転していなければ受けない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := consts.Coord[consts.Tile]{X: 10, Y: 10}
	_, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnCube(world, center)
	require.NoError(t, err)

	handled, err := ExecuteDriveAction(world, gc.DirectionUp)
	require.NoError(t, err)

	assert.False(t, handled, "停めたキューブの操縦盤の上では、矢印はふつうの歩きになる")
}

func TestExecuteInteraction_運転している間も車体の設備は点け消しできる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := consts.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, center)
	require.NoError(t, err)
	lamp, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, lamp, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	lifecycle.StartDriving(world, cube)

	result, err := ExecuteInteraction(player, lamp, gc.InteractionToggleFacility, world)
	require.NoError(t, err)

	assert.True(t, result.Success)
	assert.True(t, query.IsSwitchedOn(world, lamp))
}
