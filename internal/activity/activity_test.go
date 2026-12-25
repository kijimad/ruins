package activity

import (
	"testing"

	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/i18n"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestActivityCreation(t *testing.T) {
	t.Parallel()

	// 休息アクティビティの作成テスト
	behavior := &RestBehavior{}
	comp := NewActivity(gc.BehaviorRest, 10)

	assert.Equal(t, gc.BehaviorRest, behavior.Name(), "Expected behavior to be Rest")
	assert.Equal(t, gc.ActivityStateRunning, comp.State, "Expected initial state to be Running")
	assert.Equal(t, 10, comp.Progress.Max, "Expected required 10")
	assert.Equal(t, 0, comp.Progress.Current, "Expected accumulated 0")
}

func TestActivityInfo(t *testing.T) {
	t.Parallel()
	// 休息アクティビティの情報テスト
	actorImpl := &RestBehavior{}
	info := actorImpl.Info()

	assert.Equal(t, "Rest", info.Name, "Expected name 'Rest'")
	assert.True(t, info.Interruptible, "Expected rest activity to be interruptible")
	assert.True(t, info.Resumable, "Expected rest activity to be resumable")
}

func TestActivityInterruptAndResume(t *testing.T) {
	t.Parallel()

	comp := NewActivity(gc.BehaviorRest, 10)

	// 初期状態での中断可能性チェック
	assert.True(t, CanInterrupt(comp), "Expected activity to be interruptible initially")

	// 中断実行
	err := Interrupt(comp, "テスト中断")
	require.NoError(t, err, "Unexpected error during interrupt")
	assert.Equal(t, gc.ActivityStatePaused, comp.State, "Expected state to be Paused after interrupt")
	assert.Equal(t, i18n.Msgid("テスト中断"), comp.CancelReason, "Expected cancel reason 'テスト中断'")

	// 中断状態での再中断テスト（エラーになるはず）
	err = Interrupt(comp, "再中断")
	require.Error(t, err, "Expected error when interrupting already paused activity")

	// 再開可能性チェック
	assert.True(t, CanResume(comp), "Expected activity to be resumable")

	// 再開実行
	err = Resume(comp)
	require.NoError(t, err, "Unexpected error during resume")
	assert.Equal(t, gc.ActivityStateRunning, comp.State, "Expected state to be Running after resume")
	assert.Empty(t, comp.CancelReason, "Expected empty cancel reason after resume")
}

func TestActivityCancel(t *testing.T) {
	t.Parallel()

	comp := NewActivity(gc.BehaviorWait, 5)

	// キャンセル前はIsCanceledがfalse
	assert.False(t, IsCanceled(comp), "Expected IsCanceled to be false before cancel")

	// キャンセル実行
	Cancel(comp, "テストキャンセル")

	assert.Equal(t, gc.ActivityStateCanceled, comp.State, "Expected state to be Canceled after cancel")
	assert.Equal(t, i18n.Msgid("テストキャンセル"), comp.CancelReason, "Expected cancel reason 'テストキャンセル'")
	assert.True(t, IsCanceled(comp), "Expected IsCanceled to be true after cancel")

	// キャンセル後は中断・再開不可
	assert.False(t, CanInterrupt(comp), "Expected canceled activity to not be interruptible")
	assert.False(t, CanResume(comp), "Expected canceled activity to not be resumable")
}

func TestCanInterrupt_未知のBehaviorNameはfalse(t *testing.T) {
	t.Parallel()

	comp := NewActivity(gc.BehaviorName("unknown"), 10)
	assert.False(t, CanInterrupt(comp), "GetBehaviorがエラーを返す場合は中断不可")
}

func TestCanResume_未知のBehaviorNameはfalse(t *testing.T) {
	t.Parallel()

	comp := NewActivity(gc.BehaviorName("unknown"), 10)
	comp.State = gc.ActivityStatePaused
	assert.False(t, CanResume(comp), "GetBehaviorがエラーを返す場合は再開不可")
}

func TestActivityComplete(t *testing.T) {
	t.Parallel()

	comp := NewActivity(gc.BehaviorWait, 5)

	// 完了実行
	Complete(comp)

	assert.Equal(t, gc.ActivityStateCompleted, comp.State, "Expected state to be Completed after complete")
	assert.True(t, IsCompleted(comp), "Expected IsCompleted() to return true")
}

