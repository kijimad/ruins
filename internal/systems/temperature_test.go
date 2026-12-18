package systems

import (
	"math"
	"strconv"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// coldDungeonName は基本気温0度のテスト用ダンジョン定義名。raw の dungeons の行の id。
const coldDungeonName = "dead_forest"

// setStage は現ステージを切り替え、生成時と同じく基本気温を StageField へ写す。
// 気温計算は StageField.BaseTemp を読むので、テストでも生成の手順を再現する
func setStage(world w.World, key gc.StageKey) {
	query.GetDungeon(world).CurrentStage = key
	query.EnsureStageField(world, key).BaseTemp = dungeon.BaseTemperatureFor(world.Resources.RawMaster, key.Name)
}

func TestCalcBodyTempRate_適温を下回った分に比例して下がる(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		effectiveTemp int
		expected      float64
	}{
		{"極寒(-50度)は適温から62度下で0.124下がる", -50, -0.124},
		{"0度は適温から12度下で0.024下がる", 0, -0.024},
		{"10度は適温から2度下で0.004下がる", 10, -0.004},
		{"11度は適温から1度下で0.002下がる", 11, -0.002},
		{"適温の12度では下がらない", 12, 0},
		{"適温より暑くても下がらない", 40, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			result := calcBodyTempRate(tt.effectiveTemp)
			assert.InDelta(t, tt.expected, result, 1e-9)
		})
	}
}

func TestUpdateTemperatureConditions(t *testing.T) {
	t.Parallel()

	t.Run("体温が正常帯なら状態が回復する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		hs := &gc.HealthStatus{}
		hs.Parts[gc.BodyPartWholeBody].SetCondition(gc.HealthCondition{
			Type:  gc.ConditionType("hypothermia"),
			Timer: 50,
		})

		updateTemperatureConditions(world, hs, false, 100)

		cond := hs.Parts[gc.BodyPartWholeBody].GetCondition(gc.ConditionType("hypothermia"))
		require.NotNil(t, cond)
		assert.InDelta(t, 50-0.25/float64(consts.Minute), cond.Timer, 1e-9, "1分に0.25の回復の1ターンぶん")
	})

	t.Run("体温が正常帯を下回ると低体温タイマーが増加", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		hs := &gc.HealthStatus{BodyTempOffset: -3.0}

		updateTemperatureConditions(world, hs, false, 100)

		cond := hs.Parts[gc.BodyPartWholeBody].GetCondition(gc.ConditionType("hypothermia"))
		require.NotNil(t, cond)
		assert.InDelta(t, 0.5/float64(consts.Minute), cond.Timer, 1e-9, "1分に、帯の縁0.25に超過1°Cぶん0.25を足した進みの1ターンぶん")
	})

	t.Run("超過が深いほど速く進み上限で頭打ちになる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		shallow := &gc.HealthStatus{BodyTempOffset: -2.5}
		deep := &gc.HealthStatus{BodyTempOffset: -5.0}

		updateTemperatureConditions(world, shallow, false, 100)
		updateTemperatureConditions(world, deep, false, 100)

		shallowTimer := shallow.Parts[gc.BodyPartWholeBody].GetCondition(gc.ConditionType("hypothermia")).Timer
		deepTimer := deep.Parts[gc.BodyPartWholeBody].GetCondition(gc.ConditionType("hypothermia")).Timer
		assert.Less(t, shallowTimer, deepTimer)
		assert.InDelta(t, 1.0/float64(consts.Minute), deepTimer, 1e-9, "超過3°Cで1分の上限1.0に達する")
	})

	t.Run("Severity変化時にtrueを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		hs := &gc.HealthStatus{BodyTempOffset: -3.0}
		hs.Parts[gc.BodyPartWholeBody].SetCondition(gc.HealthCondition{
			Type:     gc.ConditionType("hypothermia"),
			Severity: gc.SeverityNone,
			Timer:    24.75,
		})

		hasChange := updateTemperatureConditions(world, hs, false, 100)
		assert.True(t, hasChange)
	})

	t.Run("Severity変化がない場合はfalseを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		hs := &gc.HealthStatus{}

		hasChange := updateTemperatureConditions(world, hs, false, 100)
		assert.False(t, hasChange)
	})
}

