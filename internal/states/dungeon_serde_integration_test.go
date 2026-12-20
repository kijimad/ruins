package states

import (
	"testing"

	"github.com/kijimaD/ruins/internal/rawschema"
	gs "github.com/kijimaD/ruins/internal/systems"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/dungeon"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/save"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/kijimaD/ruins/internal/world/stage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// suspendedCount は指定ステージに束縛されたエンティティのうち退避中の数と総数を返す。
func suspendedCount(world w.World, key gc.StageKey) (suspended int, total int) {
	for _, e := range stage.BoundEntities(world, key) {
		total++
		if world.Components.Suspended.Has(e) {
			suspended++
		}
	}
	return suspended, total
}

// TestPhaseG_遺跡滞在中にセーブロードしても共存が復元され地上へ戻れる は Phase 8 の統合検証。
// 実オーバーワールドと街を生成し、遺跡へ入って共存状態(オーバーワールド退避+遺跡稼働)を作り、
// セーブして別 world へロードし、退避中のオーバーワールド+街と稼働中の遺跡が現物として復元され、
// ロード後も上り階段の結線をたどって地上へ戻れることを1本で確認する。
//
// これは共存方式の核心「継続は ECS に置きスタックに預けない」が serde 往復で成立することの
// エンドツーエンド検証で、開始点(街のオーバーワールド配置)・共存保持・serde 往復を束ねる。
func TestPhaseG_遺跡滞在中にセーブロードしても共存が復元され地上へ戻れる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// 実オーバーワールドと街を生成する。Start が現ステージをオーバーワールドに確定し、
	// プレイヤーと街の会話NPC・収納 prop を開始チャンクへ配置する。
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 1), &overworld.NewGameParams{RunSeed: 42})
	require.NoError(t, drv.Start(world))

	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	entrancePos := world.Components.GridElement.Get(player).Coord

	// 街+帯がオーバーワールドへ束縛され、すべて稼働している
	owSuspended, owTotal := suspendedCount(world, gc.NewOverworldStage())
	require.Positive(t, owTotal, "街+帯がオーバーワールドへ束縛されている")
	require.Zero(t, owSuspended, "進入前はオーバーワールドが稼働している")

	// 遺跡へ入る。プランナーは遺跡定義のプールから選ぶ
	require.NoError(t, dungeon.Enter(world, dungeon.DebugID))

	ruinKey := gc.NewDungeonStage(dungeon.DebugID, 1)
	require.Equal(t, ruinKey, query.GetDungeon(world).CurrentStage, "現ステージは遺跡1階")
	visit := *query.GetDungeonVisit(world)
	require.NotZero(t, visit.Danger, "入るときに危険度を決める")

	// セーブして別 world へロードする。共存状態がまるごと往復する。
	manager, err := save.NewSerializationManager(save.WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	require.NoError(t, manager.SaveWorld(world, "phaseg"))

	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "phaseg"))

	// 現ステージが遺跡のまま復元される
	assert.Equal(t, ruinKey, query.GetDungeon(newWorld).CurrentStage, "現ステージ=遺跡1階が復元される")
	assert.Equal(t, visit, *query.GetDungeonVisit(newWorld), "遺跡の危険度とプランナーが残り、続きの階を同じ決まりで作る")

	// 退避中のオーバーワールド+街が現物として残り、すべて退避されたまま復元される
	owSuspended, owTotal = suspendedCount(newWorld, gc.NewOverworldStage())
	require.Positive(t, owTotal, "退避中のオーバーワールド+街が現物として復元される")
	assert.Equal(t, owTotal, owSuspended, "オーバーワールド+街は退避されたまま復元される")

	// 稼働中の遺跡1階が現物として残る
	require.NotEmpty(t, stage.BoundEntities(newWorld, ruinKey), "遺跡1階が現物として復元される")

	// ロード後に上り階段で地上へ戻る。結線が serde を跨いで保たれている
	handled, aerr := dungeon.Ascend(newWorld)
	require.NoError(t, aerr)
	require.True(t, handled, "ロード後も上り階段の結線をたどって地上へ戻れる")
	assert.Equal(t, gc.NewOverworldStage(), query.GetDungeon(newWorld).CurrentStage, "地上へ戻る")

	// オーバーワールド+街が再稼働し、プレイヤーは入った入口へ戻る
	owSuspended, _ = suspendedCount(newWorld, gc.NewOverworldStage())
	assert.Zero(t, owSuspended, "地上へ戻るとオーバーワールド+街が再稼働する")

	newPlayer, err := query.GetPlayerEntity(newWorld)
	require.NoError(t, err)
	assert.Equal(t, entrancePos, newWorld.Components.GridElement.Get(newPlayer).Coord, "入った入口へ戻る")
}

