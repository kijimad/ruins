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

// getActivitySummary はテスト用にアクティビティの要約情報を取得する
func getActivitySummary(t *testing.T, world w.World) map[string]int {
	t.Helper()
	summary := map[string]int{
		"total":  0,
		"active": 0,
		"paused": 0,
	}

	activityQuery := ecs.NewFilter1[gc.Activity](world.ECS).Query()
	defer activityQuery.Close()
	for activityQuery.Next() {
		entity := activityQuery.Entity()
		comp := world.Components.Activity.Get(entity)
		summary["total"]++
		switch comp.State {
		case gc.ActivityStateRunning:
			summary["active"]++
		case gc.ActivityStatePaused:
			summary["paused"]++
		case gc.ActivityStateCompleted, gc.ActivityStateCanceled:
			// 完了/キャンセル状態はカウントしない
		}
	}

	return summary
}

func TestStartActivity(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	world.Components.TurnBased.Add(actor, &gc.TurnBased{})

	// アクティビティを作成
	comp := NewActivity(gc.BehaviorWait, 5)

	// アクティビティ開始
	err := StartActivity(comp, actor, world)
	require.NoError(t, err)

	// アクティビティが登録されているかチェック
	currentActivity := query.GetActivity(world, actor)
	assert.NotNil(t, currentActivity, "Expected activity to be registered")
	assert.Equal(t, comp, currentActivity, "Expected registered activity to match started activity")

	// HasActivity のテスト
	assert.True(t, query.HasActivity(world, actor), "Expected HasActivity to return true")

	// 存在しないエンティティのテスト
	nonExistentActor := gc.InvalidEntity
	assert.False(t, query.HasActivity(world, nonExistentActor), "Expected HasActivity to return false for non-existent entity")
}

func TestStartActivity_コンポーネントがnilならエラーを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()

	err := StartActivity(nil, actor, world)

	require.ErrorIs(t, err, ErrActivityNil)
}

func TestStartActivity_未登録のBehaviorNameはエラーを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()

	comp := NewActivity(gc.BehaviorName("未登録の振る舞い"), 10)
	err := StartActivity(comp, actor, world)

	require.ErrorIs(t, err, ErrBehaviorUnregistered)
	assert.Nil(t, query.GetActivity(world, actor), "開始に失敗したアクティビティは登録されない")
}

func TestMultipleActivities(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	actor1 := world.ECS.NewEntity()
	world.Components.TurnBased.Add(actor1, &gc.TurnBased{})
	actor2 := world.ECS.NewEntity()
	world.Components.TurnBased.Add(actor2, &gc.TurnBased{})

	// 複数のアクターでアクティビティを開始
	comp1 := NewActivity(gc.BehaviorWait, 10)
	comp2 := NewActivity(gc.BehaviorWait, 5)

	err := StartActivity(comp1, actor1, world)
	require.NoError(t, err)

	err = StartActivity(comp2, actor2, world)
	require.NoError(t, err)

	// 両方のアクティビティが登録されているかチェック
	assert.True(t, query.HasActivity(world, actor1), "Expected actor1 to have activity")
	assert.True(t, query.HasActivity(world, actor2), "Expected actor2 to have activity")

	// 正しいアクティビティが取得できるかチェック
	retrievedActivity1 := query.GetActivity(world, actor1)
	assert.NotNil(t, retrievedActivity1, "Expected actor1 to have activity")

	retrievedActivity2 := query.GetActivity(world, actor2)
	assert.NotNil(t, retrievedActivity2, "Expected actor2 to have activity")
}

