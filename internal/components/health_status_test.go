package components

import (
	"testing"

	"github.com/kijimaD/ruins/internal/i18n"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSeverity_String(t *testing.T) {
	t.Parallel()

	tests := []struct {
		s    Severity
		want i18n.Msgid
	}{
		{SeverityNone, ""},
		{SeverityMinor, "Minor"},
		{SeverityMedium, "Medium"},
		{SeveritySevere, "Severe"},
	}
	for _, tt := range tests {
		t.Run(string(tt.want), func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.s.Name())
		})
	}
}

func TestSeverity_String_Panic(t *testing.T) {
	t.Parallel()
	assert.Panics(t, func() {
		_ = Severity(99).Name()
	})
}

func TestStatType_String(t *testing.T) {
	t.Parallel()

	tests := []struct {
		st   StatType
		want string
	}{
		{StatVitality, "Vitality"},
		{StatStrength, "Strength"},
		{StatSensation, "Sensation"},
		{StatDexterity, "Dexterity"},
		{StatAgility, "Agility"},
		{StatDefense, "Defense"},
		{StatType("Unknown"), "Unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.st.String())
		})
	}
}

func TestTimerToSeverity(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		timer float64
		want  Severity
	}{
		{"0はNone", 0, SeverityNone},
		{"24.9はNone", 24.9, SeverityNone},
		{"25はMinor", 25, SeverityMinor},
		{"49.9はMinor", 49.9, SeverityMinor},
		{"50はMedium", 50, SeverityMedium},
		{"74.9はMedium", 74.9, SeverityMedium},
		{"75はSevere", 75, SeveritySevere},
		{"100はSevere", 100, SeveritySevere},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, TimerToSeverity(tt.timer))
		})
	}
}

func TestHealthCondition_UpdateTimer(t *testing.T) {
	t.Parallel()

	t.Run("悪化してSeverityが変わる", func(t *testing.T) {
		t.Parallel()
		hc := &HealthCondition{Type: ConditionType("hypothermia"), Timer: 20}
		prev, current := hc.UpdateTimer(10)
		assert.Equal(t, SeverityNone, prev)
		assert.Equal(t, SeverityMinor, current)
		assert.InDelta(t, 30.0, hc.Timer, 0.001)
	})

	t.Run("回復してSeverityが変わる", func(t *testing.T) {
		t.Parallel()
		hc := &HealthCondition{Type: ConditionType("hypothermia"), Timer: 30, Severity: SeverityMinor}
		prev, current := hc.UpdateTimer(-10)
		assert.Equal(t, SeverityMinor, prev)
		assert.Equal(t, SeverityNone, current)
	})

	t.Run("タイマーは0未満にならない", func(t *testing.T) {
		t.Parallel()
		hc := &HealthCondition{Type: ConditionType("hypothermia"), Timer: 5}
		hc.UpdateTimer(-20)
		assert.InDelta(t, 0.0, hc.Timer, 0.001)
	})

	t.Run("タイマーは100を超えない", func(t *testing.T) {
		t.Parallel()
		hc := &HealthCondition{Type: ConditionType("hypothermia"), Timer: 95}
		hc.UpdateTimer(20)
		assert.InDelta(t, 100.0, hc.Timer, 0.001)
	})
}

func TestHealthCondition_IsActive(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		timer  float64
		active bool
	}{
		{"Timer=0は非アクティブ", 0, false},
		{"Timer=24.9は非アクティブ", 24.9, false},
		{"Timer=25はアクティブ", 25, true},
		{"Timer=100はアクティブ", 100, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			hc := &HealthCondition{Timer: tt.timer}
			assert.Equal(t, tt.active, hc.IsActive())
		})
	}
}