// TestPhaseG_多層の共存がセーブロードを跨いで保持され順に地上まで戻れる は、退避ステージが
// 複数ある共存状態が serde 往復で保持されることを検証する。オーバーワールド+遺跡1階+遺跡2階の
// 3ステージを作り、上位2つを退避したままロードで復元し、上り階段を2回たどって遺跡2階から
// 遺跡1階、そして地上へ順に戻れることを確認する。単一退避ステージの往復では見えない、複数の
// 退避ステージが同時に現物として残る不変条件を固める。
func TestPhaseG_多層の共存がセーブロードを跨いで保持され順に地上まで戻れる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 1), &overworld.NewGameParams{RunSeed: 7})
	require.NoError(t, drv.Start(world))

	// 遺跡へ入り、さらに1つ深い階へ降りる。3ステージが共存する。
	require.NoError(t, dungeon.Enter(world, dungeon.DebugID))
	require.NoError(t, dungeon.Descend(world))

	// 遺跡の全フロアは定義名付きキーで一貫して識別される。dungeon.Enter が作る1階も
	// Descend が作る深い階も同じ gc.NewDungeonStage で揃うため、上り階段の結線が正しい階を指す。
	floor1Key := gc.NewDungeonStage(dungeon.DebugID, 1)
	floor2Key := gc.NewDungeonStage(dungeon.DebugID, 2)
	require.Equal(t, floor2Key, query.GetDungeon(world).CurrentStage, "現ステージは遺跡2階")

	// セーブして別 world へロードする。
	manager, err := save.NewSerializationManager(save.WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	require.NoError(t, manager.SaveWorld(world, "phaseg_multi"))

	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "phaseg_multi"))

	// 3ステージが現物として復元される。上位2つ(オーバーワールド・遺跡1階)は退避、遺跡2階は稼働。
	assert.Equal(t, floor2Key, query.GetDungeon(newWorld).CurrentStage, "現ステージ=遺跡2階が復元される")

	owSuspended, owTotal := suspendedCount(newWorld, gc.NewOverworldStage())
	require.Positive(t, owTotal, "オーバーワールド+街が現物として復元される")
	assert.Equal(t, owTotal, owSuspended, "オーバーワールド+街は退避されたまま復元される")

	f1Suspended, f1Total := suspendedCount(newWorld, floor1Key)
	require.Positive(t, f1Total, "遺跡1階が現物として復元される")
	assert.Equal(t, f1Total, f1Suspended, "遺跡1階は退避されたまま復元される")

	require.NotEmpty(t, stage.BoundEntities(newWorld, floor2Key), "遺跡2階が現物として復元される")

	// 上り階段を2回たどり、遺跡2階 → 遺跡1階 → 地上 と順に戻れる。
	handled, aerr := dungeon.Ascend(newWorld)
	require.NoError(t, aerr)
	require.True(t, handled, "遺跡2階から1階へ上れる")
	assert.Equal(t, floor1Key, query.GetDungeon(newWorld).CurrentStage, "遺跡1階へ戻る")

	handled, aerr = dungeon.Ascend(newWorld)
	require.NoError(t, aerr)
	require.True(t, handled, "遺跡1階から地上へ上れる")
	assert.Equal(t, gc.NewOverworldStage(), query.GetDungeon(newWorld).CurrentStage, "地上へ戻る")

	owSuspended, _ = suspendedCount(newWorld, gc.NewOverworldStage())
	assert.Zero(t, owSuspended, "地上へ戻るとオーバーワールド+街が再稼働する")
}

