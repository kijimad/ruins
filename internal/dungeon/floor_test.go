package dungeon

import (
	"testing"

	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/kijimaD/ruins/internal/world/stage"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// addStageEntity は指定ステージに束縛されたエンティティを1つ作る
func addStageEntity(t *testing.T, world w.World, key gc.StageKey) ecs.Entity {
	t.Helper()
	e := world.ECS.NewEntity()
	world.Components.StageBound.Add(e, &gc.StageBound{Key: key})
	return e
}

// hasPortalPrev は world に上り階段プロップが存在するかを返す。
// 本番の findPortal と違い ActiveFilter を使わず退避中ステージも含めて全ステージを見る。
// 「生成されたどの階にも上り階段があるか」を確かめるテスト専用の意図
func hasPortalPrev(world w.World) bool {
	found := false
	q := ecs.NewFilter1[gc.Interactable](world.ECS).Query()
	for q.Next() {
		if slices.Contains(world.Components.Interactable.Get(q.Entity()).Interactions, gc.InteractionPortalPrev) {
			found = true
		}
	}
	return found
}

// TestRoundTrip_実生成で往復し現物が復元される は実際のマップ生成を通して往復を検証する。
// 降りると現階が退避され現物が残り、上ると同じ現物が復元される。共存方式の実挙動。
func TestRoundTrip_実生成で往復し現物が復元される(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)

	d := query.GetDungeon(world)
	def, ok := GetStageDefinition(world.Resources.RawMaster, DebugID)
	require.True(t, ok)
	dungeonDef, ok := def.(*DungeonDefinition)
	require.True(t, ok)

	// floor1 を実生成する。UI は使わない
	key1 := gc.NewDungeonStage(DebugID, 1)
	pos1, _, err := spawnFloor(world, dungeonDef, key1, *query.GetDungeonVisit(world))
	require.NoError(t, err)
	require.NoError(t, lifecycle.MovePlayerToPosition(world, pos1))
	d.CurrentStage = key1

	floor1 := stage.BoundEntities(world, key1)
	require.NotEmpty(t, floor1, "floor1 が生成されている")
	assert.True(t, hasPortalPrev(world), "floor1 にも上り階段(ダンジョン脱出口)がある")

	require.NoError(t, Descend(world))
	require.Equal(t, 2, query.GetDungeon(world).CurrentStage.Depth)
	require.Equal(t, gc.NewDungeonStage(DebugID, 2), d.CurrentStage)

	// floor1 の現物が残り、すべて退避されている
	assert.Len(t, stage.BoundEntities(world, key1), len(floor1), "floor1 の現物が残る")
	for _, e := range stage.BoundEntities(world, key1) {
		assert.True(t, world.Components.Suspended.Has(e), "floor1 は退避されている")
	}
	require.NotEmpty(t, stage.BoundEntities(world, gc.NewDungeonStage(DebugID, 2)), "floor2 が生成されている")
	assert.True(t, hasPortalPrev(world), "floor2 に上り階段がある")

	handled, aerr := Ascend(world)
	require.NoError(t, aerr)
	require.True(t, handled, "上り階段の結線をたどって上れる")
	require.Equal(t, 1, query.GetDungeon(world).CurrentStage.Depth)
	require.Equal(t, key1, d.CurrentStage)
	assert.Len(t, stage.BoundEntities(world, key1), len(floor1), "上って戻っても floor1 は同じ現物")
	for _, e := range stage.BoundEntities(world, key1) {
		assert.False(t, world.Components.Suspended.Has(e), "floor1 は再稼働されている")
	}
}