func TestReplaceActivity(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	world.Components.TurnBased.Add(actor, &gc.TurnBased{})

	// 最初のアクティビティを開始
	comp1 := NewActivity(gc.BehaviorWait, 10)
	err := StartActivity(comp1, actor, world)
	require.NoError(t, err)

	// 最初のアクティビティが実行中であることを確認
	assert.Equal(t, gc.ActivityStateRunning, comp1.State, "Expected first activity to be running")

	// 新しいアクティビティを開始（古いものを置き換え）
	comp2 := NewActivity(gc.BehaviorWait, 5)
	err = StartActivity(comp2, actor, world)
	require.NoError(t, err)

	// 置き換え後は現在のアクティビティが2つ目になっている。
	// Arkは値で格納しアクティビティスタックを持たないため、中断された1つ目は破棄される
	currentActivity := query.GetActivity(world, actor)
	require.NotNil(t, currentActivity)
	assert.Equal(t, gc.ActivityStateRunning, currentActivity.State, "Expected replaced activity to be running")
	assert.Equal(t, comp2.Progress.Max, currentActivity.Progress.Max, "Expected current activity to be the second activity")
}

func TestInterruptAndResume(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	world.Components.TurnBased.Add(actor, &gc.TurnBased{})

	// アクティビティを開始
	comp := NewActivity(gc.BehaviorWait, 10)
	err := StartActivity(comp, actor, world)
	require.NoError(t, err)

	// アクティビティを中断
	err = InterruptActivity(actor, "テスト中断", world)
	require.NoError(t, err)

	assert.Equal(t, gc.ActivityStatePaused, query.GetActivity(world, actor).State, "Expected activity to be paused after interrupt")

	// 中断されたアクティビティはアクティブではない
	assert.False(t, query.HasActivity(world, actor), "Expected HasActivity to return false for paused activity")

	// アクティビティを再開
	err = ResumeActivity(actor, world)
	require.NoError(t, err)

	assert.Equal(t, gc.ActivityStateRunning, query.GetActivity(world, actor).State, "Expected activity to be running after resume")

	// 再開されたアクティビティはアクティブ
	assert.True(t, query.HasActivity(world, actor), "Expected HasActivity to return true for resumed activity")

	// 存在しないアクティビティの中断・再開テスト
	nonExistentActor := gc.InvalidEntity
	err = InterruptActivity(nonExistentActor, "テスト", world)
	require.Error(t, err, "Expected error when interrupting non-existent activity")

	err = ResumeActivity(nonExistentActor, world)
	assert.Error(t, err, "Expected error when resuming non-existent activity")
}

func TestResumeActivity_再開不可なアクティビティはエラーを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	b, err := GetBehavior(gc.BehaviorDisassemble)
	require.NoError(t, err)
	require.False(t, b.Info().Resumable, "前提: Disassemble は再開できない")

	comp := NewActivity(gc.BehaviorDisassemble, 10)
	comp.State = gc.ActivityStatePaused
	require.NoError(t, query.SetActivity(world, actor, comp))

	err = ResumeActivity(actor, world)

	require.Error(t, err)
	assert.Equal(t, "activity 'Disassemble' cannot be resumed", err.Error())
	assert.Equal(t, gc.ActivityStatePaused, query.GetActivity(world, actor).State, "再開不可なら状態は変わらない")
}

func TestCancelActivity(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	world.Components.TurnBased.Add(actor, &gc.TurnBased{})

	// アクティビティを開始
	comp := NewActivity(gc.BehaviorWait, 5)
	err := StartActivity(comp, actor, world)
	require.NoError(t, err)

	// アクティビティをキャンセル
	CancelActivity(actor, "テストキャンセル", world)

	// キャンセル時は削除されるため結果コンポーネントで状態を確認する
	assert.Equal(t, gc.ActivityStateCanceled, GetLastResult(actor, world).State, "Expected activity to be canceled")

	// キャンセルされたアクティビティは管理対象から削除される
	currentActivity := query.GetActivity(world, actor)
	assert.Nil(t, currentActivity, "Expected no current activity after cancel")

	// 存在しないアクティビティのキャンセル（エラーにならない）
	nonExistentActor := gc.InvalidEntity
	CancelActivity(nonExistentActor, "テスト", world) // パニックしないことを確認
}