// TestPhaseG_遺跡から地上へ戻ると帯寸法と視界が復元される は、遺跡から
// オーバーワールドへ戻る際の復帰処理を固定する。遺跡進入で Level が遺跡寸法に置き換わるため、
// 帰還時に帯寸法へ戻し視界を強制再計算しないと、プレイヤーが帯座標にいるのにマップが遺跡寸法の
// ままで真っ暗になる。この一連を1本で固める。
func TestPhaseG_遺跡から地上へ戻ると帯寸法と視界が復元される(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// 実ゲームの帯パラメータで新規開始する。
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 1), &overworld.NewGameParams{RunSeed: 1})
	require.NoError(t, drv.Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)

	// 遺跡へ入る。Level が遺跡寸法に置き換わる。
	require.NoError(t, dungeon.Enter(world, dungeon.DebugID))

	// 上り階段で密集した街へ戻る。帰還が失敗しないこと。
	handled, aerr := dungeon.Ascend(world)
	require.NoError(t, aerr, "密集した着地点でも帰還が失敗しない")
	require.True(t, handled, "上り階段の結線で地上へ戻れる")

	// 帯寸法の Level が復元される。遺跡寸法のままだと真っ暗になる。
	sb := query.GetSeamlessBand(world)
	field := query.GetCurrentStageField(world)
	assert.Equal(t, sb.Cols.Tiles(sb.ChunkW), field.Level.TileWidth, "帯幅の Level が復元される")
	assert.Equal(t, sb.ChunkH, field.Level.TileHeight, "帯高さの Level が復元される")

	// プレイヤーは復元された帯寸法の範囲内に配置される
	si := query.GetSpatialIndex(world)
	require.NotNil(t, si)
	playerPos := world.Components.GridElement.Get(player).Coord
	assert.GreaterOrEqual(t, int(playerPos.X), 0)
	assert.GreaterOrEqual(t, int(playerPos.Y), 0)
	assert.Less(t, int(playerPos.X), int(si.MapWidth), "プレイヤーはマップ範囲内に配置される")
	assert.Less(t, int(playerPos.Y), int(si.MapHeight), "プレイヤーはマップ範囲内に配置される")
}

// TestPhaseG_遺跡内で保存しロード復元しても現ステージが遺跡のまま は、遺跡内で保存したセーブを
// ロード復元したとき、現ステージが遺跡のまま保たれ、オーバーワールドと誤判定されないことを固定する。
// 帯データはオーバーワールドの StageField にしか無く遺跡進入で退避されるため、遺跡が現ステージのとき帯は
// 現ステージから外れる。これにより遺跡内へオーバーワールド固有の振る舞いが漏れることが構造的に起きない。
// 復帰先も newResumeStateFactory が DungeonState を選ぶので、オーバーワールドの Start は呼ばれない。
func TestPhaseG_遺跡内で保存しロード復元しても現ステージが遺跡のまま(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 1), &overworld.NewGameParams{RunSeed: 3})
	require.NoError(t, drv.Start(world))

	// 遺跡へ入る。現ステージは遺跡、帯データはオーバーワールドの StageField ごと退避される。
	require.NoError(t, dungeon.Enter(world, dungeon.DebugID))
	ruinKey := gc.NewDungeonStage(dungeon.DebugID, 1)
	require.Equal(t, ruinKey, query.GetDungeon(world).CurrentStage)

	// セーブして別 world へロードする。
	manager, err := save.NewSerializationManager(save.WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	require.NoError(t, manager.SaveWorld(world, "ruinsave"))
	newWorld := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(newWorld, "ruinsave"))

	// 現ステージは帯データを持たない遺跡なので、オーバーワールドと誤判定しない。
	// これによりオーバーワールド固有の振る舞いが遺跡内へ漏れない。
	assert.False(t, query.IsOnOverworld(newWorld), "遺跡内なので帯データを持たずオーバーワールドと誤判定しない")
	assert.Nil(t, query.GetSeamlessBand(newWorld), "現ステージ(遺跡)は帯データを持たない")

	// 帯データを含む退避中のオーバーワールドは現物として残り、後で戻れる。
	require.NotEmpty(t, stage.BoundEntities(newWorld, gc.NewOverworldStage()), "退避中のオーバーワールドが現物として復元される")

	// 復帰先は DungeonState が選ばれる。オーバーワールドの Start は呼ばれない。
	rState, rErr := newResumeStateFactory(newWorld)()
	require.NoError(t, rErr)
	rf, ok := rState.(*DungeonState)
	require.True(t, ok, "遺跡内セーブの復帰先は DungeonState")
	assert.False(t, rf.isSeamless(), "遺跡モードで復帰する")

	// 復元後も現ステージは遺跡のまま。
	assert.Equal(t, ruinKey, query.GetDungeon(newWorld).CurrentStage, "遺跡内で保存したロードは現ステージを遺跡に保つ")
}

