package aiinput

import (
	"math/rand/v2"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/geometry"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestRNG はテスト用の固定seed乱数生成器を新規に返す。
// *rand.Rand は並行安全でないため、共有せずテストごとに生成して並列実行時の競合を防ぐ。
func newTestRNG() *rand.Rand {
	return rand.New(rand.NewPCG(0, 0))
}

// activityParams はActivityから指定型のパラメータを取り出す。型が違えばテストを失敗させる
func activityParams[T gc.ActivityParams](t *testing.T, comp *gc.Activity) T {
	t.Helper()
	p, ok := comp.Params.(T)
	require.True(t, ok, "期待した Params 型ではない")
	return p
}

// setupTestAI はテスト用の敵AIエンティティを作成する
func setupTestAI(t *testing.T, world w.World, x, y int, solo *gc.SoloAI) ecs.Entity {
	t.Helper()
	entity := world.ECS.NewEntity()
	world.Components.Name.Add(entity, &gc.Name{Name: "テストAI"})
	world.Components.GridElement.Add(entity, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}})
	world.Components.SoloAI.Add(entity, solo)
	world.Components.FactionEnemy.Add(entity, &gc.FactionEnemy{})
	world.Components.TurnBased.Add(entity, &gc.TurnBased{
		AP:    gc.IntPool{Current: 200, Max: 200},
		Speed: 100,
	})
	return entity
}

func TestPlanAction_WaitingState(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Random,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateWaiting
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())

	// Waiting状態では待機を返す（視界外のプレイヤーでは遷移しない）
	// Plan()経由でテスト。状態遷移も含む
	behavior := rp.Plan(world, entity)
	assert.Equal(t, gc.BehaviorWait, behavior.BehaviorName)
}

func TestPlanAction_ChasingState_Adjacent(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Random,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateChasing
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 6, 5, solo)

	rp := newSoloPlanner(newTestRNG())

	behavior := rp.Plan(world, entity)
	assert.Equal(t, gc.BehaviorMelee, behavior.BehaviorName)
	attack := activityParams[*gc.MeleeParams](t, behavior)
	assert.NotZero(t, attack.Target)
}

func TestPlanAction_ChasingState_NotAdjacent(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Random,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateChasing
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 10, 10, solo)

	rp := newSoloPlanner(newTestRNG())

	behavior := rp.Plan(world, entity)
	assert.Equal(t, gc.BehaviorMove, behavior.BehaviorName)
	move := activityParams[*gc.MoveParams](t, behavior)
	assert.NotZero(t, move.Destination)
}

func TestPlanAction_FleeingState(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Random,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateFleeing
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 10, 10, solo)

	rp := newSoloPlanner(newTestRNG())

	behavior := rp.Plan(world, entity)
	name := behavior.BehaviorName
	assert.True(t, name == gc.BehaviorMove || name == gc.BehaviorWait,
		"逃亡時は移動か待機を返すべき: got %s", name)
}

func TestPlanAction_DrivingState(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Random,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())

	behavior := rp.Plan(world, entity)
	name := behavior.BehaviorName
	assert.True(t, name == gc.BehaviorMove || name == gc.BehaviorWait,
		"Driving状態は移動か待機を返すべき: got %s", name)
}

func TestPlanAction_UnknownState(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Random,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateSubState("UNKNOWN")
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())

	behavior := rp.Plan(world, entity)
	assert.Equal(t, gc.BehaviorWait, behavior.BehaviorName)
}

func TestPlanDrivingAction_Stationary(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Stationary,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())
	grid := world.Components.GridElement.Get(entity)

	behavior := rp.planDrivingAction(world, entity, solo, grid)
	assert.Equal(t, gc.BehaviorWait, behavior.BehaviorName)
}

func TestPlanDrivingAction_Wander(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Wander,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())
	grid := world.Components.GridElement.Get(entity)

	behavior := rp.planDrivingAction(world, entity, solo, grid)
	name := behavior.BehaviorName
	assert.True(t, name == gc.BehaviorMove || name == gc.BehaviorWait)
}

func TestPlanDrivingAction_WallHug(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.WallHug,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())
	grid := world.Components.GridElement.Get(entity)

	behavior := rp.planDrivingAction(world, entity, solo, grid)
	name := behavior.BehaviorName
	assert.True(t, name == gc.BehaviorMove || name == gc.BehaviorWait)
}