// TestEnter_遺跡へ入り上り階段が入口へ結線される は、オーバーワールドから遺跡へ入ると
// 帯が退避され遺跡1階が生成され、遺跡の上り階段が入った入口座標へ結線されること、そして
// その上り階段でオーバーワールドの入口へ正確に戻れることを実生成で検証する。
func TestEnter_遺跡へ入り上り階段が入口へ結線される(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	entrancePos := plane.Coord[consts.Tile]{X: 4, Y: 4}
	player, err := lifecycle.SpawnPlayer(world, entrancePos, "ash")
	require.NoError(t, err)

	d := query.GetDungeon(world)
	d.CurrentStage = gc.NewOverworldStage()
	// オーバーワールド帯の現物相当。遺跡に入っている間 退避されるべき
	band := addStageEntity(t, world, gc.NewOverworldStage())

	defName := DebugID
	// Enter はプランナーを固定せず、遺跡の定義のプールから選んで作る
	require.NoError(t, Enter(world, defName))

	// 遺跡1階が現ステージ、オーバーワールドは退避
	dungeonKey := gc.NewDungeonStage(defName, 1)
	assert.Equal(t, dungeonKey, d.CurrentStage, "現ステージは遺跡1階")
	assert.Equal(t, 1, query.GetDungeon(world).CurrentStage.Depth)
	assert.True(t, world.Components.Suspended.Has(band), "オーバーワールド帯は退避される")
	assert.NotEmpty(t, stage.BoundEntities(world, dungeonKey), "遺跡1階が生成されている")

	// 遺跡の上り階段が入口(オーバーワールド, entrancePos)へ結線されている
	upStair, _, ok := findPortal(world, gc.InteractionPortalPrev)
	require.True(t, ok, "遺跡に上り階段がある")
	require.True(t, world.Components.PortalConnection.Has(upStair), "上り階段は結線を持つ")
	conn := world.Components.PortalConnection.Get(upStair)
	assert.Equal(t, gc.NewOverworldStage(), conn.Stage, "上り階段はオーバーワールドへ結線される")
	assert.Equal(t, entrancePos, conn.Coord, "入った入口座標へ結線される")

	// 上り階段で exit → オーバーワールドへ戻り、入口へ配置される
	handled, aerr := Ascend(world)
	require.NoError(t, aerr)
	require.True(t, handled, "上り階段の結線で地上へ戻れる")
	assert.Equal(t, gc.NewOverworldStage(), d.CurrentStage, "地上へ戻る")
	assert.Equal(t, 0, query.GetDungeon(world).CurrentStage.Depth, "地上の深度は0")
	assert.False(t, world.Components.Suspended.Has(band), "オーバーワールド帯が再稼働する")
	assert.Equal(t, entrancePos, world.Components.GridElement.Get(player).Coord, "入った入口へ戻る")
}

// TestEnter_入口の北進深度が危険度に反映される は、深い北で入った遺跡ほど危険度が上がる結合を固定する。
// 単体では見えない「入口座標→深度→訪れの危険度」の伝播を、深度版が日数版を上回る北位置で確かめる。
func TestEnter_入口の北進深度が危険度に反映される(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	d := query.GetDungeon(world)
	d.CurrentStage = gc.NewOverworldStage()

	// 起点チャンク行は10。入口タイル Y=10 はチャンク行1で、北ほど行番号が小さいので起点より9北。
	// 深度9の DangerLevelForDepth=4 が日数版 DangerLevelForDay(1)=1 を上回る
	sb := query.EnsureSeamlessBand(world)
	sb.Active = true
	sb.ChunkH = 10
	sb.Rows = 20
	sb.DepthOriginY = 10

	entrancePos := plane.Coord[consts.Tile]{X: 4, Y: 10}
	_, err := lifecycle.SpawnPlayer(world, entrancePos, "ash")
	require.NoError(t, err)

	dayDanger := query.DangerLevelAt(world)
	depthDanger := consts.DangerLevelForDepth(9)
	require.Greater(t, depthDanger, dayDanger, "深度が日数を上回る前提を確かめる")

	require.NoError(t, Enter(world, DebugID))

	assert.Equal(t, depthDanger, query.GetDungeonVisit(world).Danger, "入口の深度で危険度が引き直される")
}

