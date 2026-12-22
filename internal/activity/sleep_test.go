package activity

import (
	"testing"

	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/i18n"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// makeSleepableWarm はテスト世界を入眠可能な適温にする。Validate の温度ゲートを通すため、
// 現ステージの基本気温を適温帯に収め、時刻を春の夜明けに固定する
func makeSleepableWarm(world w.World) {
	query.GetGameTime(world).TotalTurns = 0
	query.EnsureStageField(world, query.GetDungeon(world).CurrentStage).BaseTemp = 10
}

func TestSleepBehavior_疲れていないと眠れない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	world.Components.Fatigue.Add(actor, &gc.Fatigue{Current: 0, Max: 2000})

	result, err := Execute(NewSleepActivity(), actor, world)
	require.NoError(t, err, "入眠拒否はユーザエラーで err にはならない")
	assert.False(t, result.Success, "快調では入眠できない")
	assert.False(t, world.Components.Sleeping.Has(actor), "Sleeping は付かない")
}

func TestSleepBehavior_入眠するとSleepingが付く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	// 疲労段階を Tired にして眠れるようにする
	world.Components.Fatigue.Add(actor, &gc.Fatigue{Current: 1200, Max: 2000})
	makeSleepableWarm(world)

	result, err := Execute(NewSleepActivity(), actor, world)
	require.NoError(t, err)
	require.True(t, result.Success, "入眠できる")
	assert.True(t, world.Components.Sleeping.Has(actor), "入眠で Sleeping が付く")
}

func TestSleepBehavior_普通の疲労でも眠れる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	// Normal 段階。30〜50% の比率。Rested だけが弾かれるので Normal は眠れる
	world.Components.Fatigue.Add(actor, &gc.Fatigue{Current: 800, Max: 2000})
	require.Equal(t, rawschema.FatigueStageIdNormal, world.Components.Fatigue.Get(actor).GetLevel(world.Resources.NeedDefs), "前提: Normal 段階")
	makeSleepableWarm(world)

	result, err := Execute(NewSleepActivity(), actor, world)
	require.NoError(t, err)
	assert.True(t, result.Success, "普通の疲労でも眠れる")
	assert.True(t, world.Components.Sleeping.Has(actor), "Sleeping が付く")
}

func TestSleepBehavior_足元の寝具品質を写す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	world.Components.Fatigue.Add(actor, &gc.Fatigue{Current: 1200, Max: 2000})

	bed := world.ECS.NewEntity()
	world.Components.GridElement.Add(bed, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	world.Components.Bedding.Add(bed, &gc.Bedding{Quality: 150})
	makeSleepableWarm(world)

	_, err := Execute(NewSleepActivity(), actor, world)
	require.NoError(t, err)
	assert.Equal(t, consts.Percent(150), world.Components.Sleeping.Get(actor).Quality,
		"足元の寝具の Quality を写す")
}

func TestSleepBehavior_中断すると起床処理が走り理由が記録される(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	world.Components.Fatigue.Add(actor, &gc.Fatigue{Current: 1200, Max: 2000})
	// 入眠時は満腹にして眠れるようにする。飢餓は Validate では見ず DoTurn で中断する
	world.Components.Hunger.Add(actor, &gc.Hunger{Current: 400, Max: 500})
	makeSleepableWarm(world)

	result, err := Execute(NewSleepActivity(), actor, world)
	require.NoError(t, err)
	require.True(t, result.Success, "入眠できる")
	require.True(t, world.Components.Sleeping.Has(actor), "入眠で Sleeping が付く")

	// 眠っている間に飢餓へ落とし、次の継続ステップで DoTurn が自ら中断する状況を作る
	world.Components.Hunger.Get(actor).Current = 0
	require.NoError(t, stepActivity(actor, world))

	assert.False(t, world.Components.Sleeping.Has(actor), "中断で Sleeping が外れる。起床処理が走った証跡")
	last := GetLastResult(actor, world)
	require.NotNil(t, last)
	assert.Equal(t, gc.ActivityStateCanceled, last.State, "結果は中断")
	assert.Equal(t, "woke up from hunger", last.Message, "中断理由が記録される")
}