func TestPlanDrivingAction_Swarm(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Swarm,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())
	grid := world.Components.GridElement.Get(entity)

	behavior := rp.planDrivingAction(world, entity, solo, grid)
	name := behavior.BehaviorName
	assert.True(t, name == gc.BehaviorMove || name == gc.BehaviorWait)
}

func TestPlanDrivingAction_Territorial(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Territorial,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	solo.Origin.X = 20
	solo.Origin.Y = 20
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())
	grid := world.Components.GridElement.Get(entity)

	behavior := rp.planDrivingAction(world, entity, solo, grid)
	assert.Equal(t, gc.BehaviorMove, behavior.BehaviorName)
}

func TestPlanDrivingAction_Random(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Random,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())
	grid := world.Components.GridElement.Get(entity)

	behavior := rp.planDrivingAction(world, entity, solo, grid)
	name := behavior.BehaviorName
	assert.True(t, name == gc.BehaviorMove || name == gc.BehaviorWait)
}

func TestPlanDrivingAction_Patrol(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Patrol,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	solo.Origin.X = 20
	solo.Origin.Y = 20
	solo.PatrolDir.X = 1
	solo.PatrolDir.Y = 0
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())
	grid := world.Components.GridElement.Get(entity)

	behavior := rp.planDrivingAction(world, entity, solo, grid)
	assert.Equal(t, gc.BehaviorMove, behavior.BehaviorName)
	move := activityParams[*gc.MoveParams](t, behavior)
	assert.Equal(t, consts.Tile(21), move.Destination.X)
	assert.Equal(t, consts.Tile(20), move.Destination.Y)
}

func TestPlanPatrolAction_ReverseOnBlock(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	wall := world.ECS.NewEntity()
	world.Components.GridElement.Add(wall, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 21, Y: 20}})
	world.Components.Tile.Add(wall, &gc.Tile{})
	world.Components.Passage.Add(wall, &gc.Passage{})
	world.Components.Visibility.Add(wall, &gc.Visibility{})

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Patrol,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	solo.Origin.X = 20
	solo.Origin.Y = 20
	solo.PatrolDir.X = 1
	solo.PatrolDir.Y = 0
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())
	grid := world.Components.GridElement.Get(entity)

	behavior := rp.planPatrolAction(world, entity, solo, grid)
	assert.Equal(t, gc.BehaviorMove, behavior.BehaviorName)
	move := activityParams[*gc.MoveParams](t, behavior)
	assert.Equal(t, consts.Tile(19), move.Destination.X)
	assert.Equal(t, -1, int(solo.PatrolDir.X))
}

func TestPlanPatrolAction_BothBlocked(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	for _, x := range []int{19, 21} {
		wall := world.ECS.NewEntity()
		world.Components.GridElement.Add(wall, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: consts.Tile(x), Y: 20}})
		world.Components.Tile.Add(wall, &gc.Tile{})
		world.Components.Passage.Add(wall, &gc.Passage{})
		world.Components.Visibility.Add(wall, &gc.Visibility{})
	}

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Patrol,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	solo.Origin.X = 20
	solo.Origin.Y = 20
	solo.PatrolDir.X = 1
	solo.PatrolDir.Y = 0
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())
	grid := world.Components.GridElement.Get(entity)

	behavior := rp.planPatrolAction(world, entity, solo, grid)
	assert.Equal(t, gc.BehaviorWait, behavior.BehaviorName)
}

func TestPlanTerritorialAction_StaysInRange(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Territorial,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	solo.Origin.X = 20
	solo.Origin.Y = 20
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())

	for i := range 100 {
		grid := world.Components.GridElement.Get(entity)

		behavior := rp.planTerritorialAction(world, entity, solo, grid)
		if behavior.BehaviorName == gc.BehaviorMove {
			move := activityParams[*gc.MoveParams](t, behavior)
			grid.X = move.Destination.X
			grid.Y = move.Destination.Y
		}

		dx := grid.X - solo.Origin.X
		dy := grid.Y - solo.Origin.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		assert.LessOrEqual(t, dx, consts.TerritorialRadius, "iteration %d: X within range", i)
		assert.LessOrEqual(t, dy, consts.TerritorialRadius, "iteration %d: Y within range", i)
	}
}