func TestCancelActivity_未登録のBehaviorNameは結果を記録せず除去する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()

	// StartActivity は未登録の Behavior を弾くので直接登録する
	comp := NewActivity(gc.BehaviorName("未登録の振る舞い"), 10)
	require.NoError(t, query.SetActivity(world, actor, comp))

	CancelActivity(actor, "テスト", world)

	assert.Nil(t, query.GetActivity(world, actor), "GetBehaviorに失敗したアクティビティは除去される")
	assert.Nil(t, GetLastResult(actor, world), "GetBehaviorエラー時は結果を記録しない")
}

func TestProcessContinuousActivities(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// 長い待機の敵接近チェックは位置を前提とするため、実際のアクターと同様に座標を与える
	actor1 := world.ECS.NewEntity()
	world.Components.TurnBased.Add(actor1, &gc.TurnBased{})
	world.Components.GridElement.Add(actor1, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	actor2 := world.ECS.NewEntity()
	world.Components.TurnBased.Add(actor2, &gc.TurnBased{})
	world.Components.GridElement.Add(actor2, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 6, Y: 5}})

	// 短いアクティビティと長いアクティビティを開始
	shortComp := NewActivity(gc.BehaviorWait, 2) // 2ターンで完了
	longComp := NewActivity(gc.BehaviorWait, 5)  // 5ターンで完了

	err := StartActivity(shortComp, actor1, world)
	require.NoError(t, err)
	err = StartActivity(longComp, actor2, world)
	require.NoError(t, err)

	// 初期状態の確認
	summary := getActivitySummary(t, world)
	assert.Equal(t, 2, summary["total"], "Expected 2 total activities")
	assert.Equal(t, 2, summary["active"], "Expected 2 active activities")

	// 1ターン目処理
	require.NoError(t, ProcessContinuousActivities(world))

	// 両方まだ実行中。Arkは値で格納するため格納側を取り直して検証する。待機は毎ターン 1 累積する
	assert.Equal(t, 1, query.GetActivity(world, actor1).Progress.Current, "Expected short activity to have accumulated 1")
	assert.Equal(t, 1, query.GetActivity(world, actor2).Progress.Current, "Expected long activity to have accumulated 1")

	// 2ターン目処理
	require.NoError(t, ProcessContinuousActivities(world))

	// 短いアクティビティが完了。完了時は削除されるため結果コンポーネントで確認する
	assert.Equal(t, gc.ActivityStateCompleted, GetLastResult(actor1, world).State, "Expected short activity to be completed")
	assert.Equal(t, 2, query.GetActivity(world, actor2).Progress.Current, "Expected long activity to have accumulated 2")

	// 完了したアクティビティは管理対象から削除される
	assert.Nil(t, query.GetActivity(world, actor1), "Expected completed activity to be removed")
	assert.NotNil(t, query.GetActivity(world, actor2), "Expected long activity to still be present")

	// サマリーの確認
	summary = getActivitySummary(t, world)
	assert.Equal(t, 1, summary["total"], "Expected 1 total activity after completion")
}

func TestProcessContinuousActivities_進めたアクターだけ1ターン分のAPを消費する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	npc, err := lifecycle.SpawnNeutralNPC(world, plane.Coord[consts.Tile]{X: 8, Y: 5}, "merchant")
	require.NoError(t, err)
	require.NoError(t, StartActivity(NewWaitActivity(5), npc, world))
	require.True(t, world.Components.TurnBased.Has(player))
	require.True(t, world.Components.TurnBased.Has(npc))
	playerAP := world.Components.TurnBased.Get(player).AP.Current
	npcAP := world.Components.TurnBased.Get(npc).AP.Current

	require.NoError(t, ProcessContinuousActivities(world))

	assert.Equal(t, npcAP-consts.StandardActionCost, world.Components.TurnBased.Get(npc).AP.Current, "継続行動を進めたアクターは1ターン分を払う")
	assert.Equal(t, playerAP, world.Components.TurnBased.Get(player).AP.Current, "継続行動の無いアクターは払わない")
}