// TestDescend_現階を退避し訪問済み階を再稼働する は共存方式の下りを検証する。
// 訪問済みの階へ降りると、現階は破棄されず退避され、行き先は再生成でなく再稼働される。
// これが「行き来しても保持」の実挙動。実生成を通らない resume 経路で orchestration を確かめる。
func TestDescend_現階を退避し訪問済み階を再稼働する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// 現在は1階。定義名は現ステージのキーが持つ
	d := query.GetDungeon(world)
	d.CurrentStage = gc.NewDungeonStage(DebugID, 1)
	floor1 := addStageEntity(t, world, gc.NewDungeonStage(DebugID, 1))

	// 2階は訪問済みとして退避中に置く。降りると再稼働されるべき
	floor2 := addStageEntity(t, world, gc.NewDungeonStage(DebugID, 2))
	world.Components.Suspended.Add(floor2, &gc.Suspended{})

	// 実フロア相当。2階には上り階段があり、再訪でプレイヤーはそこへ配置される
	upStair := world.ECS.NewEntity()
	world.Components.GridElement.Add(upStair, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	world.Components.Interactable.Add(upStair, &gc.Interactable{
		Interactions: []gc.InteractionKind{gc.InteractionPortalPrev},
	})
	world.Components.StageBound.Add(upStair, &gc.StageBound{Key: gc.NewDungeonStage(DebugID, 2)})
	world.Components.Suspended.Add(upStair, &gc.Suspended{})

	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)

	require.NoError(t, Descend(world))

	// 現階は退避され現物が残る。行き先は再稼働される
	assert.True(t, world.Components.Suspended.Has(floor1), "降りた1階は退避される")
	assert.True(t, world.ECS.Alive(floor1), "1階のエンティティは破棄されず現物が残る")
	assert.False(t, world.Components.Suspended.Has(floor2), "再訪する2階は再稼働される")
	assert.Equal(t, plane.Coord[consts.Tile]{X: 5, Y: 5}, world.Components.GridElement.Get(player).Coord, "再訪でプレイヤーは2階の上り階段へ")

	// 深度と現ステージが更新される
	assert.Equal(t, 2, query.GetDungeon(world).CurrentStage.Depth)
	assert.Equal(t, gc.NewDungeonStage(DebugID, 2), query.GetDungeon(world).CurrentStage)
}

// TestAscend_上り先の下り階段へ戻る は上りで訪問済み階を再稼働し、
// プレイヤーを元々降りてきた下り階段へ戻すことを検証する。
func TestAscend_上り先の下り階段へ戻る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// 現在は2階
	d := query.GetDungeon(world)
	d.CurrentStage = gc.NewDungeonStage(DebugID, 2)
	floor2 := addStageEntity(t, world, gc.NewDungeonStage(DebugID, 2))

	// 戻り先。1階の下り階段の位置
	stairsPos := plane.Coord[consts.Tile]{X: 7, Y: 8}

	// 2階の上り階段。生成時に結線された戻り先(1階・下り階段位置)を持つ
	upStair := world.ECS.NewEntity()
	world.Components.GridElement.Add(upStair, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 3}})
	world.Components.Interactable.Add(upStair, &gc.Interactable{
		Interactions: []gc.InteractionKind{gc.InteractionPortalPrev},
	})
	world.Components.StageBound.Add(upStair, &gc.StageBound{Key: gc.NewDungeonStage(DebugID, 2)})
	world.Components.PortalConnection.Add(upStair, &gc.PortalConnection{Stage: gc.NewDungeonStage(DebugID, 1), Coord: stairsPos})

	// 1階は訪問済みで退避中。再稼働されることを見る
	floor1 := addStageEntity(t, world, gc.NewDungeonStage(DebugID, 1))
	world.Components.Suspended.Add(floor1, &gc.Suspended{})

	// プレイヤーは2階の適当な位置にいる
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)

	handled, aerr := Ascend(world)
	require.NoError(t, aerr)
	require.True(t, handled, "結線をたどって上れる")

	// 2階退避、1階再稼働、深度1、プレイヤーは結線の戻り先へ
	assert.True(t, world.Components.Suspended.Has(floor2), "上った2階は退避される")
	assert.False(t, world.Components.Suspended.Has(floor1), "1階は再稼働される")
	assert.Equal(t, 1, query.GetDungeon(world).CurrentStage.Depth)
	assert.Equal(t, stairsPos, world.Components.GridElement.Get(player).Coord, "プレイヤーは結線した戻り先へ戻る")
}

func TestRebuild_選んだプランナーで作り直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 4, Y: 4}, "ash")
	require.NoError(t, err)
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	ruinKey := gc.NewDungeonStage(DebugID, 1)

	require.NoError(t, Rebuild(world, DebugID, mapplanner.LayoutPlannerType("big_room")))
	assert.Equal(t, ruinKey, query.GetDungeon(world).CurrentStage)
	assert.Equal(t, rawschema.LayoutId("big_room"), query.GetDungeonVisit(world).Planner, "指定した大部屋プランナーが固定される")

	require.NoError(t, Rebuild(world, DebugID, mapplanner.LayoutPlannerType("small_room")))
	assert.Equal(t, ruinKey, query.GetDungeon(world).CurrentStage)
	assert.Equal(t, rawschema.LayoutId("small_room"), query.GetDungeonVisit(world).Planner, "小部屋プランナーに切り替わる")
	assert.Equal(t, 1, query.GetDungeon(world).CurrentStage.Depth)
}