func TestPlanTerritorialAction_AtBoundary(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Territorial,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	solo.Origin.X = 20
	solo.Origin.Y = 20
	entity := setupTestAI(t, world, 25, 25, solo)

	rp := newSoloPlanner(newTestRNG())
	grid := world.Components.GridElement.Get(entity)

	for i := range 50 {
		behavior := rp.planTerritorialAction(world, entity, solo, grid)
		if behavior.BehaviorName == gc.BehaviorMove {
			move := activityParams[*gc.MoveParams](t, behavior)
			dx := move.Destination.X - solo.Origin.X
			dy := move.Destination.Y - solo.Origin.Y
			if dx < 0 {
				dx = -dx
			}
			if dy < 0 {
				dy = -dy
			}
			assert.LessOrEqual(t, dx, consts.TerritorialRadius, "iter %d: destination X within range", i)
			assert.LessOrEqual(t, dy, consts.TerritorialRadius, "iter %d: destination Y within range", i)
		}
	}
}

func TestPlanTerritorialAction_縄張りの外では壁を回って縄張りへ戻る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Territorial,
		ViewDistance:  5,
	}
	solo.Origin = consts.Coord[consts.Tile]{X: 10, Y: 10}
	entity := setupTestAI(t, world, 22, 10, solo)
	si := query.GetSpatialIndex(world)
	si.Built, si.MapWidth, si.MapHeight = true, 30, 30
	si.Characters = map[gc.GridElement]ecs.Entity{}
	// 縄張りとの間を、南の端だけ開けた縦の壁で仕切る
	si.Blocked = map[gc.GridElement]bool{}
	for y := range consts.Tile(18) {
		si.Blocked[gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 18, Y: y}}] = true
	}

	rp := newSoloPlanner(newTestRNG())
	grid := world.Components.GridElement.Get(entity)
	arrived := false
	for range 40 {
		behavior := rp.planTerritorialAction(world, entity, solo, grid)
		require.Equal(t, gc.BehaviorMove, behavior.BehaviorName, "壁の前で止まらない: %v", grid.Coord)
		grid.Coord = activityParams[*gc.MoveParams](t, behavior).Destination.Coord
		require.False(t, si.IsBlocked(grid.Coord))
		if geometry.ChebyshevDistance(grid.Coord, solo.Origin) <= int(consts.TerritorialRadius) {
			arrived = true
			break
		}
	}
	assert.True(t, arrived, "壁を回って縄張りへ戻る")
}

func TestPlanTerritorialAction_通路をほかの敵が塞いでいても縄張りの敵のまま待つ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Territorial,
		ViewDistance:  5,
	}
	solo.Origin = consts.Coord[consts.Tile]{X: 10, Y: 10}
	entity := setupTestAI(t, world, 22, 10, solo)
	si := query.GetSpatialIndex(world)
	si.Built, si.MapWidth, si.MapHeight = true, 30, 30
	si.Blocked = map[gc.GridElement]bool{}
	// 1マスの通路だけを残して仕切り、その通路の入口にほかの敵を立たせる
	for y := range consts.Tile(30) {
		for x := consts.Tile(16); x <= 21; x++ {
			if y != 10 {
				si.Blocked[gc.GridElement{Coord: consts.Coord[consts.Tile]{X: x, Y: y}}] = true
			}
		}
	}
	other := world.ECS.NewEntity()
	si.Characters = map[gc.GridElement]ecs.Entity{{Coord: consts.Coord[consts.Tile]{X: 21, Y: 10}}: other}

	behavior := newSoloPlanner(newTestRNG()).planTerritorialAction(world, entity, solo, world.Components.GridElement.Get(entity))

	assert.Equal(t, gc.BehaviorWait, behavior.BehaviorName)
	assert.Equal(t, rawschema.Territorial, solo.Movement, "塞がれたのは一時のことなので縄張りの敵のまま")
}

func TestPlanTerritorialAction_遠くまで追った敵も縄張りへ向かう(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Territorial,
		ViewDistance:  5,
	}
	solo.Origin = consts.Coord[consts.Tile]{X: 10, Y: 10}
	entity := setupTestAI(t, world, 110, 10, solo)
	si := query.GetSpatialIndex(world)
	si.Built, si.MapWidth, si.MapHeight = true, 120, 120
	si.Blocked = map[gc.GridElement]bool{}
	si.Characters = map[gc.GridElement]ecs.Entity{}

	behavior := newSoloPlanner(newTestRNG()).planTerritorialAction(world, entity, solo, world.Components.GridElement.Get(entity))

	require.Equal(t, gc.BehaviorMove, behavior.BehaviorName)
	assert.Less(t, geometry.ChebyshevDistance(activityParams[*gc.MoveParams](t, behavior).Destination.Coord, solo.Origin), 100, "縄張りへ近づく")
	assert.Equal(t, rawschema.Territorial, solo.Movement)
}