func TestProcessContinuousActivities_アクティビティ処理のエラーを伝播する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()

	// StartActivity は未登録の Behavior を弾くので直接登録する
	comp := NewActivity(gc.BehaviorName("未登録の振る舞い"), 10)
	require.NoError(t, query.SetActivity(world, actor, comp))

	err := ProcessContinuousActivities(world)

	require.ErrorIs(t, err, ErrBehaviorUnregistered)
	assert.Nil(t, query.GetActivity(world, actor), "エラー伝播と一緒にアクティビティも除去される")
}

func TestActivitySummary(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// 初期状態のサマリー
	summary := getActivitySummary(t, world)
	assert.Equal(t, 0, summary["total"], "Expected 0 total activities initially")
	assert.Equal(t, 0, summary["active"], "Expected 0 active activities initially")
	assert.Equal(t, 0, summary["paused"], "Expected 0 paused activities initially")

	// アクティビティを追加
	actor1 := world.ECS.NewEntity()
	world.Components.TurnBased.Add(actor1, &gc.TurnBased{})
	actor2 := world.ECS.NewEntity()
	world.Components.TurnBased.Add(actor2, &gc.TurnBased{})

	comp1 := NewActivity(gc.BehaviorWait, 10)
	comp2 := NewActivity(gc.BehaviorWait, 5)

	err := StartActivity(comp1, actor1, world)
	require.NoError(t, err)
	err = StartActivity(comp2, actor2, world)
	require.NoError(t, err)

	// 1つを中断
	err = InterruptActivity(actor1, "テスト", world)
	require.NoError(t, err)

	// サマリーの確認
	summary = getActivitySummary(t, world)
	assert.Equal(t, 2, summary["total"], "Expected 2 total activities")
	assert.Equal(t, 1, summary["active"], "Expected 1 active activity")
	assert.Equal(t, 1, summary["paused"], "Expected 1 paused activity")
}

func TestConsumePassCost_移動コストのある移動先(t *testing.T) {
	t.Parallel()

	t.Run("移動コストがある移動先ではAPコストが増加する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		// 通常移動のAP消費を記録する。
		// ExecuteはArchetypeを変える構造変更を伴うため、TurnBasedは都度取り直す
		apBefore := world.Components.TurnBased.Get(player).AP.Current

		_, err = Execute(NewMoveActivity(gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 11, Y: 10}}), player, world)
		require.NoError(t, err)

		normalCost := apBefore - world.Components.TurnBased.Get(player).AP.Current

		// APをリセットして移動コストありの移動をテスト
		world.Components.TurnBased.Get(player).AP.Current = apBefore

		_, err = lifecycle.SpawnProp(world, "moving_stone", 12, 10)
		require.NoError(t, err)

		_, err = Execute(NewMoveActivity(gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 12, Y: 10}}), player, world)
		require.NoError(t, err)

		modCost := apBefore - world.Components.TurnBased.Get(player).AP.Current
		// 移動コスト 50加算: normalCost + 50
		assert.Equal(t, normalCost+50, modCost)
	})

	t.Run("未登録のBehaviorNameではAPを消費せず戻る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		actor := world.ECS.NewEntity()
		world.Components.TurnBased.Add(actor, &gc.TurnBased{AP: gc.IntPool{Current: 10, Max: 10}})

		comp := NewActivity(gc.BehaviorName("未登録の振る舞い"), 10)
		consumePassCost(world, actor, comp)

		assert.Equal(t, 10, world.Components.TurnBased.Get(actor).AP.Current, "GetBehaviorに失敗したら消費しない")
	})
}