func TestSleepBehavior_Finish_プレイヤーは起床メッセージが出る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	world.Components.Player.Add(actor, &gc.Player{})
	world.Components.Sleeping.Add(actor, &gc.Sleeping{Quality: consts.PercentBase})

	sb := &SleepBehavior{}
	require.NoError(t, sb.Finish(&gc.Activity{}, actor, world))

	assert.False(t, world.Components.Sleeping.Has(actor), "起床でSleepingが外れる")

	store := query.GetGameLog(world)
	recent := store.GetRecent(1)
	require.Len(t, recent, 1)
	assert.Contains(t, recent[0], "refreshed")
}

func TestSleepBehavior_Finish_プレイヤー以外はメッセージが出ない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity() // Playerコンポーネントなし
	world.Components.Sleeping.Add(actor, &gc.Sleeping{Quality: consts.PercentBase})

	sb := &SleepBehavior{}
	require.NoError(t, sb.Finish(&gc.Activity{}, actor, world))

	assert.False(t, world.Components.Sleeping.Has(actor), "起床でSleepingが外れる")

	store := query.GetGameLog(world)
	assert.Empty(t, store.GetRecent(1), "プレイヤー以外は起床ログを出さない")
}

func TestSleepBehavior_Finish_Sleepingがなくてもpanicしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity() // Sleepingを付けていない

	sb := &SleepBehavior{}
	require.NoError(t, sb.Finish(&gc.Activity{}, actor, world))
}

func TestSleepBehavior_Canceled_プレイヤーは中断理由がログに出る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	world.Components.Player.Add(actor, &gc.Player{})
	world.Components.Sleeping.Add(actor, &gc.Sleeping{Quality: consts.PercentBase})

	sb := &SleepBehavior{}
	comp := &gc.Activity{CancelReason: "woke up from the cold"}
	require.NoError(t, sb.Canceled(comp, actor, world))

	assert.False(t, world.Components.Sleeping.Has(actor), "中断でSleepingが外れる")

	store := query.GetGameLog(world)
	recent := store.GetRecent(1)
	require.Len(t, recent, 1)
	assert.Contains(t, recent[0], "Sleep interrupted")
}

func TestSleepBehavior_Canceled_プレイヤー以外はメッセージが出ない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity() // Playerコンポーネントなし
	world.Components.Sleeping.Add(actor, &gc.Sleeping{Quality: consts.PercentBase})

	sb := &SleepBehavior{}
	comp := &gc.Activity{CancelReason: "woke up from the cold"}
	require.NoError(t, sb.Canceled(comp, actor, world))

	assert.False(t, world.Components.Sleeping.Has(actor), "中断でSleepingが外れる")

	store := query.GetGameLog(world)
	assert.Empty(t, store.GetRecent(1), "プレイヤー以外は中断ログを出さない")
}

func TestSleepBehavior_Canceled_Sleepingがなくてもpanicしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity() // Sleepingを付けていない
	world.Components.Player.Add(actor, &gc.Player{})

	sb := &SleepBehavior{}
	comp := &gc.Activity{CancelReason: "woke up from the cold"}
	require.NoError(t, sb.Canceled(comp, actor, world))
}