func TestPlanTerritorialAction_閉じた扉の向こうの縄張りへは戻れずうろつく敵になる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Territorial,
		ViewDistance:  5,
	}
	solo.Origin = consts.Coord[consts.Tile]{X: 10, Y: 10}
	entity := setupTestAI(t, world, 19, 10, solo)
	_, err := lifecycle.SpawnDoor(world, consts.Coord[consts.Tile]{X: 18, Y: 10}, gc.DoorOrientationVertical)
	require.NoError(t, err)
	si := query.GetSpatialIndex(world)
	si.Built, si.MapWidth, si.MapHeight = true, 30, 30
	si.Characters = map[gc.GridElement]ecs.Entity{}
	// 縄張りとの間を壁で仕切り、扉のマスだけを閉じた扉にする
	si.Blocked = map[gc.GridElement]bool{}
	for y := range consts.Tile(30) {
		si.Blocked[gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 18, Y: y}}] = true
	}

	behavior := newSoloPlanner(newTestRNG()).planTerritorialAction(world, entity, solo, world.Components.GridElement.Get(entity))

	assert.Equal(t, gc.BehaviorWait, behavior.BehaviorName)
	assert.Equal(t, rawschema.Wander, solo.Movement, "敵は扉を開けないので、閉じた扉の前で立ち尽くさずうろつく敵になる")
}

func TestPlanTerritorialAction_遠くで壁に向かい探しきれず近づく一歩も無ければうろつく敵になる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Territorial,
		ViewDistance:  5,
	}
	solo.Origin = consts.Coord[consts.Tile]{X: 60, Y: 0}
	entity := setupTestAI(t, world, 60, 51, solo)
	si := query.GetSpatialIndex(world)
	si.Built, si.MapWidth, si.MapHeight = true, 120, 120
	si.Characters = map[gc.GridElement]ecs.Entity{}
	// 西の端だけ開けた東西の長い壁で、縄張りとの間を仕切る。回り道は長く、探すマスの上限を超える
	si.Blocked = map[gc.GridElement]bool{}
	for x := consts.Tile(1); x < 120; x++ {
		si.Blocked[gc.GridElement{Coord: consts.Coord[consts.Tile]{X: x, Y: 50}}] = true
	}

	behavior := newSoloPlanner(newTestRNG()).planTerritorialAction(world, entity, solo, world.Components.GridElement.Get(entity))

	assert.Equal(t, gc.BehaviorWait, behavior.BehaviorName)
	assert.Equal(t, rawschema.Wander, solo.Movement, "壁の前で待ち続けて毎手番探し直さない")
}

func TestCloserStep(t *testing.T) {
	t.Parallel()
	from := consts.Coord[consts.Tile]{X: 50, Y: 50}
	origin := consts.Coord[consts.Tile]{X: 90, Y: 10}
	tests := []struct {
		name    string
		blocked []consts.Coord[consts.Tile]
		want    territoryStep
		wantAt  consts.Coord[consts.Tile]
	}{
		{"真っすぐ近づく北東へ進む", nil, territoryMove, consts.Coord[consts.Tile]{X: 51, Y: 49}},
		{"北東が壁なら縦か横へ滑る", []consts.Coord[consts.Tile]{{X: 51, Y: 49}}, territoryMove, consts.Coord[consts.Tile]{X: 50, Y: 49}},
		{"北と東が壁で北東の角を抜けられなければ道を失う", []consts.Coord[consts.Tile]{{X: 50, Y: 49}, {X: 51, Y: 50}}, territoryLost, consts.Coord[consts.Tile]{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			entity := setupTestAI(t, world, int(from.X), int(from.Y), &gc.SoloAI{Movement: rawschema.Territorial})
			si := query.GetSpatialIndex(world)
			si.Built, si.MapWidth, si.MapHeight = true, 120, 120
			si.Characters = map[gc.GridElement]ecs.Entity{}
			si.Blocked = map[gc.GridElement]bool{}
			for _, c := range tt.blocked {
				si.Blocked[gc.GridElement{Coord: c}] = true
			}

			at, got := closerStep(world, si, entity, from, origin)

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantAt, at)
		})
	}
}