func TestBodyPartHealth_SetCondition(t *testing.T) {
	t.Parallel()

	t.Run("新規追加", func(t *testing.T) {
		t.Parallel()
		bph := &BodyPartHealth{}
		bph.SetCondition(HealthCondition{Type: ConditionType("hypothermia"), Timer: 30})
		require.Len(t, bph.Conditions, 1)
		assert.InDelta(t, 30.0, bph.Conditions[0].Timer, 0.001)
	})

	t.Run("同種の状態は上書き", func(t *testing.T) {
		t.Parallel()
		bph := &BodyPartHealth{}
		bph.SetCondition(HealthCondition{Type: ConditionType("hypothermia"), Severity: SeverityMinor})
		bph.SetCondition(HealthCondition{Type: ConditionType("hypothermia"), Severity: SeveritySevere})
		require.Len(t, bph.Conditions, 1)
		assert.Equal(t, SeveritySevere, bph.Conditions[0].Severity)
	})
}

func TestBodyPartHealth_AddCondition(t *testing.T) {
	t.Parallel()

	// AddCondition は同種でも上書きせず積む。独立した傷を重ねる用途
	bph := &BodyPartHealth{}
	bph.AddCondition(HealthCondition{Type: ConditionType("laceration"), Timer: 40})
	bph.AddCondition(HealthCondition{Type: ConditionType("laceration"), Timer: 30})
	assert.Len(t, bph.Conditions, 2, "同種でも上書きせず積む")
	assert.Equal(t, 2, bph.CountConditions(ConditionType("laceration")))
	assert.Equal(t, 0, bph.CountConditions(ConditionType("fracture")))
}

func TestBodyPartHealth_RemoveCondition(t *testing.T) {
	t.Parallel()

	t.Run("存在する状態を削除", func(t *testing.T) {
		t.Parallel()
		bph := &BodyPartHealth{
			Conditions: []HealthCondition{
				{Type: ConditionType("hypothermia")},
				{Type: ConditionType("test")},
			},
		}
		bph.RemoveCondition(ConditionType("hypothermia"))
		require.Len(t, bph.Conditions, 1)
		assert.Equal(t, ConditionType("test"), bph.Conditions[0].Type)
	})

	t.Run("存在しない状態の削除は何もしない", func(t *testing.T) {
		t.Parallel()
		bph := &BodyPartHealth{}
		bph.RemoveCondition(ConditionType("hypothermia"))
		assert.Empty(t, bph.Conditions)
	})
}

func TestBodyPartHealth_GetCondition(t *testing.T) {
	t.Parallel()

	bph := &BodyPartHealth{
		Conditions: []HealthCondition{
			{Type: ConditionType("hypothermia"), Timer: 50},
		},
	}

	cond := bph.GetCondition(ConditionType("hypothermia"))
	require.NotNil(t, cond)
	assert.InDelta(t, 50.0, cond.Timer, 0.001)

	assert.Nil(t, bph.GetCondition(ConditionType("test")))
}

func TestBodyPartHealth_GetOrCreateCondition(t *testing.T) {
	t.Parallel()

	t.Run("既存を取得", func(t *testing.T) {
		t.Parallel()
		bph := &BodyPartHealth{
			Conditions: []HealthCondition{
				{Type: ConditionType("hypothermia"), Timer: 50},
			},
		}
		cond := bph.GetOrCreateCondition(ConditionType("hypothermia"))
		assert.InDelta(t, 50.0, cond.Timer, 0.001)
		assert.Len(t, bph.Conditions, 1)
	})

	t.Run("新規作成", func(t *testing.T) {
		t.Parallel()
		bph := &BodyPartHealth{}
		cond := bph.GetOrCreateCondition(ConditionType("hypothermia"))
		assert.InDelta(t, 0.0, cond.Timer, 0.001)
		assert.Equal(t, SeverityNone, cond.Severity)
		assert.Len(t, bph.Conditions, 1)
	})
}