func TestLastActivity(t *testing.T) {
	t.Parallel()

	t.Run("結果が記録される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
		require.NoError(t, err)

		_, err = Execute(NewWaitActivity(1), player, world)
		require.NoError(t, err)

		// 待機回数1は初回ステップで Required に達するので即時アクションとして完了する
		result := GetLastResult(player, world)
		expected := &gc.LastActivity{
			BehaviorName: gc.BehaviorWait,
			State:        gc.ActivityStateCompleted,
			Success:      true,
			Message:      "action completed",
		}
		assert.Equal(t, expected, result)
	})

	t.Run("複数のアクティビティで最新の結果が保持される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		// 待機
		_, err = Execute(NewWaitActivity(1), player, world)
		require.NoError(t, err)

		// 待機回数1は初回ステップで完了する即時アクション
		result := GetLastResult(player, world)
		expected := &gc.LastActivity{
			BehaviorName: gc.BehaviorWait,
			State:        gc.ActivityStateCompleted,
			Success:      true,
			Message:      "action completed",
		}
		assert.Equal(t, expected, result)

		// 移動
		_, err = Execute(NewMoveActivity(gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 9}}), player, world)
		require.NoError(t, err)

		result = GetLastResult(player, world)
		expected = &gc.LastActivity{
			BehaviorName: gc.BehaviorMove,
			State:        gc.ActivityStateCompleted,
			Success:      true,
			Message:      "action completed",
		}
		assert.Equal(t, expected, result)
	})

	t.Run("失敗したアクティビティも記録される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
		require.NoError(t, err)

		// 存在しないターゲットへの攻撃（失敗する）
		nonExistentEntity := gc.InvalidEntity
		_, _ = Execute(NewMeleeActivity(nonExistentEntity), player, world)

		result := GetLastResult(player, world)
		require.NotNil(t, result)
		assert.Equal(t, gc.BehaviorMelee, result.BehaviorName)
		assert.Equal(t, gc.ActivityStateCanceled, result.State)
		assert.False(t, result.Success)
	})

	t.Run("一度もアクティビティを実行していないエンティティはnil", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		actor := world.ECS.NewEntity()

		assert.Nil(t, GetLastResult(actor, world))
	})
}

func TestStepActivity(t *testing.T) {
	t.Parallel()

	t.Run("アクティビティを持たないエンティティは何もしない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		actor := world.ECS.NewEntity()

		require.NoError(t, stepActivity(actor, world))

		assert.Nil(t, query.GetActivity(world, actor))
		assert.Nil(t, GetLastResult(actor, world), "結果も記録されないはず")
	})

	t.Run("未登録のBehaviorNameはアクティビティを除去してエラーを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		actor := world.ECS.NewEntity()
		world.Components.TurnBased.Add(actor, &gc.TurnBased{})

		// StartActivity/Validate を経由せず、直接未登録のBehaviorNameを持つActivityを登録する
		comp := NewActivity(gc.BehaviorName("未登録の振る舞い"), 10)
		require.NoError(t, query.SetActivity(world, actor, comp))
		require.NotNil(t, query.GetActivity(world, actor))

		require.ErrorIs(t, stepActivity(actor, world), ErrBehaviorUnregistered)
		assert.Nil(t, query.GetActivity(world, actor), "GetBehaviorに失敗したアクティビティは除去される")
		assert.Nil(t, GetLastResult(actor, world), "GetBehaviorエラー時は結果も記録されない")
	})

	t.Run("DoTurnがエラーを返すと除去してエラーを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		actor := world.ECS.NewEntity()
		world.Components.TurnBased.Add(actor, &gc.TurnBased{})

		// Validate を経由せず、PlaceParams を持たない不正な Drop アクティビティを直接登録する。
		// DropBehavior.DoTurn は Params の型アサーションに失敗しエラーを返す
		comp := &gc.Activity{BehaviorName: gc.BehaviorDrop, State: gc.ActivityStateRunning}
		require.NoError(t, query.SetActivity(world, actor, comp))

		err := stepActivity(actor, world)

		require.ErrorIs(t, err, ErrParamsTypeMismatch)
		assert.Nil(t, query.GetActivity(world, actor), "DoTurnが失敗したアクティビティは除去される")
		assert.Nil(t, GetLastResult(actor, world), "失敗は結果として記録しない")
	})
}