func TestCloserStep_横に遠い位置で東と北東が壁ならもう1つ距離の縮む南東へ進む(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	from := consts.Coord[consts.Tile]{X: 50, Y: 50}
	entity := setupTestAI(t, world, int(from.X), int(from.Y), &gc.SoloAI{Movement: rawschema.Territorial})
	si := query.GetSpatialIndex(world)
	si.Built, si.MapWidth, si.MapHeight = true, 120, 120
	si.Characters = map[gc.GridElement]ecs.Entity{}
	si.Blocked = map[gc.GridElement]bool{{Coord: consts.Coord[consts.Tile]{X: 51, Y: 50}}: true, {Coord: consts.Coord[consts.Tile]{X: 51, Y: 49}}: true}

	at, got := closerStep(world, si, entity, from, consts.Coord[consts.Tile]{X: 90, Y: 40})

	assert.Equal(t, territoryMove, got)
	assert.Equal(t, consts.Coord[consts.Tile]{X: 51, Y: 51}, at, "横の差が大きい時は、縦の差が増える南東でもチェビシェフ距離が縮む")
}

func TestCloserStep_近づくマスをほかのキャラクターが塞いでいるだけなら待つ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	from := consts.Coord[consts.Tile]{X: 50, Y: 50}
	entity := setupTestAI(t, world, int(from.X), int(from.Y), &gc.SoloAI{Movement: rawschema.Territorial})
	si := query.GetSpatialIndex(world)
	si.Built, si.MapWidth, si.MapHeight = true, 120, 120
	si.Blocked = map[gc.GridElement]bool{}
	other := world.ECS.NewEntity()
	si.Characters = map[gc.GridElement]ecs.Entity{}
	// 真北の中心へ近づく北西、北、北東の3マスをほかの敵が塞ぐ
	for _, x := range []consts.Tile{49, 50, 51} {
		si.Characters[gc.GridElement{Coord: consts.Coord[consts.Tile]{X: x, Y: 49}}] = other
	}

	_, got := closerStep(world, si, entity, from, consts.Coord[consts.Tile]{X: 50, Y: 10})

	assert.Equal(t, territoryWait, got)
}

func TestCloserStep_中心の真南で北の3マスが壁なら道を失う(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	from := consts.Coord[consts.Tile]{X: 50, Y: 50}
	entity := setupTestAI(t, world, int(from.X), int(from.Y), &gc.SoloAI{Movement: rawschema.Territorial})
	si := query.GetSpatialIndex(world)
	si.Built, si.MapWidth, si.MapHeight = true, 120, 120
	si.Characters = map[gc.GridElement]ecs.Entity{}
	si.Blocked = map[gc.GridElement]bool{}
	for _, x := range []consts.Tile{49, 50, 51} {
		si.Blocked[gc.GridElement{Coord: consts.Coord[consts.Tile]{X: x, Y: 49}}] = true
	}

	_, got := closerStep(world, si, entity, from, consts.Coord[consts.Tile]{X: 50, Y: 10})

	assert.Equal(t, territoryLost, got, "縦か横に並んだ位置では、横へずれる一歩は中心から離れるので選ばない")
}

func TestCloserStep_近づくマスが地図の外なら道を失う(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	from := consts.Coord[consts.Tile]{X: 5, Y: 0}
	entity := setupTestAI(t, world, int(from.X), int(from.Y), &gc.SoloAI{Movement: rawschema.Territorial})
	si := query.GetSpatialIndex(world)
	si.Built, si.MapWidth, si.MapHeight = true, 10, 10
	si.Characters = map[gc.GridElement]ecs.Entity{}
	si.Blocked = map[gc.GridElement]bool{}

	_, got := closerStep(world, si, entity, from, consts.Coord[consts.Tile]{X: 5, Y: -20})

	assert.Equal(t, territoryLost, got, "地図の外を塞がりに数えて待ち続けない")
}

func TestPlanTerritorialAction_縄張りへ戻る道が無ければうろつく敵になる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Territorial,
		ViewDistance:  5,
	}
	solo.Origin = consts.Coord[consts.Tile]{X: 10, Y: 10}
	entity := setupTestAI(t, world, 22, 10, solo)
	si := query.GetSpatialIndex(world)
	si.Built, si.MapWidth, si.MapHeight = true, 30, 30
	si.Characters = map[gc.GridElement]ecs.Entity{}
	si.Blocked = map[gc.GridElement]bool{}
	for y := range consts.Tile(30) {
		si.Blocked[gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 18, Y: y}}] = true
	}

	behavior := newSoloPlanner(newTestRNG()).planTerritorialAction(world, entity, solo, world.Components.GridElement.Get(entity))

	assert.Equal(t, gc.BehaviorWait, behavior.BehaviorName)
	assert.Equal(t, rawschema.Wander, solo.Movement, "毎手番探し直さない")
}