func TestBodyPartHealth_UpdateConditionTimer(t *testing.T) {
	t.Parallel()

	t.Run("タイマー更新でSeverity変化を返す", func(t *testing.T) {
		t.Parallel()
		bph := &BodyPartHealth{}
		change := bph.UpdateConditionTimer(ConditionType("hypothermia"), 30)
		assert.Equal(t, SeverityNone, change.Prev)
		assert.Equal(t, SeverityMinor, change.Current)
		assert.Equal(t, ConditionType("hypothermia"), change.CondType)
	})

	t.Run("タイマーが0になったら状態を削除する", func(t *testing.T) {
		t.Parallel()
		bph := &BodyPartHealth{
			Conditions: []HealthCondition{
				{Type: ConditionType("hypothermia"), Timer: 5},
			},
		}
		bph.UpdateConditionTimer(ConditionType("hypothermia"), -10)
		assert.Empty(t, bph.Conditions)
	})
}

func TestHealthStatus_Capacities(t *testing.T) {
	t.Parallel()

	t.Run("不調なしは全機能100で痛み0", func(t *testing.T) {
		t.Parallel()
		bodyFuncs := (&HealthStatus{}).BodyFuncs(testDefs)
		assert.Equal(t, BodyFuncs{Pain: 0, Blood: 100, Consciousness: 100, Manipulation: 100, Moving: 100, Sight: 100, Metabolism: 100}, bodyFuncs)
	})

	t.Run("腕の骨折は操作を下げ痛みを与え意識を落とす", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		hs.Parts[BodyPartArms].SetCondition(HealthCondition{Type: ConditionType("fracture"), Severity: SeverityMedium})
		bodyFuncs := hs.BodyFuncs(testDefs)
		// 骨折 18/20 の中度。痛み=18*2=36、意識=100-36/2=82、操作=(100-20*2)*82/100=49。
		// 意識は master 乗数。歩行と視覚は局所低下なしだが意識が掛かって82。代謝は過労・栄養失調なしで100
		assert.Equal(t, BodyFuncs{Pain: 36, Blood: 100, Consciousness: 82, Manipulation: 49, Moving: 82, Sight: 82, Metabolism: 100}, bodyFuncs)
	})

	t.Run("部位で下げる機能が変わる", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		hs.Parts[BodyPartLegs].SetCondition(HealthCondition{Type: ConditionType("fracture"), Severity: SeverityMinor})
		bodyFuncs := hs.BodyFuncs(testDefs)
		assert.Less(t, int(bodyFuncs.Moving), int(bodyFuncs.Sight), "脚の怪我は歩行を下げ視覚は下げない")
	})

	t.Run("needCondsに渡した過労は全身性として意識と代謝を下げ、意識を通して局所機能も下げる", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		needCond := HealthCondition{Type: ConditionType("exhaustion"), Severity: SeverityMedium}
		bodyFuncs := hs.BodyFuncs(testDefs, needCond)
		// 過労 中度: 機能低下 10*2=20。局所機能は意識の乗数 80% を受ける。過労は痛みを持たず、保存した不調も無いので出血は無い
		assert.Equal(t, BodyFuncs{Pain: 0, Blood: 100, Consciousness: 80, Manipulation: 80, Moving: 80, Sight: 80, Metabolism: 80}, bodyFuncs)
	})
}

func TestBodyPartMetas_全部位が登録されている(t *testing.T) {
	t.Parallel()

	// 配列テーブルは行を忘れてもゼロ値で埋まり switch の網羅チェックが効かないので、
	// 全部位に id と機能が入っていることをテストで担保する
	for bp := range BodyPartCount {
		assert.NotEmpty(t, bodyPartMetas[bp].id, "部位 %d に id がある", bp)
		assert.NotEmpty(t, bodyPartMetas[bp].bodyFunc, "部位 %d に身体機能がある", bp)
	}
}

func TestConditionDefs_IsDerived(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		ct   ConditionType
		want bool
	}{
		{"過労は量から導出される", ConditionType("exhaustion"), true},
		{"栄養失調は量から導出される", ConditionType("malnutrition"), true},
		{"食中毒は導出されず保存される", ConditionType("food_poisoning"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, testDefs.IsDerived(tt.ct))
		})
	}
}