func TestExecute_コンポーネントがnilならエラーを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()

	result, err := Execute(nil, actor, world)

	require.ErrorIs(t, err, ErrActivityNil)
	assert.Nil(t, result)
}

func TestExecute_DoTurnが失敗するとエラーを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)

	// Validate は会話と中立だけを見る。名前を持たない相手は DoTurn で失敗する
	npc := world.ECS.NewEntity()
	world.Components.Dialog.Add(npc, &gc.Dialog{MessageKey: "test"})
	world.Components.FactionNeutral.Add(npc, &gc.FactionNeutral{})

	_, err = Execute(NewTalkActivity(npc), player, world)

	require.ErrorIs(t, err, ErrTalkTargetNoName)
	assert.Nil(t, query.GetActivity(world, player), "失敗したアクティビティは除去される")
}

func TestExecute_初回のターンで中断すると中断の結果を返し次の巡回で除去する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	// 既定の英語では訳文が msgid と同じになり、訳したメッセージで上書きしたかを見分けられない
	query.GetUserSettings(world).Language = "ja"
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "fireball")
	require.NoError(t, err)
	apBefore := world.Components.TurnBased.Get(player).AP.Current

	// 長い待機は Validate を通り、初回の DoTurn で敵の接近に気づいて中断する
	result, err := Execute(NewWaitActivity(5), player, world)
	require.NoError(t, err)

	want := &ActionResult{
		Success:      false,
		State:        gc.ActivityStateCanceled,
		ActivityName: gc.BehaviorWait,
		Message:      "周囲に敵がいるため待機を中断",
	}
	assert.Equal(t, want, result)
	behavior, err := GetBehavior(gc.BehaviorWait)
	require.NoError(t, err)
	assert.Equal(t, apBefore-behavior.Info().ActionPointCost, world.Components.TurnBased.Get(player).AP.Current,
		"待機のコストを消費する")

	stored := query.GetActivity(world, player)
	require.NotNil(t, stored, "中断したアクティビティは Execute の直後には残る")
	assert.Equal(t, gc.ActivityStateCanceled, stored.State)
	assert.Equal(t, &gc.LastActivity{
		BehaviorName: gc.BehaviorWait,
		State:        gc.ActivityStateCanceled,
		Success:      false,
		Message:      want.Message,
	}, GetLastResult(player, world), "直近の結果は訳したメッセージで上書きされる")

	require.NoError(t, ProcessContinuousActivities(world))
	assert.Nil(t, query.GetActivity(world, player), "中断済みのアクティビティは次の巡回で除去される")
}

func TestProcessContinuousActivities_一時停止中のアクティビティは進めず残す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)

	b, err := GetBehavior(gc.BehaviorWait)
	require.NoError(t, err)
	require.True(t, b.Info().Interruptible, "前提: 待機は中断できる")

	require.NoError(t, StartActivity(NewWaitActivity(5), player, world))
	require.NoError(t, InterruptActivity(player, "テスト中断", world))
	require.Nil(t, GetLastResult(player, world), "前提: 開始と中断だけでは結果を記録しない")

	require.NoError(t, ProcessContinuousActivities(world))

	stored := query.GetActivity(world, player)
	require.NotNil(t, stored, "一時停止中のアクティビティは除去しない")
	assert.Equal(t, gc.ActivityStatePaused, stored.State)
	assert.Equal(t, 0, stored.Progress.Current, "一時停止中は進めない")
	assert.Equal(t, i18n.Msgid("テスト中断"), stored.CancelReason, "一時停止中は中断理由を保つ")
	assert.Nil(t, GetLastResult(player, world), "進めていないので結果も記録しない")
}