func TestPlanWanderAction(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	rp := newSoloPlanner(newTestRNG())

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Wander,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 20, 20, solo)
	grid := world.Components.GridElement.Get(entity)

	gotMove := false
	gotWait := false
	for range 50 {
		behavior := rp.planWanderAction(world, entity, grid)
		switch behavior.BehaviorName { //nolint:exhaustive // テストはMove/Waitの発生のみ検証するため全caseは扱わない
		case gc.BehaviorMove:
			gotMove = true
		case gc.BehaviorWait:
			gotWait = true
		}
		if gotMove && gotWait {
			break
		}
	}
	assert.True(t, gotMove, "Wanderは移動を返すことがあるべき")
	assert.True(t, gotWait, "Wanderは待機を返すことがあるべき")
}

func TestPlanWallHugAction(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	for x := 19; x <= 21; x++ {
		wall := world.ECS.NewEntity()
		world.Components.GridElement.Add(wall, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: consts.Tile(x), Y: 19}})
		world.Components.Tile.Add(wall, &gc.Tile{})
		world.Components.Passage.Add(wall, &gc.Passage{})
		world.Components.Visibility.Add(wall, &gc.Visibility{})
	}

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.WallHug,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())
	grid := world.Components.GridElement.Get(entity)

	moved := false
	for range 50 {
		behavior := rp.planWallHugAction(world, entity, grid)
		if behavior.BehaviorName == gc.BehaviorMove {
			moved = true
			break
		}
	}
	assert.True(t, moved, "WallHugは移動を返すことがあるべき")
}

func TestPlanSwarmAction_NoAllies(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Swarm,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())
	grid := world.Components.GridElement.Get(entity)

	behavior := rp.planSwarmAction(world, entity, grid)
	name := behavior.BehaviorName
	assert.True(t, name == gc.BehaviorMove || name == gc.BehaviorWait,
		"仲間がいない場合は移動か待機を返すべき: got %s", name)
}

func TestPlanSwarmAction_WithAlly(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Swarm,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 20, 20, solo)

	allyAI := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Swarm,
		ViewDistance:  5,
	}
	ally := world.ECS.NewEntity()
	world.Components.GridElement.Add(ally, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 25, Y: 25}})
	world.Components.SoloAI.Add(ally, allyAI)

	rp := newSoloPlanner(newTestRNG())
	grid := world.Components.GridElement.Get(entity)

	moved := false
	for range 50 {
		behavior := rp.planSwarmAction(world, entity, grid)
		if behavior.BehaviorName == gc.BehaviorMove {
			move := activityParams[*gc.MoveParams](t, behavior)
			if move.Destination.X > grid.X || move.Destination.Y > grid.Y {
				moved = true
				break
			}
		}
	}
	assert.True(t, moved, "仲間がいる場合は接近方向に移動するべき")
}

func TestCalculateMoveCandidates(t *testing.T) {
	t.Parallel()

	t.Run("斜め方向", func(t *testing.T) {
		t.Parallel()
		candidates := calculateMoveCandidates(consts.Coord[consts.Tile]{X: 3, Y: 2})
		require.NotEmpty(t, candidates)
		assert.Equal(t, 1, int(candidates[0].X))
		assert.Equal(t, 1, int(candidates[0].Y))
	})

	t.Run("水平方向のみ", func(t *testing.T) {
		t.Parallel()
		candidates := calculateMoveCandidates(consts.Coord[consts.Tile]{X: -5, Y: 0})
		require.NotEmpty(t, candidates)
		assert.Equal(t, -1, int(candidates[0].X))
		assert.Equal(t, 0, int(candidates[0].Y))
	})

	t.Run("垂直方向のみ", func(t *testing.T) {
		t.Parallel()
		candidates := calculateMoveCandidates(consts.Coord[consts.Tile]{X: 0, Y: 4})
		require.NotEmpty(t, candidates)
		assert.Equal(t, 0, int(candidates[0].X))
		assert.Equal(t, 1, int(candidates[0].Y))
	})

	t.Run("差分なし", func(t *testing.T) {
		t.Parallel()
		candidates := calculateMoveCandidates(consts.Coord[consts.Tile]{X: 0, Y: 0})
		assert.Empty(t, candidates)
	})
}