func TestActivityProgressCalculation(t *testing.T) {
	t.Parallel()

	comp := NewActivity(gc.BehaviorRest, 10)

	// 初期進捗（0%）
	progress := GetProgressPercent(comp)
	assert.Equal(t, 0.0, progress, "Expected initial progress 0%%")

	// 半分注いだ（50%）
	comp.Progress.Current = 5
	progress = GetProgressPercent(comp)
	assert.Equal(t, 50.0, progress, "Expected progress 50%%")

	// 必要量に達した（100%）
	comp.Progress.Current = 10
	progress = GetProgressPercent(comp)
	assert.Equal(t, 100.0, progress, "Expected progress 100%%")
}

func TestActivityDoTurn(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	// 長い待機の敵接近チェックは位置を前提とするため、実際のアクターと同様に座標を与える
	world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	behavior := &WaitBehavior{}
	comp := NewActivity(gc.BehaviorWait, 3)

	// 待機は毎ターン 1 ずつ注ぐ純タイマー。Required 3 なので3ターンで完了する
	// 1ターン目
	err := behavior.DoTurn(comp, actor, world)
	require.NoError(t, err, "Unexpected error in turn 1")
	assert.Equal(t, 1, comp.Progress.Current, "Expected accumulated 1 after turn 1")
	assert.False(t, IsCompleted(comp), "Expected activity not to be completed after turn 1")

	// 2ターン目
	err = behavior.DoTurn(comp, actor, world)
	require.NoError(t, err, "Unexpected error in turn 2")
	assert.Equal(t, 2, comp.Progress.Current, "Expected accumulated 2 after turn 2")

	// 3ターン目（完了）
	err = behavior.DoTurn(comp, actor, world)
	require.NoError(t, err, "Unexpected error in turn 3")
	assert.Equal(t, 3, comp.Progress.Current, "Expected accumulated 3 after turn 3")
	assert.True(t, IsCompleted(comp), "Expected activity to be completed after turn 3")
}

func TestGetBehavior(t *testing.T) {
	t.Parallel()

	t.Run("登録済みBehaviorを取得できる", func(t *testing.T) {
		t.Parallel()
		behavior, err := GetBehavior(gc.BehaviorWait)
		require.NoError(t, err)
		assert.Equal(t, gc.BehaviorWait, behavior.Name())
	})

	t.Run("未登録Behaviorでエラーを返す", func(t *testing.T) {
		t.Parallel()
		_, err := GetBehavior(gc.BehaviorName("Unknown"))
		assert.Error(t, err)
	})
}

func TestNewActivity(t *testing.T) {
	t.Parallel()
	comp := NewActivity(gc.BehaviorWait, 0)
	assert.Equal(t, gc.BehaviorWait, comp.BehaviorName)
	assert.Equal(t, 0, comp.Progress.Max)
}

func TestGetProgressPercentEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("Required 0の場合は100%を返す", func(t *testing.T) {
		t.Parallel()
		comp := &gc.Activity{Progress: gc.IntPool{Max: 0}}
		assert.Equal(t, 100.0, GetProgressPercent(comp))
	})
}

func TestGetDisplayName(t *testing.T) {
	t.Parallel()

	t.Run("登録済みBehaviorの名前を返す", func(t *testing.T) {
		t.Parallel()
		comp := &gc.Activity{BehaviorName: gc.BehaviorWait}
		name := GetDisplayName(comp)
		assert.Equal(t, "Wait", name)
	})

	t.Run("未登録BehaviorはBehaviorName文字列を返す", func(t *testing.T) {
		t.Parallel()
		comp := &gc.Activity{BehaviorName: gc.BehaviorName("Unknown")}
		name := GetDisplayName(comp)
		assert.Equal(t, "Unknown", name)
	})
}