func TestTemperatureSystem_Update(t *testing.T) {
	t.Parallel()

	t.Run("ダンジョンが設定されていない場合はエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		query.SetDungeon(world, nil)

		sys := &TemperatureSystem{}
		err := sys.Update(world)

		assert.Error(t, err)
	})

	t.Run("寒い環境で体温が下がり続けると低体温に至る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		setStage(world, gc.NewDungeonStage(coldDungeonName, 1)) // 基本気温0度

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
		require.NoError(t, err)

		sys := &TemperatureSystem{}
		require.NoError(t, sys.Update(world))

		// まず体温が下がり、正常帯の内は状態が付かない
		hs := world.Components.HealthStatus.Get(player)
		assert.Negative(t, hs.BodyTempOffset)
		assert.Nil(t, hs.Parts[gc.BodyPartWholeBody].GetCondition(gc.ConditionType("hypothermia")), "正常帯の内はタイマーが進まない")

		// 冷やし続けると正常帯を割って低体温が付く。正常帯の幅を1ターンの冷え方で割ったターン数で付く
		ambient, err := query.AmbientTemperatureAt(world, 0, 0)
		require.NoError(t, err)
		rate := calcBodyTempRate(ambient+query.EffectiveInsulation(world, player, query.TileEnvironmentAt(world, 0, 0)).Cold) / float64(consts.Minute)
		require.Negative(t, rate)
		var cond *gc.HealthCondition
		for range int(math.Ceil(bodyTempColdBand/-rate)) + 1 {
			require.NoError(t, sys.Update(world))
			if cond = hs.Parts[gc.BodyPartWholeBody].GetCondition(gc.ConditionType("hypothermia")); cond != nil {
				break
			}
		}
		require.NotNil(t, cond)
		assert.Greater(t, cond.Timer, 0.0)
	})

	t.Run("敵は環境温度で冷えず凍死しない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		setStage(world, gc.NewDungeonStage(coldDungeonName, 1)) // 基本気温0度

		// FactionAlly を持たない敵。HealthStatus と GridElement は持つが体温の生存機構の対象外
		enemy := world.ECS.NewEntity()
		world.Components.HealthStatus.Add(enemy, &gc.HealthStatus{})
		world.Components.GridElement.Add(enemy, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}})

		sys := &TemperatureSystem{}
		for range 30 {
			require.NoError(t, sys.Update(world))
		}

		hs := world.Components.HealthStatus.Get(enemy)
		assert.Zero(t, hs.BodyTempOffset, "敵は環境で冷えず体温オフセットが動かない")
		assert.Nil(t, hs.Parts[gc.BodyPartWholeBody].GetCondition(gc.ConditionType("hypothermia")), "敵は低体温にならない")
	})

	t.Run("存在しないダンジョン名の場合はエラーなし", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		setStage(world, gc.NewDungeonStage("存在しないダンジョン", 1))

		sys := &TemperatureSystem{}
		err := sys.Update(world)

		assert.NoError(t, err)
	})
}

func TestTemperatureSystem_Update_熱源のそばは体温の低下が緩む(t *testing.T) {
	t.Parallel()

	run := func(withBonfire bool) float64 {
		world := testutil.InitTestWorld(t)
		setStage(world, gc.NewDungeonStage(coldDungeonName, 1))
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
		require.NoError(t, err)
		if withBonfire {
			// プレイヤーの隣に焚き火。raw の heatSource から熱源になる
			hearth1, err := lifecycle.SpawnProp(world, "hearth", 6, 5)
			require.NoError(t, err)
			world.Components.EnergyStore.Get(hearth1).Amount = 60
			world.Components.Switch.Get(hearth1).On = true
		}
		sys := &TemperatureSystem{}
		for range 10 {
			require.NoError(t, sys.Update(world))
		}
		return world.Components.HealthStatus.Get(player).BodyTempOffset
	}

	withFire := run(true)
	without := run(false)
	assert.Greater(t, withFire, without, "熱源のそばは体温の低下が緩む")
}