func TestRebuild_2階から作り直すと出口が地上の入口を指す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	entrancePos := plane.Coord[consts.Tile]{X: 4, Y: 4}
	player, err := lifecycle.SpawnPlayer(world, entrancePos, "ash")
	require.NoError(t, err)
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	require.NoError(t, Enter(world, DebugID))
	require.NoError(t, Descend(world))
	oldFloors := stage.BoundEntitiesNamed(world, DebugID)
	require.NotEmpty(t, oldFloors)
	// 日数から引き直すと変わる値にしておく
	const danger = 42
	query.GetDungeonVisit(world).Danger = danger

	require.NoError(t, Rebuild(world, DebugID, mapplanner.LayoutPlannerType("big_room")))

	assert.Equal(t, gc.DungeonVisit{Danger: danger, Planner: "big_room"}, *query.GetDungeonVisit(world), "危険度を保ち、プランナーだけを替える")

	for _, e := range oldFloors {
		assert.False(t, world.ECS.Alive(e), "退避中の1階も今いた2階も消える")
	}

	assert.Equal(t, gc.NewDungeonStage(DebugID, 1), query.GetDungeon(world).CurrentStage)
	upStair, _, ok := findPortal(world, gc.InteractionPortalPrev)
	require.True(t, ok)
	require.True(t, world.Components.PortalConnection.Has(upStair))
	assert.Equal(t, gc.PortalConnection{Stage: gc.NewOverworldStage(), Coord: entrancePos}, *world.Components.PortalConnection.Get(upStair))

	handled, err := Ascend(world)
	require.NoError(t, err)
	require.True(t, handled)
	assert.Equal(t, gc.NewOverworldStage(), query.GetDungeon(world).CurrentStage)
	assert.Equal(t, entrancePos, world.Components.GridElement.Get(player).Coord)
}

func TestRebuild_下の階を消し降りると新しい階を作る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 4, Y: 4}, "ash")
	require.NoError(t, err)
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	require.NoError(t, Enter(world, DebugID))
	require.NoError(t, Descend(world))
	floor2Key := gc.NewDungeonStage(DebugID, 2)
	oldFloor2 := stage.BoundEntities(world, floor2Key)
	require.NotEmpty(t, oldFloor2)
	handled, err := Ascend(world)
	require.NoError(t, err)
	require.True(t, handled)

	require.NoError(t, Rebuild(world, DebugID, mapplanner.LayoutPlannerType("big_room")))

	for _, e := range oldFloor2 {
		assert.False(t, world.ECS.Alive(e), "作り直す前の2階は消える")
	}
	assert.Empty(t, stage.BoundEntities(world, floor2Key))
	downPos, ok := findPortalPosition(world, gc.InteractionPortalNext)
	require.True(t, ok)

	require.NoError(t, Descend(world))
	assert.Equal(t, floor2Key, query.GetDungeon(world).CurrentStage)
	assert.NotEmpty(t, stage.BoundEntities(world, floor2Key), "降りると2階を作る")

	handled, err = Ascend(world)
	require.NoError(t, err)
	require.True(t, handled)
	assert.Equal(t, gc.NewDungeonStage(DebugID, 1), query.GetDungeon(world).CurrentStage)
	assert.Equal(t, downPos, world.Components.GridElement.Get(player).Coord, "新しい1階の下り階段へ戻る")
}

func TestRebuild_別の遺跡の出口を入口の戻り先へ付け替える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	entrancePos := plane.Coord[consts.Tile]{X: 4, Y: 4}
	player, err := lifecycle.SpawnPlayer(world, entrancePos, "ash")
	require.NoError(t, err)
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	require.NoError(t, Enter(world, DebugID))
	require.NoError(t, Descend(world))
	require.NoError(t, Enter(world, DebugTownID))
	townKey := gc.NewDungeonStage(DebugTownID, 1)
	townUpStair, _, ok := findPortal(world, gc.InteractionPortalPrev)
	require.True(t, ok)
	townPos := world.Components.GridElement.Get(player).Coord

	require.NoError(t, Rebuild(world, DebugID, mapplanner.LayoutPlannerType("big_room")))

	assert.Equal(t, gc.PortalConnection{Stage: gc.NewOverworldStage(), Coord: entrancePos}, *world.Components.PortalConnection.Get(townUpStair))

	handled, err := Ascend(world)
	require.NoError(t, err)
	require.True(t, handled)
	assert.Equal(t, townKey, query.GetDungeon(world).CurrentStage)
	assert.Equal(t, townPos, world.Components.GridElement.Get(player).Coord)

	handled, err = Ascend(world)
	require.NoError(t, err)
	require.True(t, handled)
	assert.Equal(t, gc.NewOverworldStage(), query.GetDungeon(world).CurrentStage)
	assert.Equal(t, entrancePos, world.Components.GridElement.Get(player).Coord)
}