// TestDebug_遺跡進入イベントで正規経路を通って遺跡へ入る は、デバッグの任意ダンジョン進入が
// 共存前のフロアジャンプでなく、正規の WarpDungeonEnter→dungeon.Enter(SwapTo)経路を通ることを固定する。
func TestDebug_遺跡進入イベントで正規経路を通って遺跡へ入る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	updates, draws, serr := gs.NewSchedule(world)
	require.NoError(t, serr)
	world.Schedule, world.Drawing = updates, draws
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 1), &overworld.NewGameParams{RunSeed: 9})
	require.NoError(t, drv.Start(world))

	// デバッグ選択相当: 遺跡進入イベントを積む
	require.NoError(t, lifecycle.RequestStateChange(world, gc.WarpDungeonEnterEvent(dungeon.DebugID)))

	// ゲームへ戻った DungeonState が積まれたイベントを処理する
	st := &DungeonState{}
	_, err := st.handleStateChangeRequest(world)
	require.NoError(t, err)

	ruinKey := gc.NewDungeonStage(dungeon.DebugID, 1)
	assert.Equal(t, ruinKey, query.GetDungeon(world).CurrentStage, "正規経路で遺跡1階へ入る")
	// 退避したオーバーワールドは現物として残り、上り階段で戻れる(共存)
	require.NotEmpty(t, stage.BoundEntities(world, gc.NewOverworldStage()), "退避中の地上が残る")

	// 既にその遺跡1階にいる状態で同じ遺跡を選ぶと、自己スワップにならず現ステージが変わらない
	require.NoError(t, lifecycle.RequestStateChange(world, gc.WarpDungeonEnterEvent(dungeon.DebugID)))
	_, err = st.handleStateChangeRequest(world)
	require.NoError(t, err)
	assert.Equal(t, ruinKey, query.GetDungeon(world).CurrentStage, "同じ遺跡1階への再進入は no-op")
}

// TestDebug_プランナー指定進入で指定プランナーが固定される は、デバッグのプランナー単位進入が
// WarpDungeonEnterWithPlannerEvent→dungeon.Rebuild を通り、指定プランナーで生成することを固定する。
func TestDebug_プランナー指定進入で指定プランナーが固定される(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	updates, draws, serr := gs.NewSchedule(world)
	require.NoError(t, serr)
	world.Schedule, world.Drawing = updates, draws
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 1), &overworld.NewGameParams{RunSeed: 11})
	require.NoError(t, drv.Start(world))

	// デバッグのプランナー選択相当: 大部屋を固定してデバッグ遺跡へ入る
	require.NoError(t, lifecycle.RequestStateChange(world, gc.WarpDungeonEnterWithPlannerEvent(dungeon.DebugID, rawschema.LayoutId(mapplanner.LayoutPlannerType("big_room").Name))))

	st := &DungeonState{}
	_, err := st.handleStateChangeRequest(world)
	require.NoError(t, err)

	ruinKey := gc.NewDungeonStage(dungeon.DebugID, 1)
	assert.Equal(t, ruinKey, query.GetDungeon(world).CurrentStage, "正規経路でデバッグ遺跡1階へ入る")
	assert.Equal(t, rawschema.LayoutId("big_room"), query.GetDungeonVisit(world).Planner, "指定した大部屋プランナーが固定される")

	// 不明なプランナー名は握り潰さず error にする
	require.NoError(t, lifecycle.RequestStateChange(world, gc.WarpDungeonEnterWithPlannerEvent(dungeon.DebugID, "存在しないプランナー")))
	_, err = st.handleStateChangeRequest(world)
	require.Error(t, err, "不明なプランナー名は error になる")
}