func TestIsActive(t *testing.T) {
	t.Parallel()

	t.Run("Running状態はアクティブ", func(t *testing.T) {
		t.Parallel()
		comp := &gc.Activity{State: gc.ActivityStateRunning}
		assert.True(t, IsActive(comp))
	})

	t.Run("Paused状態は非アクティブ", func(t *testing.T) {
		t.Parallel()
		comp := &gc.Activity{State: gc.ActivityStatePaused}
		assert.False(t, IsActive(comp))
	})

	t.Run("Completed状態は非アクティブ", func(t *testing.T) {
		t.Parallel()
		comp := &gc.Activity{State: gc.ActivityStateCompleted}
		assert.False(t, IsActive(comp))
	})
}

func TestIsCompleted_StateBased(t *testing.T) {
	t.Parallel()

	// 完了は State のみで判定する。残りターンという概念は廃止した
	running := &gc.Activity{State: gc.ActivityStateRunning}
	assert.False(t, IsCompleted(running), "Running は未完了")

	completed := &gc.Activity{State: gc.ActivityStateCompleted}
	assert.True(t, IsCompleted(completed), "Completed は完了")
}

func TestGetEntityMaxAP(t *testing.T) {
	t.Parallel()

	t.Run("TurnBasedを持つエンティティは最大APを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		actor := world.ECS.NewEntity()
		world.Components.TurnBased.Add(actor, &gc.TurnBased{AP: gc.IntPool{Max: 42}})

		ap, err := getEntityMaxAP(actor, world)
		require.NoError(t, err)
		assert.Equal(t, 42, ap)
	})

	t.Run("TurnBasedを持たないエンティティはエラーを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		actor := world.ECS.NewEntity()

		_, err := getEntityMaxAP(actor, world)
		require.ErrorIs(t, err, errNoTurnBased)
	})
}

func TestPerTurnAP(t *testing.T) {
	t.Parallel()

	t.Run("TurnBasedの最大APをそのまま返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		actor := world.ECS.NewEntity()
		world.Components.TurnBased.Add(actor, &gc.TurnBased{AP: gc.IntPool{Max: 7}})

		assert.Equal(t, 7, perTurnAP(actor, world))
	})

	t.Run("TurnBasedを持たない場合は最低1を返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		actor := world.ECS.NewEntity()

		assert.Equal(t, 1, perTurnAP(actor, world), "取得失敗時も進行が止まらないよう最低1を返す")
	})

	t.Run("最大APが0以下の場合は最低1を返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		actor := world.ECS.NewEntity()
		world.Components.TurnBased.Add(actor, &gc.TurnBased{AP: gc.IntPool{Max: 0}})

		assert.Equal(t, 1, perTurnAP(actor, world))
	})
}

func TestRequireDestination(t *testing.T) {
	t.Parallel()

	t.Run("PlaceParamsがあれば座標を返す", func(t *testing.T) {
		t.Parallel()
		comp := &gc.Activity{Params: &gc.PlaceParams{
			Destination: gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 7}},
		}}

		coord, err := requireDestination(comp)
		require.NoError(t, err)
		assert.Equal(t, plane.Coord[consts.Tile]{X: 3, Y: 7}, coord)
	})

	t.Run("PlaceParamsが無ければエラーを返す", func(t *testing.T) {
		t.Parallel()
		comp := &gc.Activity{}

		_, err := requireDestination(comp)
		assert.ErrorIs(t, err, ErrParamsTypeMismatch)
	})
}

func TestResume(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		comp    *gc.Activity
		wantErr string
	}{
		{
			name:    "再開できない振る舞いは一時停止中でもエラーを返す",
			comp:    &gc.Activity{BehaviorName: gc.BehaviorDisassemble, State: gc.ActivityStatePaused, CancelReason: "テスト中断"},
			wantErr: "activity 'Disassemble' cannot be resumed",
		},
		{
			name:    "再開できる振る舞いでも一時停止中でなければエラーを返す",
			comp:    &gc.Activity{BehaviorName: gc.BehaviorRest, State: gc.ActivityStateRunning, CancelReason: "テスト中断"},
			wantErr: "activity 'Rest' cannot be resumed",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			before := *tt.comp

			err := Resume(tt.comp)

			require.Error(t, err)
			assert.Equal(t, tt.wantErr, err.Error())
			assert.Equal(t, before, *tt.comp, "再開できなければ状態も中断理由も変えない")
		})
	}
}