func TestRebuild_入口の戻り先を持たない遺跡を指す結線は外れる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 4, Y: 4}, "ash")
	require.NoError(t, err)
	require.NoError(t, Start(world, Floor{Name: DebugID, Depth: 1}))
	require.NoError(t, Enter(world, DebugTownID))
	townUpStair, _, ok := findPortal(world, gc.InteractionPortalPrev)
	require.True(t, ok)
	require.True(t, world.Components.PortalConnection.Has(townUpStair))
	townPos := world.Components.GridElement.Get(player).Coord

	require.NoError(t, Rebuild(world, DebugID, mapplanner.LayoutPlannerType("big_room")))

	assert.True(t, world.ECS.Alive(townUpStair))
	assert.False(t, world.Components.PortalConnection.Has(townUpStair))
	// 外から作り直した遺跡の出口は、ふつうの進入と同じく今いた街を指す
	upStair, _, ok := findPortal(world, gc.InteractionPortalPrev)
	require.True(t, ok)
	assert.Equal(t, gc.PortalConnection{Stage: gc.NewDungeonStage(DebugTownID, 1), Coord: townPos}, *world.Components.PortalConnection.Get(upStair))
}

func TestRebuild_その場で作り直すと床に置いた物が消える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 4, Y: 4}, "ash")
	require.NoError(t, err)
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	require.NoError(t, Enter(world, DebugID))
	dropped := world.ECS.NewEntity()
	world.Components.GridElement.Add(dropped, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})

	require.NoError(t, Rebuild(world, DebugID, mapplanner.LayoutPlannerType("big_room")))

	assert.False(t, world.ECS.Alive(dropped))
}

func TestEnter_同じ遺跡の中から入り直しても危険度を引き直さない(t *testing.T) {
	t.Parallel()

	t.Run("1階からは何もしない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 4, Y: 4}, "ash")
		require.NoError(t, err)
		query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
		require.NoError(t, Rebuild(world, DebugID, mapplanner.LayoutPlannerType("big_room")))
		before := *query.GetDungeonVisit(world)
		require.NotZero(t, before.Danger)

		require.NoError(t, Enter(world, DebugID))

		assert.Equal(t, gc.NewDungeonStage(DebugID, 1), query.GetDungeon(world).CurrentStage)
		assert.Equal(t, before, *query.GetDungeonVisit(world), "危険度もプランナーも変えない")
	})

	t.Run("深い階からは1階へ戻り、危険度を保つ", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 4, Y: 4}, "ash")
		require.NoError(t, err)
		query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
		require.NoError(t, Enter(world, DebugID))
		require.NoError(t, Descend(world))
		// 日数から引き直すと変わる値にしておく
		const danger = 42
		query.GetDungeonVisit(world).Danger = danger

		require.NoError(t, Enter(world, DebugID))

		assert.Equal(t, gc.NewDungeonStage(DebugID, 1), query.GetDungeon(world).CurrentStage)
		assert.Equal(t, gc.DungeonVisit{Danger: danger}, *query.GetDungeonVisit(world), "危険度は保ち、プランナーは呼び出しの指定に従う")
	})
}

func TestDescend_訪れの危険度とプランナーで下の階を作る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 4, Y: 4}, "ash")
	require.NoError(t, err)
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	require.NoError(t, Rebuild(world, DebugID, mapplanner.LayoutPlannerType("big_room")))
	before := *query.GetDungeonVisit(world)

	require.NoError(t, Descend(world))

	assert.Equal(t, gc.NewDungeonStage(DebugID, 2), query.GetDungeon(world).CurrentStage)
	assert.Equal(t, before, *query.GetDungeonVisit(world), "降りても遺跡の訪れは変わらない")
}