func TestHasActiveHypothermia(t *testing.T) {
	t.Parallel()

	t.Run("HealthStatusがなければfalse", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		actor := world.ECS.NewEntity()

		assert.False(t, hasActiveHypothermia(actor, world))
	})

	t.Run("低体温の不調がなければfalse", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		actor := world.ECS.NewEntity()
		world.Components.HealthStatus.Add(actor, &gc.HealthStatus{})

		assert.False(t, hasActiveHypothermia(actor, world))
	})

	t.Run("低体温だがTimerが閾値未満ならfalse", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		actor := world.ECS.NewEntity()
		hs := &gc.HealthStatus{}
		hs.Parts[gc.BodyPartWholeBody].SetCondition(gc.HealthCondition{
			Type:  gc.ConditionType("hypothermia"),
			Timer: 24,
		})
		world.Components.HealthStatus.Add(actor, hs)

		assert.False(t, hasActiveHypothermia(actor, world), "IsActiveの閾値25未満は発症扱いしない")
	})

	t.Run("低体温がIsActiveの閾値以上ならtrue", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		actor := world.ECS.NewEntity()
		hs := &gc.HealthStatus{}
		hs.Parts[gc.BodyPartWholeBody].SetCondition(gc.HealthCondition{
			Type:  gc.ConditionType("hypothermia"),
			Timer: 25,
		})
		world.Components.HealthStatus.Add(actor, hs)

		assert.True(t, hasActiveHypothermia(actor, world))
	})
}

func TestSleepBehavior_DoTurn_低体温が発症すると起床して中断理由が記録される(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	// IsAreaSafe は GridElement が無いと不在扱いで安全と判定しないため、周辺に敵のいない座標を与える
	world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	world.Components.Fatigue.Add(actor, &gc.Fatigue{Current: 1000, Max: 2000})
	hs := &gc.HealthStatus{}
	hs.Parts[gc.BodyPartWholeBody].SetCondition(gc.HealthCondition{
		Type:  gc.ConditionType("hypothermia"),
		Timer: 30,
	})
	world.Components.HealthStatus.Add(actor, hs)

	sb := &SleepBehavior{}
	comp := &gc.Activity{BehaviorName: gc.BehaviorSleep, State: gc.ActivityStateRunning}
	require.NoError(t, sb.DoTurn(comp, actor, world))

	assert.Equal(t, gc.ActivityStateCanceled, comp.State)
	assert.Equal(t, i18n.Msgid("woke up from the cold"), comp.CancelReason)
}

func TestSleepBehavior_DoTurn_敵が近いと起床して中断理由が記録される(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "fireball")
	require.NoError(t, err)
	// SpawnPlayerが既にFatigueを付けているので、上書きでなく既存コンポーネントの値を変える
	world.Components.Fatigue.Get(actor).Current = 1000

	sb := &SleepBehavior{}
	comp := &gc.Activity{BehaviorName: gc.BehaviorSleep, State: gc.ActivityStateRunning}
	require.NoError(t, sb.DoTurn(comp, actor, world))

	assert.Equal(t, gc.ActivityStateCanceled, comp.State)
	assert.Equal(t, i18n.Msgid("sleep interrupted because enemies are nearby"), comp.CancelReason)
}

func TestSleepBehavior_DoTurn_疲労が尽きると完了する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	world.Components.Fatigue.Add(actor, &gc.Fatigue{Current: 0, Max: 2000})

	sb := &SleepBehavior{}
	comp := &gc.Activity{BehaviorName: gc.BehaviorSleep, State: gc.ActivityStateRunning}
	require.NoError(t, sb.DoTurn(comp, actor, world))

	assert.Equal(t, gc.ActivityStateCompleted, comp.State)
}

func TestSleepBehavior_DoTurn_疲労が残っていれば眠り続ける(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
	world.Components.Fatigue.Add(actor, &gc.Fatigue{Current: 500, Max: 2000})

	sb := &SleepBehavior{}
	comp := &gc.Activity{BehaviorName: gc.BehaviorSleep, State: gc.ActivityStateRunning}
	require.NoError(t, sb.DoTurn(comp, actor, world))

	assert.Equal(t, gc.ActivityStateRunning, comp.State, "疲労が残っていれば中断も完了もしない")
}

func TestSleepBehavior_Info_中断した睡眠は再開せず新しく眠り直す(t *testing.T) {
	t.Parallel()

	assert.False(t, (&SleepBehavior{}).Info().Resumable)
}

