package aiinput

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPlanFollowAction(t *testing.T) {
	t.Parallel()
	// 空のキューブの1歩は基準の燃料ポイントだけかかる
	step := query.FollowFuelCost(0)
	tests := []struct {
		name         string
		cubeAt       consts.Coord[consts.Tile]
		subState     gc.AIStateSubState
		fuel         consts.Heat
		wantBehavior gc.BehaviorName
		wantDest     consts.Coord[consts.Tile]
		wantFuel     consts.Heat
		wantSub      gc.AIStateSubState
		wantMovement rawschema.MovementPatternType
	}{
		{"休んでいて距離が開く前は動かない", consts.Coord[consts.Tile]{X: 8, Y: 5}, gc.AIStateWaiting, 100, gc.BehaviorWait, consts.Coord[consts.Tile]{}, 100, gc.AIStateWaiting, rawschema.Follow},
		{"休んでいて距離が開いたら追いかけ始める", consts.Coord[consts.Tile]{X: 9, Y: 5}, gc.AIStateWaiting, 100, gc.BehaviorMove, consts.Coord[consts.Tile]{X: 8, Y: 5}, 100 - step, gc.AIStateDriving, rawschema.Follow},
		{"追いかけている間は近くても隣まで寄る", consts.Coord[consts.Tile]{X: 8, Y: 5}, gc.AIStateDriving, 100, gc.BehaviorMove, consts.Coord[consts.Tile]{X: 7, Y: 5}, 100 - step, gc.AIStateDriving, rawschema.Follow},
		{"隣に追いついたら休む", consts.Coord[consts.Tile]{X: 6, Y: 5}, gc.AIStateDriving, 100, gc.BehaviorWait, consts.Coord[consts.Tile]{}, 100, gc.AIStateWaiting, rawschema.Follow},
		{"燃料が足りなければ待機の方針へ切り替えて休む", consts.Coord[consts.Tile]{X: 8, Y: 5}, gc.AIStateDriving, step - 1, gc.BehaviorWait, consts.Coord[consts.Tile]{}, step - 1, gc.AIStateWaiting, rawschema.Stationary},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			cube, err := lifecycle.SpawnCube(world, tt.cubeAt)
			require.NoError(t, err)
			solo := world.Components.SoloAI.Get(cube)
			solo.SubState = tt.subState
			world.Components.Charge.Get(cube).Current = int(tt.fuel)

			rp := newSoloPlanner(newTestRNG())
			act := rp.planFollowAction(world, cube, solo, world.Components.GridElement.Get(cube))

			require.NotNil(t, act)
			assert.Equal(t, tt.wantBehavior, act.BehaviorName)
			if tt.wantBehavior == gc.BehaviorMove {
				p, ok := act.Params.(*gc.MoveParams)
				require.True(t, ok)
				assert.Equal(t, tt.wantDest, p.Destination.Coord)
			}
			assert.Equal(t, tt.wantFuel, query.CubeFuelTotal(world, cube))
			assert.Equal(t, tt.wantSub, solo.SubState)
			assert.Equal(t, tt.wantMovement, solo.Movement)
		})
	}
}

func TestPlanFollowAction_AP不足なら燃料を払わず行動を終える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 8, Y: 5})
	require.NoError(t, err)
	solo := world.Components.SoloAI.Get(cube)
	solo.SubState = gc.AIStateDriving
	world.Components.TurnBased.Get(cube).AP.Current = consts.StandardActionCost - 1

	rp := newSoloPlanner(newTestRNG())
	act := rp.planFollowAction(world, cube, solo, world.Components.GridElement.Get(cube))

	assert.Nil(t, act)
	assert.Equal(t, consts.CubeFuelCapacityBase, query.CubeFuelTotal(world, cube))
}

func TestCullDistantSolo_追従中のキューブは圏外でも残す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
	require.NoError(t, err)
	far := consts.Coord[consts.Tile]{X: consts.Tile(activationRadius + 5), Y: 0}
	following, err := lifecycle.SpawnCube(world, far)
	require.NoError(t, err)
	staying, err := lifecycle.SpawnCube(world, far.Add(consts.Coord[consts.Tile]{Y: 1}))
	require.NoError(t, err)
	world.Components.SoloAI.Get(staying).Movement = rawschema.Stationary

	kept, err := cullDistantSolo(world, []ecs.Entity{following, staying})
	require.NoError(t, err)
	assert.Equal(t, []ecs.Entity{following}, kept)
}

func TestPlanFollowAction_展開中は方針を保ったまま休む(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 15, Y: 5})
	require.NoError(t, err)
	require.True(t, lifecycle.DeployCube(world, cube))
	solo := world.Components.SoloAI.Get(cube)
	solo.SubState = gc.AIStateDriving

	rp := newSoloPlanner(newTestRNG())
	act := rp.planFollowAction(world, cube, solo, world.Components.GridElement.Get(cube))

	require.NotNil(t, act)
	assert.Equal(t, gc.BehaviorWait, act.BehaviorName)
	assert.Equal(t, rawschema.Follow, solo.Movement)
	assert.Equal(t, gc.AIStateWaiting, solo.SubState)
	assert.Equal(t, consts.CubeFuelCapacityBase, query.CubeFuelTotal(world, cube))
}