// TestStart_未登録のダンジョン名はエラー は GetDungeonDefinition の失敗を Start がそのまま返し、
// 訪れと現ステージを書き換えないことを検証する。
func TestStart_未登録のダンジョン名はエラー(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	visit := *query.GetDungeonVisit(world)
	stage := query.GetDungeon(world).CurrentStage

	err := Start(world, Floor{Name: "存在しないダンジョン", Depth: 1})

	require.ErrorIs(t, err, errStageNotFound)
	assert.Equal(t, visit, *query.GetDungeonVisit(world), "失敗しても訪れは変わらない")
	assert.Equal(t, stage, query.GetDungeon(world).CurrentStage, "失敗しても現ステージは変わらない")
}

// TestSpawnFloor_空のプランナープールはエラー は、訪れがプランナーを指定せず定義のプールも
// 空なら SelectPlanner のエラーをそのまま返すことを検証する。
func TestSpawnFloor_空のプランナープールはエラー(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	def := &DungeonDefinition{name: "空プール"}
	key := gc.NewDungeonStage("空プール", 1)

	_, _, err := spawnFloor(world, def, key, gc.DungeonVisit{})

	require.ErrorIs(t, err, errEmptyPlannerPool)
}

// TestSpawnFloor_未登録のプランナーidはエラー は、訪れが raw に無いプランナーidを指定したら
// 定義のプールから選ばずにエラーを返すことを検証する。
func TestSpawnFloor_未登録のプランナーidはエラー(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	def := &DungeonDefinition{
		name:        DebugID,
		plannerPool: []PlannerWeight{{PlannerType: mapplanner.LayoutPlannerType("cave"), Weight: 1}},
	}
	key := gc.NewDungeonStage(DebugID, 1)
	v := gc.DungeonVisit{Planner: "存在しないプランナー"}

	_, _, err := spawnFloor(world, def, key, v)

	require.ErrorIs(t, err, errUnknownPlanner)
}

// TestAscend_上り階段が無ければ何もしない は、現階に上り階段自体が無いとき
// Ascend が偽と nil を返し、呼び出し側に委ねることを検証する。
func TestAscend_上り階段が無ければ何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	_, _, found := findPortal(world, gc.InteractionPortalPrev)
	require.False(t, found, "前提: 上り階段が無い")

	handled, err := Ascend(world)

	require.NoError(t, err)
	assert.False(t, handled, "上り階段が無ければ何もしない")
}

// TestAscend_結線の無い上り階段は脱出口として何もしない は、上り階段はあるが行き先が結線
// されていない最上階の脱出口で、Ascend が偽と nil を返すことを検証する。
func TestAscend_結線の無い上り階段は脱出口として何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)

	upStair := world.ECS.NewEntity()
	world.Components.GridElement.Add(upStair, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 3}})
	world.Components.Interactable.Add(upStair, &gc.Interactable{
		Interactions: []gc.InteractionKind{gc.InteractionPortalPrev},
	})
	found, _, ok := findPortal(world, gc.InteractionPortalPrev)
	require.True(t, ok, "前提: 手で組んだ上り階段を見つける")
	require.Equal(t, upStair, found, "前提: 見つけるのは手で組んだ上り階段")

	handled, err := Ascend(world)

	require.NoError(t, err)
	assert.False(t, handled, "結線が無ければ脱出は呼び出し側に委ねる")
}

func TestStart_日数から危険度を決めて訪れに書く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 4, Y: 4}, "ash")
	require.NoError(t, err)

	require.NoError(t, Start(world, Floor{Name: DebugID, Depth: 1, Planner: mapplanner.LayoutPlannerType("small_room")}))

	assert.Equal(t, gc.DungeonVisit{Danger: query.DangerLevelAt(world), Planner: "small_room"}, *query.GetDungeonVisit(world))
}

func TestRebuild_その場で作り直しても拾った物は持ったまま残る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 4, Y: 4}, "ash")
	require.NoError(t, err)
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	require.NoError(t, Enter(world, DebugID))
	picked, err := lifecycle.SpawnFieldItem(world, "wooden_sword", 5, 5, 1)
	require.NoError(t, err)
	stage.Bind(world, query.GetDungeon(world).CurrentStage)
	require.True(t, world.Components.StageBound.Has(picked))
	require.Equal(t, gc.NewDungeonStage(DebugID, 1), world.Components.StageBound.Get(picked).Key, "拾う前の物は作り直す遺跡の1階に束縛されている")
	require.NoError(t, lifecycle.MoveToBackpack(world, picked, player))

	require.NoError(t, Rebuild(world, DebugID, mapplanner.LayoutPlannerType("big_room")))

	assert.True(t, query.CarriedBy(world, picked, player), "作り直しても拾った物は消えずプレイヤーが持っている")
}