func TestConditionDefs_BloodDrop(t *testing.T) {
	t.Parallel()

	drop := func(c HealthCondition) int { return testDefs.BloodDrop(&c) }

	// 外傷は発症中ずっと出血する。重症度ぶん大きく失う
	assert.Equal(t, 50, drop(HealthCondition{Type: ConditionType("laceration"), Timer: 60, Severity: TimerToSeverity(60)}), "中度の切り傷は 25*2")
	assert.Equal(t, 75, drop(HealthCondition{Type: ConditionType("laceration"), Timer: 80, Severity: TimerToSeverity(80)}), "重度の切り傷は 25*3")
	assert.Equal(t, 0, drop(HealthCondition{Type: ConditionType("laceration"), Timer: 60, Severity: TimerToSeverity(60), TendQuality: 100}), "治療した切り傷は失血しない")
	assert.Equal(t, 0, drop(HealthCondition{Type: ConditionType("laceration"), Timer: 10, Severity: TimerToSeverity(10)}), "発症前は失血しない")
	assert.Equal(t, 0, drop(HealthCondition{Type: ConditionType("fracture"), Timer: 80, Severity: TimerToSeverity(80)}), "骨折は失血しない")
	// 全身性の不調は重症でだけ循環を落とす
	assert.Equal(t, 75, drop(HealthCondition{Type: ConditionType("liver_illness"), Severity: SeveritySevere}), "重症の病気は循環を落とす")
	assert.Equal(t, 0, drop(HealthCondition{Type: ConditionType("liver_illness"), Severity: SeverityMedium}), "中度の病気は落とさない")
	assert.Equal(t, 0, drop(HealthCondition{Type: ConditionType("liver_illness"), Severity: SeveritySevere, TendQuality: 100}), "治療した病気は落とさない")
	assert.Equal(t, 66, drop(HealthCondition{Type: ConditionType("hypothermia"), Severity: SeveritySevere}), "重症の低体温は 22*3 の循環低下")
	assert.Equal(t, 0, drop(HealthCondition{Type: ConditionType("unknown"), Severity: SeveritySevere}), "未登録の不調は失血しない")
}

func TestHealthStatus_BloodLoss(t *testing.T) {
	t.Parallel()

	t.Run("重度の切り傷は血液量を下げ HP を減らす", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		hs.Parts[BodyPartArms].SetCondition(HealthCondition{Type: ConditionType("laceration"), Timer: 80, Severity: TimerToSeverity(80)})
		assert.Equal(t, 25, int(hs.BodyFuncs(testDefs).Blood), "失血75で血液量25")
		drain, cause := hs.BloodLossHPDrain(testDefs)
		assert.Equal(t, 2, drain, "不足15を10で割り上げて2")
		assert.Equal(t, CauseBloodLoss, cause)
	})

	t.Run("中度の切り傷では血液量が保たれ HP は減らない", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		hs.Parts[BodyPartArms].SetCondition(HealthCondition{Type: ConditionType("laceration"), Timer: 60, Severity: TimerToSeverity(60)})
		assert.Equal(t, 50, int(hs.BodyFuncs(testDefs).Blood))
		drain, _ := hs.BloodLossHPDrain(testDefs)
		assert.Equal(t, 0, drain, "危険域より上なので失血しない")
	})

	t.Run("治療で血液量が戻り失血が止まる", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		hs.Parts[BodyPartArms].SetCondition(HealthCondition{Type: ConditionType("laceration"), Timer: 80, Severity: TimerToSeverity(80), TendQuality: 100})
		assert.Equal(t, 100, int(hs.BodyFuncs(testDefs).Blood))
		drain, _ := hs.BloodLossHPDrain(testDefs)
		assert.Equal(t, 0, drain)
	})

	t.Run("最も血液量を下げる不調が死因を持たなければ失血を返す", func(t *testing.T) {
		t.Parallel()
		defs := NewConditionDefs(map[ConditionType]ConditionDef{
			ConditionType("with_cause"):    {BloodDropPerSeverity: 25, Cause: CauseHypothermia},
			ConditionType("without_cause"): {BloodDropPerSeverity: 30},
		}, [BodyPartCount]BodyPartDef{}, nil)
		hs := &HealthStatus{}
		// 死因を持つ不調を先に回る部位へ置く。後ろに置くと直す前のコードでも通ってしまう
		hs.Parts[BodyPartHead].SetCondition(HealthCondition{Type: ConditionType("with_cause"), Timer: 90, Severity: SeveritySevere})
		hs.Parts[BodyPartWholeBody].SetCondition(HealthCondition{Type: ConditionType("without_cause"), Timer: 90, Severity: SeveritySevere})
		drain, cause := hs.BloodLossHPDrain(defs)
		assert.Positive(t, drain)
		assert.Equal(t, CauseBloodLoss, cause)
	})

	t.Run("重症の低体温は凍死の死因で血液量経由に殺す", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		hs.Parts[BodyPartWholeBody].SetCondition(HealthCondition{Type: ConditionType("hypothermia"), Timer: 90, Severity: SeveritySevere})
		drain, cause := hs.BloodLossHPDrain(testDefs)
		assert.Positive(t, drain)
		assert.Equal(t, CauseHypothermia, cause)
	})
}