func TestBodyTempRate_寒い環境では負になる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	setStage(world, gc.NewDungeonStage(coldDungeonName, 1))
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
	require.NoError(t, err)

	assert.Negative(t, bodyTempRate(world, player), "寒い環境では体温が下降する")
}

func TestBodyTempRate_冷えた体は熱源のそばで温まる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	setStage(world, gc.NewDungeonStage(coldDungeonName, 1))
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	world.Components.HealthStatus.Get(player).BodyTempOffset = -3.0

	// 環境の冷えを上回る暖かさになるよう焚き火を2つ隣接させる
	hearth2, err := lifecycle.SpawnProp(world, "hearth", 6, 5)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(hearth2).Amount = 60
	world.Components.Switch.Get(hearth2).On = true
	hearth3, err := lifecycle.SpawnProp(world, "hearth", 4, 5)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(hearth3).Amount = 60
	world.Components.Switch.Get(hearth3).On = true

	assert.Positive(t, bodyTempRate(world, player), "熱源の暖かさが冷えを上回れば体温が上昇する")
}

func TestBodyTempRate_平熱以上では熱源が効かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	setStage(world, gc.NewDungeonStage("debug_town", 1))
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	hearth4, err := lifecycle.SpawnProp(world, "hearth", 6, 5)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(hearth4).Amount = 60
	world.Components.Switch.Get(hearth4).On = true

	assert.Zero(t, bodyTempRate(world, player), "平熱の体は熱源で温まらない")
}

func TestBodyTempRate_外因が無ければ平熱へ戻る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	setStage(world, gc.NewDungeonStage("debug_town", 1))
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	hs := world.Components.HealthStatus.Get(player)

	hs.BodyTempOffset = -1.0
	assert.InDelta(t, 0.1, bodyTempRate(world, player), 1e-9, "冷えていれば平熱へ向けて上がる")

	hs.BodyTempOffset = -0.01
	assert.InDelta(t, 0.01*float64(consts.Minute), bodyTempRate(world, player), 1e-9, "残りが小さければ、1ターンぶんで平熱ちょうどに着く1分の量にする")
}

func TestTemperatureSystem_重症低体温はHPを削る(t *testing.T) {
	t.Parallel()

	// Timer を 100 にすると1ターンの体温変動後も必ず Severe に留まるので、環境に依らず判定できる。
	setHypothermiaTimer := func(hs *gc.HealthStatus, timer float64) {
		hs.Parts[gc.BodyPartWholeBody].SetCondition(gc.HealthCondition{
			Type:     gc.ConditionType("hypothermia"),
			Severity: gc.TimerToSeverity(timer),
			Timer:    timer,
		})
	}

	t.Run("重症の低体温は失血でHPを削る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
		require.NoError(t, err)
		setHypothermiaTimer(world.Components.HealthStatus.Get(player), 100)
		hpBefore := world.Components.HP.Get(player).Current

		// 低体温は直接でなく血液量を下げて殺す。適用は ConditionSystem
		require.NoError(t, (&ConditionSystem{}).Update(world))

		assert.Less(t, world.Components.HP.Get(player).Current, hpBefore, "重症の低体温は失血で HP を削る")
	})

	t.Run("中度では減らない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
		require.NoError(t, err)
		setHypothermiaTimer(world.Components.HealthStatus.Get(player), 60)
		hpBefore := world.Components.HP.Get(player).Current

		require.NoError(t, (&ConditionSystem{}).Update(world))

		assert.Equal(t, hpBefore, world.Components.HP.Get(player).Current, "中度は血液量を下げないので削られない")
	})
}