func TestPlan_戦わない方針のキューブは隣の敵に殴られても付いてくる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 9, Y: 5})
	require.NoError(t, err)
	_, err = lifecycle.SpawnEnemy(world, consts.Coord[consts.Tile]{X: 10, Y: 5}, "stray_dog")
	require.NoError(t, err)
	solo := world.Components.SoloAI.Get(cube)
	solo.ReactToHostile()

	rp := newSoloPlanner(newTestRNG())
	act := rp.Plan(world, cube)

	require.NotNil(t, act)
	require.Equal(t, gc.BehaviorMove, act.BehaviorName)
	p, ok := act.Params.(*gc.MoveParams)
	require.True(t, ok)
	assert.Equal(t, consts.Coord[consts.Tile]{X: 8, Y: 5}, p.Destination.Coord)
	assert.Equal(t, rawschema.Passive, solo.CombatCurrent)
}

func TestPlanFollowAction_最短の隣に仲間がいれば回り込む(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	// 仲間のマスだけが最短になるよう上下を塞ぐ
	for _, y := range []consts.Tile{4, 6} {
		_, err = lifecycle.SpawnProp(world, "barrel", 7, y)
		require.NoError(t, err)
	}
	_, err = lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 7, Y: 5})
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 8, Y: 5})
	require.NoError(t, err)
	solo := world.Components.SoloAI.Get(cube)
	solo.SubState = gc.AIStateDriving

	rp := newSoloPlanner(newTestRNG())
	act := rp.planFollowAction(world, cube, solo, world.Components.GridElement.Get(cube))

	require.NotNil(t, act)
	p, ok := act.Params.(*gc.MoveParams)
	require.True(t, ok)
	assert.Equal(t, consts.Coord[consts.Tile]{X: 8, Y: 4}, p.Destination.Coord)
}

func TestPlanFollowAction_プレイヤーへ届かなければ燃料を払わず待つ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	for dy := consts.Tile(-1); dy <= 1; dy++ {
		for dx := consts.Tile(-1); dx <= 1; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			_, err = lifecycle.SpawnProp(world, "barrel", 5+dx, 5+dy)
			require.NoError(t, err)
		}
	}
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 9, Y: 5})
	require.NoError(t, err)
	solo := world.Components.SoloAI.Get(cube)
	solo.SubState = gc.AIStateDriving
	world.Components.Charge.Get(cube).Current = 100

	rp := newSoloPlanner(newTestRNG())
	act := rp.planFollowAction(world, cube, solo, world.Components.GridElement.Get(cube))

	require.NotNil(t, act)
	assert.Equal(t, []any{gc.BehaviorWait, consts.Heat(100)}, []any{act.BehaviorName, query.CubeFuelTotal(world, cube)})
}

func TestPlanFollowAction_展開したキューブが塞ぐと遠くても回り込む(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 6, Y: 7}, "ash")
	require.NoError(t, err)
	// x=7 の縦の壁に開いた穴を展開したキューブが塞ぐ。壁は上の端が近いので、上を回る道が最短になる
	for y := consts.Tile(4); y <= 12; y++ {
		if y == 7 {
			continue
		}
		_, err = lifecycle.SpawnProp(world, "barrel", 7, y)
		require.NoError(t, err)
	}
	deployed, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 7, Y: 7})
	require.NoError(t, err)
	world.Components.Deployed.Add(deployed, &gc.Deployed{})
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 8, Y: 7})
	require.NoError(t, err)
	solo := world.Components.SoloAI.Get(cube)
	solo.SubState = gc.AIStateDriving

	rp := newSoloPlanner(newTestRNG())
	act := rp.planFollowAction(world, cube, solo, world.Components.GridElement.Get(cube))

	require.NotNil(t, act)
	p, ok := act.Params.(*gc.MoveParams)
	require.True(t, ok, "待たずに動く")
	assert.Equal(t, consts.Coord[consts.Tile]{X: 8, Y: 6}, p.Destination.Coord)
}

func TestPlanFollowAction_地図を作った後に斜めの角が塞がれると燃料を払わず待つ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 9, Y: 9})
	require.NoError(t, err)
	solo := world.Components.SoloAI.Get(cube)
	solo.SubState = gc.AIStateDriving
	world.Components.Charge.Get(cube).Current = 100
	query.GetPlayerDistanceMap(world)
	// 一番近い隣は斜めの (8,8) だけで、その縦横の隣を塞ぐ
	for _, at := range []consts.Coord[consts.Tile]{{X: 8, Y: 9}, {X: 9, Y: 8}} {
		_, err = lifecycle.SpawnProp(world, "barrel", at.X, at.Y)
		require.NoError(t, err)
	}

	rp := newSoloPlanner(newTestRNG())
	act := rp.planFollowAction(world, cube, solo, world.Components.GridElement.Get(cube))

	require.NotNil(t, act)
	assert.Equal(t, []any{gc.BehaviorWait, consts.Heat(100)}, []any{act.BehaviorName, query.CubeFuelTotal(world, cube)})
}