// TestDebug_プランナー指定は選ぶたびにフロアを作り直す は、デバッグ遺跡に居るまま別プランナーを
// 選び直したとき、共存方式の resume で古い階が残らず作り直されることを固定する。
// StageKey が永続するため素朴な再進入では最初の階が resume され「全部同じ」になる回帰の番人。
func TestDebug_プランナー指定は選ぶたびにフロアを作り直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	updates, draws, serr := gs.NewSchedule(world)
	require.NoError(t, serr)
	world.Schedule, world.Drawing = updates, draws
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 1), &overworld.NewGameParams{RunSeed: 13})
	require.NoError(t, drv.Start(world))
	st := &DungeonState{}
	ruinKey := gc.NewDungeonStage(dungeon.DebugID, 1)

	// 1回目: オーバーワールドから大部屋を選んでデバッグ遺跡へ入る
	require.NoError(t, lifecycle.RequestStateChange(world, gc.WarpDungeonEnterWithPlannerEvent(dungeon.DebugID, rawschema.LayoutId(mapplanner.LayoutPlannerType("big_room").Name))))
	_, err := st.handleStateChangeRequest(world)
	require.NoError(t, err)
	assert.Equal(t, ruinKey, query.GetDungeon(world).CurrentStage, "デバッグ遺跡1階に入る")
	first := stage.BoundEntities(world, ruinKey)
	require.NotEmpty(t, first, "1回目のフロアが生成される")
	sample := first[0] // 作り直しで消えるはずの旧フロアのエンティティ

	// 2回目: デバッグ遺跡に居るまま小部屋を選び直す。自己スワップだが作り直される
	require.NoError(t, lifecycle.RequestStateChange(world, gc.WarpDungeonEnterWithPlannerEvent(dungeon.DebugID, rawschema.LayoutId(mapplanner.LayoutPlannerType("small_room").Name))))
	_, err = st.handleStateChangeRequest(world)
	require.NoError(t, err)
	assert.Equal(t, ruinKey, query.GetDungeon(world).CurrentStage, "現ステージはデバッグ遺跡1階のまま")
	assert.Equal(t, rawschema.LayoutId("small_room"), query.GetDungeonVisit(world).Planner, "小部屋プランナーに切り替わる")
	assert.False(t, world.ECS.Alive(sample), "旧フロアは捨てられ残らない")
	require.NotEmpty(t, stage.BoundEntities(world, ruinKey), "作り直したフロアが存在する")

	// 作り直した階でも上り階段の戻り先が引き継がれ、Ascend できる
	handled, err := dungeon.Ascend(world)
	require.NoError(t, err)
	assert.True(t, handled, "作り直した階からオーバーワールドへ戻れる")
	assert.Equal(t, gc.NewOverworldStage(), query.GetDungeon(world).CurrentStage, "戻り先はオーバーワールド")
}

func TestDebug_区域へ飛ぶイベントで北の区域の手前まで帯を進める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	updates, draws, serr := gs.NewSchedule(world)
	require.NoError(t, serr)
	world.Schedule, world.Drawing = updates, draws
	// 飛ぶ行と帯の列の数だけチャンクを作るので、墜落現場に近い農場へ狭い7列で飛ぶ
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 7, 9), &overworld.NewGameParams{RunSeed: 5})
	require.NoError(t, drv.Start(world))
	before := drv.NorthIndex()

	require.NoError(t, lifecycle.RequestStateChange(world, gc.DebugJumpToDistrictEvent("farm")))
	st := &DungeonState{driver: drv}
	_, err := st.handleStateChangeRequest(world)
	require.NoError(t, err)

	assert.Greater(t, drv.NorthIndex(), before, "帯が北へ進む")
	assert.Equal(t, drv.NorthIndex(), query.GetSeamlessBand(world).NorthIndex, "セーブへ残す帯の位置も進む")
}

func TestDebug_作り直すイベントで帯の値を変えて作り直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	updates, draws, serr := gs.NewSchedule(world)
	require.NoError(t, serr)
	world.Schedule, world.Drawing = updates, draws
	drv := overworld.NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, 30, 30, 3, 3), &overworld.NewGameParams{RunSeed: 5})
	require.NoError(t, drv.Start(world))
	require.NoError(t, world.Schedule.Run(world, w.PassRefocus))
	p := overworld.DefaultGenParams(world.Resources.RawMaster)
	p.WideArea.LakeCell = 6

	require.NoError(t, lifecycle.RequestStateChange(world, gc.DebugRegenerateBandEvent(p)))
	st := &DungeonState{driver: drv}
	tr, err := st.handleStateChangeRequest(world)
	require.NoError(t, err)

	assert.Equal(t, es.TransNone, tr.Type)
	assert.Equal(t, p, query.GetSeamlessBand(world).GenParams)
	assert.NotEmpty(t, query.GetCurrentStageField(world).ExploredTiles, "プレイヤーもターンも変わらなくても、作り直した地形で視界を計算し直して探索履歴を付ける")
}

func TestDebug_作り直すイベントは地上でなければエラーを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	require.NoError(t, lifecycle.RequestStateChange(world, gc.DebugRegenerateBandEvent(overworld.DefaultGenParams(world.Resources.RawMaster))))
	st := &DungeonState{}
	_, err := st.handleStateChangeRequest(world)

	require.ErrorIs(t, err, errRegenerateRequiresOverworld)
}