// TestCalcBodyTempRate_公開ラッパーは内部計算に委譲する は、バランス導出用に公開された
// CalcBodyTempRate が非公開の calcBodyTempRate と同じ値を返すことを固定する。
// 閾値ごとの分岐網羅は TestCalcBodyTempRate_閾値ごとの変化量を固定する が担うので、
// ここでは委譲の契約を示す代表値のみを使う。
func TestCalcBodyTempRate_公開ラッパーは内部計算に委譲する(t *testing.T) {
	t.Parallel()

	for _, effectiveTemp := range []int{-100, 5} {
		t.Run(strconv.Itoa(effectiveTemp), func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, calcBodyTempRate(effectiveTemp), CalcBodyTempRate(effectiveTemp))
		})
	}
}

func TestGetWorseningMessage(t *testing.T) {
	t.Parallel()

	t.Run("Noneは空", func(t *testing.T) {
		t.Parallel()
		assert.Empty(t, getWorseningMessage(gc.SeverityNone))
	})

	t.Run("Minor以上は非空", func(t *testing.T) {
		t.Parallel()
		for _, sev := range []gc.Severity{gc.SeverityMinor, gc.SeverityMedium, gc.SeveritySevere} {
			assert.NotEmpty(t, getWorseningMessage(sev))
		}
	})
}

func TestGetRecoveryMessage(t *testing.T) {
	t.Parallel()

	t.Run("Severeは空", func(t *testing.T) {
		t.Parallel()
		assert.Empty(t, getRecoveryMessage(gc.SeveritySevere))
	})

	t.Run("Minor・Mediumは非空", func(t *testing.T) {
		t.Parallel()
		for _, sev := range []gc.Severity{gc.SeverityMinor, gc.SeverityMedium} {
			assert.NotEmpty(t, getRecoveryMessage(sev))
		}
	})

	t.Run("Noneは低体温が消えたことを告げる非空メッセージ", func(t *testing.T) {
		t.Parallel()
		assert.NotEmpty(t, getRecoveryMessage(gc.SeverityNone))
	})
}

func TestLogTemperatureChange(t *testing.T) {
	t.Parallel()

	t.Run("悪化でメッセージがあればログを1件出す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		logTemperatureChange(world, gc.SeverityMinor, gc.SeverityNone)
		assert.Equal(t, 1, query.GetGameLog(world).Count())
	})

	t.Run("回復方向でメッセージがあればログを出す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		logTemperatureChange(world, gc.SeverityNone, gc.SeverityMinor)
		assert.Equal(t, 1, query.GetGameLog(world).Count())
	})

	t.Run("回復メッセージが空ならログを出さない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		// current <= prev のとき回復メッセージを見る。Severe は回復メッセージが空なのでログを出さない
		logTemperatureChange(world, gc.SeveritySevere, gc.SeveritySevere)
		assert.Equal(t, 0, query.GetGameLog(world).Count())
	})
}

func TestSurvival_デバッグの無敵ではターンの終わりにプレイヤーの体温と空腹と疲労が満ちている(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t, testutil.WithUI())
	setStage(world, gc.NewDungeonStage(coldDungeonName, 1))
	world.Resources.Config.DebugInvincible = true
	var err error
	world.Schedule, world.Drawing, err = NewSchedule(world)
	require.NoError(t, err)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
	require.NoError(t, err)

	for range 50 {
		progressTurnHunger(world)
		progressTurnFatigue(world)
		require.NoError(t, world.Schedule.Run(world, w.PassTurnEnd))
		query.GetTurnState(world).TurnNumber++
	}
	hunger := world.Components.Hunger.Get(player)
	assert.Zero(t, world.Components.HealthStatus.Get(player).BodyTempOffset)
	assert.Equal(t, hunger.Max, hunger.Current)
	assert.Zero(t, world.Components.Fatigue.Get(player).Current)
}
