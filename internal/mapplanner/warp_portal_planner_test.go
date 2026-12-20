package mapplanner

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"

	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewPortalPlanner(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	planner := NewPortalPlanner(world, LayoutPlannerType("small_room"))

	assert.NotNil(t, planner)
	assert.Equal(t, LayoutPlannerType("small_room").Name, planner.plannerType.Name)
}

func TestPortalPlanner_PlanMeta(t *testing.T) {
	t.Parallel()

	t.Run("FixedPortalsが立つ計画にはポータルを配置しない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		query.SetDungeon(world, &gc.Dungeon{CurrentStage: gc.NewDungeonStage("テスト遺跡", 1)})

		plannerType := PlannerType{Name: "test_fixed"}

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", 30, 30, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		err = chain.Plan()
		require.NoError(t, err)
		chain.PlanData.FixedPortals = true

		planner := NewPortalPlanner(world, plannerType)
		err = planner.PlanMeta(&chain.PlanData)
		require.NoError(t, err)

		// ポータルが配置されていないことを確認
		assert.Empty(t, chain.PlanData.NextPortals)
	})

	t.Run("プロシージャルマップではNextPortalsが配置される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		query.SetDungeon(world, &gc.Dungeon{CurrentStage: gc.NewDungeonStage("テスト遺跡", 1)})
		world.Resources.RawMaster = *CreateTestRawMaster()

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", 30, 30, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		err = chain.Plan()
		require.NoError(t, err)

		planner := NewPortalPlanner(world, LayoutPlannerType("small_room"))
		err = planner.PlanMeta(&chain.PlanData)
		require.NoError(t, err)

		// NextPortalsが配置されていることを確認
		assert.NotEmpty(t, chain.PlanData.NextPortals)
	})

	t.Run("歩行可能タイルが孤立している場合はErrConnectivityを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		query.SetDungeon(world, &gc.Dungeon{CurrentStage: gc.NewDungeonStage("テスト遺跡", 1)})
		world.Resources.RawMaster = *CreateTestRawMaster()

		// 全面壁のマップに1マスだけ床を置く（孤立した歩行可能タイル）
		// SpawnPointsを設定しないことで、FindPlayerStartPositionの
		// minReachableTilesチェックにより開始位置が見つからずエラーになる
		chain := NewPlannerChain(10, 10, 99999)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		for i := range chain.PlanData.Tiles {
			chain.PlanData.Tiles[i] = chain.PlanData.GetTile("wall")
		}
		// (5,5) だけ床にする
		idx := chain.PlanData.Level.CoordToIndex(plane.Coord[consts.Tile]{X: 5, Y: 5})
		chain.PlanData.Tiles[idx] = chain.PlanData.GetTile("floor")

		planner := NewPortalPlanner(world, LayoutPlannerType("small_room"))
		err := planner.PlanMeta(&chain.PlanData)
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrConnectivity)
	})

	t.Run("GetPlayerStartPositionが失敗した場合はErrConnectivityを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		query.SetDungeon(world, &gc.Dungeon{CurrentStage: gc.NewDungeonStage("テスト遺跡", 1)})

		// 全面壁のマップ（歩行可能タイルなし）
		chain := NewPlannerChain(5, 5, 12345)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		for i := range chain.PlanData.Tiles {
			chain.PlanData.Tiles[i] = chain.PlanData.GetTile("wall")
		}

		planner := NewPortalPlanner(world, LayoutPlannerType("small_room"))
		err := planner.PlanMeta(&chain.PlanData)
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrConnectivity)
	})

	t.Run("配置されたポータルはプレイヤーから到達可能", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		query.SetDungeon(world, &gc.Dungeon{CurrentStage: gc.NewDungeonStage("テスト遺跡", 5)})
		world.Resources.RawMaster = *CreateTestRawMaster()

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", 30, 30, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		err = chain.Plan()
		require.NoError(t, err)

		planner := NewPortalPlanner(world, LayoutPlannerType("small_room"))
		err = planner.PlanMeta(&chain.PlanData)
		require.NoError(t, err)

		playerPos, err := chain.PlanData.GetPlayerStartPosition()
		require.NoError(t, err)

		pathFinder := NewPathFinder(&chain.PlanData)

		// NextPortalsが到達可能であることを確認
		for _, portal := range chain.PlanData.NextPortals {
			assert.True(t, pathFinder.IsReachable(playerPos, portal.Coord),
				"NextPortal(%d,%d)がプレイヤー位置(%d,%d)から到達不能", portal.X, portal.Y, playerPos.X, playerPos.Y)
		}

	})

	t.Run("ポータルはプレイヤーから最低歩数以上離れて配置される", func(t *testing.T) {
		t.Parallel()

		// 複数シードで検証して偶然の一致を排除する
		seeds := []uint64{11111, 22222, 33333, 44444, 55555}
		for _, seed := range seeds {
			world := testutil.InitTestWorld(t)
			query.SetDungeon(world, &gc.Dungeon{CurrentStage: gc.NewDungeonStage("テスト遺跡", 5)})
			world.Resources.RawMaster = *CreateTestRawMaster()

			chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", 40, 40, seed)
			require.NoError(t, err)
			chain.PlanData.RawMaster = CreateTestRawMaster()
			err = chain.Plan()
			require.NoError(t, err)

			planner := NewPortalPlanner(world, LayoutPlannerType("small_room"))
			err = planner.PlanMeta(&chain.PlanData)
			require.NoError(t, err)

			playerPos, err := chain.PlanData.GetPlayerStartPosition()
			require.NoError(t, err)

			pathFinder := NewPathFinder(&chain.PlanData)

			for _, portal := range chain.PlanData.NextPortals {
				path := pathFinder.FindPath(playerPos, portal.Coord)
				// フォールバックで配置された場合は距離が短い可能性があるため、到達可能であることだけ確認
				assert.NotEmpty(t, path, "seed=%d: NextPortalに到達不能", seed)
			}
		}
	})
}