func TestClamp(t *testing.T) {
	t.Parallel()

	t.Run("int", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, 5, clamp(5, 0, 10))
		assert.Equal(t, 0, clamp(-1, 0, 10))
		assert.Equal(t, 10, clamp(15, 0, 10))
	})

	t.Run("float64", func(t *testing.T) {
		t.Parallel()
		assert.InDelta(t, 5.0, clamp(5.0, 0.0, 10.0), 0.001)
		assert.InDelta(t, 0.0, clamp(-1.0, 0.0, 10.0), 0.001)
		assert.InDelta(t, 10.0, clamp(15.0, 0.0, 10.0), 0.001)
	})
}

func TestHealthStatus_IsHPDraining(t *testing.T) {
	t.Parallel()

	t.Run("不調なしは削っていない", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		assert.False(t, hs.IsHPDraining(testDefs))
	})

	t.Run("重度の切り傷で危険域を下回ると削っている", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		hs.Parts[BodyPartArms].SetCondition(HealthCondition{Type: ConditionType("laceration"), Timer: 80, Severity: TimerToSeverity(80)})
		assert.True(t, hs.IsHPDraining(testDefs))
	})

	t.Run("治療済みは削らない", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		hs.Parts[BodyPartArms].SetCondition(HealthCondition{Type: ConditionType("laceration"), Timer: 80, Severity: TimerToSeverity(80), TendQuality: 100})
		assert.False(t, hs.IsHPDraining(testDefs))
	})
}

func TestHealthStatus_ConsciousnessDrops(t *testing.T) {
	t.Parallel()

	t.Run("不調なしはゼロ", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		systemic, pain := hs.ConsciousnessDrops(testDefs)
		assert.Equal(t, 0, systemic)
		assert.Equal(t, 0, pain)
	})

	t.Run("胴体の不調は全身性の低下として計上する", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		hs.Parts[BodyPartTorso].SetCondition(HealthCondition{Type: ConditionType("laceration"), Severity: SeverityMedium})
		systemic, pain := hs.ConsciousnessDrops(testDefs)
		// 切り傷 中度: 機能低下 8*2=16、痛み 8*2=16 を痛み係数2で割って8
		assert.Equal(t, 16, systemic)
		assert.Equal(t, 8, pain)
	})

	t.Run("腕の骨折は全身性に含めないが痛みは計上する", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		hs.Parts[BodyPartArms].SetCondition(HealthCondition{Type: ConditionType("fracture"), Severity: SeverityMedium})
		systemic, pain := hs.ConsciousnessDrops(testDefs)
		assert.Equal(t, 0, systemic, "腕はConsciousnessでなくManipulationを下げる")
		assert.Equal(t, 18, pain, "痛みは部位によらず計上する")
	})
}