func TestSleepBehavior_Validate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		setup   func(t *testing.T, world w.World, player ecs.Entity)
		wantMsg i18n.Msgid
	}{
		{name: "疲れていなければ疲労を理由に断る", setup: func(_ *testing.T, world w.World, player ecs.Entity) {
			makeSleepableWarm(world)
			*world.Components.Fatigue.Get(player) = gc.Fatigue{Current: 0, Max: 2000}
		}, wantMsg: "Not tired enough to sleep."},
		{name: "寒すぎれば気温を理由に断る", setup: func(_ *testing.T, world w.World, player ecs.Entity) {
			*world.Components.Fatigue.Get(player) = gc.Fatigue{Current: 1200, Max: 2000}
			query.GetGameTime(world).TotalTurns = 0
			query.EnsureStageField(world, query.GetDungeon(world).CurrentStage).BaseTemp = -60
		}, wantMsg: "Too cold or hot to sleep."},
		{name: "寒くて疲れてもいなければ疲労を先に理由にする", setup: func(_ *testing.T, world w.World, player ecs.Entity) {
			query.GetGameTime(world).TotalTurns = 0
			query.EnsureStageField(world, query.GetDungeon(world).CurrentStage).BaseTemp = -60
			*world.Components.Fatigue.Get(player) = gc.Fatigue{Current: 0, Max: 2000}
		}, wantMsg: "Not tired enough to sleep."},
		{name: "敵が近ければ安全を理由に断る", setup: func(t *testing.T, world w.World, player ecs.Entity) {
			t.Helper()
			*world.Components.Fatigue.Get(player) = gc.Fatigue{Current: 1200, Max: 2000}
			makeSleepableWarm(world)
			_, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "fireball")
			require.NoError(t, err)
		}, wantMsg: "Cannot sleep because enemies are nearby."},
		{name: "寒くて敵も近ければ気温を先に理由にする", setup: func(t *testing.T, world w.World, player ecs.Entity) {
			t.Helper()
			*world.Components.Fatigue.Get(player) = gc.Fatigue{Current: 1200, Max: 2000}
			query.GetGameTime(world).TotalTurns = 0
			query.EnsureStageField(world, query.GetDungeon(world).CurrentStage).BaseTemp = -60
			_, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "fireball")
			require.NoError(t, err)
		}, wantMsg: "Too cold or hot to sleep."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
			require.NoError(t, err)
			tt.setup(t, world, player)

			err = (&SleepBehavior{}).Validate(NewSleepActivity(), player, world)
			var userErr *UserError
			require.ErrorAs(t, err, &userErr, "理由は UserError で返す")
			assert.Equal(t, query.T(world, tt.wantMsg), userErr.Msg)
		})
	}
}

func TestSleepBehavior_Validate_疲れていて適温で安全なら眠れる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	*world.Components.Fatigue.Get(player) = gc.Fatigue{Current: 1200, Max: 2000}
	makeSleepableWarm(world)

	assert.NoError(t, (&SleepBehavior{}).Validate(NewSleepActivity(), player, world))
}

func TestRestedRatio(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		fatigue *gc.Fatigue
		want    float64
	}{
		{name: "疲労を持たない者は0", fatigue: nil, want: 0},
		{name: "上限が0なら疲労が無いものとして1", fatigue: &gc.Fatigue{Current: 0, Max: 0}, want: 1},
		{name: "疲労が無ければ1", fatigue: &gc.Fatigue{Current: 0, Max: 2000}, want: 1},
		{name: "疲労が上限の4分の1なら0.75", fatigue: &gc.Fatigue{Current: 500, Max: 2000}, want: 0.75},
		{name: "疲労が上限に達していれば0", fatigue: &gc.Fatigue{Current: 2000, Max: 2000}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			actor := world.ECS.NewEntity()
			if tt.fatigue != nil {
				world.Components.Fatigue.Add(actor, tt.fatigue)
			}
			assert.InDelta(t, tt.want, restedRatio(actor, world), 1e-9)
		})
	}
}