func TestIsAdjacent(t *testing.T) {
	t.Parallel()

	assert.True(t, isAdjacent(
		&gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 5, Y: 5}},
		&gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 6, Y: 5}},
	))
	assert.True(t, isAdjacent(
		&gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 5, Y: 5}},
		&gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 6, Y: 6}},
	))
	assert.False(t, isAdjacent(
		&gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 5, Y: 5}},
		&gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 5, Y: 5}},
	))
	assert.False(t, isAdjacent(
		&gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 5, Y: 5}},
		&gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 7, Y: 5}},
	))
}

func TestPlanRandomMoveAction(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Random,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateDriving
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 20, 20, solo)

	rp := newSoloPlanner(newTestRNG())
	grid := world.Components.GridElement.Get(entity)

	gotMove := false
	gotWait := false
	for range 50 {
		behavior := rp.planRandomMoveAction(world, entity, grid)
		switch behavior.BehaviorName { //nolint:exhaustive // テストはMove/Waitの発生のみ検証するため全caseは扱わない
		case gc.BehaviorMove:
			gotMove = true
		case gc.BehaviorWait:
			gotWait = true
		}
		if gotMove && gotWait {
			break
		}
	}
	assert.True(t, gotMove, "ランダム移動は移動を返すことがあるべき")
	assert.True(t, gotWait, "ランダム移動は待機を返すことがあるべき")
}

func TestFindNearestHostile_プレイヤーのみ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Random,
		ViewDistance:  5,
	}
	entity := setupTestAI(t, world, 6, 5, solo)

	rp := newSoloPlanner(newTestRNG())
	target := rp.findNearestHostile(world, entity)
	require.NotNil(t, target, "プレイヤーが見つかるべき")
	assert.True(t, world.Components.Player.Has(*target))
}

func TestFindNearestHostile_プレイヤーが最寄り(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 6, Y: 5}, "ash")
	require.NoError(t, err)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Random,
		ViewDistance:  5,
	}
	entity := setupTestAI(t, world, 5, 5, solo)

	rp := newSoloPlanner(newTestRNG())
	target := rp.findNearestHostile(world, entity)
	require.NotNil(t, target, "プレイヤーが見つかるべき")
	assert.Equal(t, player, *target, "最寄りのプレイヤーが選ばれるべき")
}

func TestFindNearestHostile_敵対対象がいない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Random,
		ViewDistance:  5,
	}
	entity := setupTestAI(t, world, 5, 5, solo)

	rp := newSoloPlanner(newTestRNG())
	target := rp.findNearestHostile(world, entity)
	assert.Nil(t, target)
}

func TestPlanAction_ChasingState_プレイヤーに隣接で攻撃(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 6, Y: 5}, "ash")
	require.NoError(t, err)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Random,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateChasing
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 5, 5, solo)

	rp := newSoloPlanner(newTestRNG())
	behavior := rp.Plan(world, entity)
	assert.Equal(t, gc.BehaviorMelee, behavior.BehaviorName, "隣接するプレイヤーを攻撃すべき")
	attack := activityParams[*gc.MeleeParams](t, behavior)
	assert.NotZero(t, attack.Target)
}

func TestPlanAction_ChasingState_プレイヤーに接近(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 8, Y: 5}, "ash")
	require.NoError(t, err)

	solo := &gc.SoloAI{
		CombatDefault: rawschema.Attack,
		CombatCurrent: rawschema.Attack,
		Movement:      rawschema.Random,
		ViewDistance:  5,
	}
	solo.SubState = gc.AIStateChasing
	solo.StartSubStateTurn = 1
	solo.DurationSubStateTurns = 100
	entity := setupTestAI(t, world, 5, 5, solo)

	rp := newSoloPlanner(newTestRNG())
	behavior := rp.Plan(world, entity)
	assert.Equal(t, gc.BehaviorMove, behavior.BehaviorName, "離れたプレイヤーに向かって移動すべき")
	move := activityParams[*gc.MoveParams](t, behavior)
	assert.Greater(t, int(move.Destination.X), 5, "プレイヤー方向に移動すべき")
}