func TestHealthStatus_LocalDrop(t *testing.T) {
	t.Parallel()

	t.Run("不調なしはゼロ", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		assert.Equal(t, 0, hs.LocalDrop(testDefs, BodyFuncManipulation))
	})

	t.Run("腕の骨折はManipulationの低下として計上する", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		hs.Parts[BodyPartArms].SetCondition(HealthCondition{Type: ConditionType("fracture"), Severity: SeverityMedium})
		assert.Equal(t, 40, hs.LocalDrop(testDefs, BodyFuncManipulation), "中度の骨折は20*2")
		assert.Equal(t, 0, hs.LocalDrop(testDefs, BodyFuncMoving), "脚を下げないのでMovingは0")
	})

	t.Run("手の骨折もManipulationへ合算する", func(t *testing.T) {
		t.Parallel()
		hs := &HealthStatus{}
		hs.Parts[BodyPartArms].SetCondition(HealthCondition{Type: ConditionType("fracture"), Severity: SeverityMinor})
		hs.Parts[BodyPartHands].SetCondition(HealthCondition{Type: ConditionType("fracture"), Severity: SeverityMinor})
		// 軽度の骨折はそれぞれ20*1=20。腕と手はどちらもManipulationなので合算する
		assert.Equal(t, 40, hs.LocalDrop(testDefs, BodyFuncManipulation))
	})
}

func TestConditionDefs_BodyFuncImpact(t *testing.T) {
	t.Parallel()

	t.Run("腕の骨折は操作を下げ痛みを与える", func(t *testing.T) {
		t.Parallel()
		// 骨折 18/20 の中度: 痛み 18*2=36、操作 20*2=40
		pain, bodyFunc, drop := testDefs.BodyFuncImpact(&HealthCondition{Type: ConditionType("fracture"), Severity: SeverityMedium}, BodyPartArms)
		assert.Equal(t, 36, pain)
		assert.Equal(t, BodyFuncManipulation, bodyFunc)
		assert.Equal(t, 40, drop)
	})

	t.Run("応急処置で痛みと機能低下が半減する", func(t *testing.T) {
		t.Parallel()
		// 未治療は痛み36・操作40。応急処置(TendQuality>0)で半分の18・20へ軽減する
		treatedPain, _, treatedDrop := testDefs.BodyFuncImpact(&HealthCondition{Type: ConditionType("fracture"), Severity: SeverityMedium, TendQuality: 100}, BodyPartArms)
		assert.Equal(t, 18, treatedPain, "痛みが半減する")
		assert.Equal(t, 20, treatedDrop, "機能低下が半減する")
	})

	t.Run("症状ごとに反応率が違う", func(t *testing.T) {
		t.Parallel()
		// 同じ部位・重症度でも切り傷は骨折より痛みも機能低下も小さい
		fracPain, _, fracDrop := testDefs.BodyFuncImpact(&HealthCondition{Type: ConditionType("fracture"), Severity: SeverityMedium}, BodyPartArms)
		lacPain, _, lacDrop := testDefs.BodyFuncImpact(&HealthCondition{Type: ConditionType("laceration"), Severity: SeverityMedium}, BodyPartArms)
		assert.Less(t, lacPain, fracPain, "切り傷は骨折より痛みが小さい")
		assert.Less(t, lacDrop, fracDrop, "切り傷は骨折より機能低下が小さい")
	})

	t.Run("脚の不調は歩行を下げる", func(t *testing.T) {
		t.Parallel()
		_, bodyFunc, _ := testDefs.BodyFuncImpact(&HealthCondition{Type: ConditionType("fracture"), Severity: SeverityMinor}, BodyPartFeet)
		assert.Equal(t, BodyFuncMoving, bodyFunc)
	})

	t.Run("重症度なしは影響なし", func(t *testing.T) {
		t.Parallel()
		// bodyFunc は部位で定まり重症度に依らない。影響なしは drop と pain が0であることで表す
		pain, bodyFunc, drop := testDefs.BodyFuncImpact(&HealthCondition{Type: ConditionType("fracture"), Severity: SeverityNone}, BodyPartArms)
		assert.Equal(t, 0, pain)
		assert.Equal(t, BodyFuncManipulation, bodyFunc)
		assert.Equal(t, 0, drop)
	})
}
