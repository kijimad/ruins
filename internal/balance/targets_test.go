package balance

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ベースラインの凍結ゲート。導出した指標を現在値で pin し、パラメータや式の変更で値が動いたら
// make check で検知する。これは「値が正しい」の主張ではなく「今この値だ」という事実の固定と、
// 変化の検知である。意図した調整で値が動いたら、この期待値を更新する。golden と同じ運用。
//
// 目標帯そのものを assert しないのは、現状の後半カーブが目標外で、目標で縛ると CI が常時赤に
// なり運用できないため。目標との差は baseline.md が見せ、ゲートは意図しない変化だけを止める。

func TestBaselineSnapshot_序盤戦闘(t *testing.T) {
	t.Parallel()
	master := loadTestMaster(t)
	player, err := LoadCombatantFromMember(master, "ash")
	require.NoError(t, err)
	weapon, err := LoadWeaponFromBodyAttack(master, "bare_hands")
	require.NoError(t, err)
	curve, err := DifficultyCurve(master, player, weapon, "ruins_area", 21)
	require.NoError(t, err)
	assert.InDelta(t, 2.42, curve[0].PowerRatio, 0.05, "廃墟 day1 の戦力比。危険度1に帯電ダニが入り僅かに下がった")
	// day20 の床戦力比は後半専用敵の STR 強化で下がった。床はハードモードの下限で、主基準は想定の死亡確率。
	assert.InDelta(t, 0.67, curve[19].PowerRatio, 0.05, "廃墟 day20 の床戦力比。後半専用敵の強化で目標を下回るハードモード")

	forest, err := DifficultyCurve(master, player, weapon, "forest", 21)
	require.NoError(t, err)
	assert.InDelta(t, 2.50, forest[0].PowerRatio, 0.05, "森 day1 の戦力比")
	assert.InDelta(t, 0.92, forest[19].PowerRatio, 0.05, "森 day20 の床戦力比")

	cave, err := DifficultyCurve(master, player, weapon, "cave", 21)
	require.NoError(t, err)
	assert.InDelta(t, 2.52, cave[0].PowerRatio, 0.05, "洞窟 day1 の戦力比")
	assert.InDelta(t, 0.70, cave[19].PowerRatio, 0.05, "洞窟 day20 の床戦力比")
}

func TestBaselineSnapshot_戦闘リスク(t *testing.T) {
	t.Parallel()
	master := loadTestMaster(t)
	player, err := LoadCombatantFromMember(master, "ash")
	require.NoError(t, err)
	weapon, err := LoadWeaponFromBodyAttack(master, "bare_hands")
	require.NoError(t, err)
	curve, err := CombatRiskCurve(master, player, weapon, "ruins_area", 21)
	require.NoError(t, err)
	// 死亡確率は期待値の比では見えない突然死の裾。危険度4の崖で 0.6%→6.6% と跳ねる。
	assert.InDelta(t, 0.083, curve[7].DeathProb, 0.03, "廃墟 day8 の死亡確率。危険度3に毒這い・光虫・小鬼等が入り立つ")
	assert.InDelta(t, 0.212, curve[8].DeathProb, 0.03, "廃墟 day9 の死亡確率。危険度4で崖が立つ")
	assert.InDelta(t, 0.718, curve[19].DeathProb, 0.03, "廃墟 day20 の床死亡確率。後半専用敵の強化で床はハードモード")
}

func TestBaselineSnapshot_生存圧(t *testing.T) {
	t.Parallel()
	assert.InDelta(t, 0.70, DaysUntilStarving(DefaultParams(loadTestMaster(t))), 0.02, "栄養失調まで日数")
	assert.InDelta(t, 1.04, DaysUntilHungerEmpty(DefaultParams(loadTestMaster(t))), 0.02, "満腹度が尽きるまで日数")
	assert.InDelta(t, 83.3*consts.TurnsPerMinute, TurnsToHypothermia(0), 1, "0度で低体温まで")
}

func TestBaselineSnapshot_物流(t *testing.T) {
	t.Parallel()
	defs, err := raw.NewMaterialDefs(loadTestMaster(t))
	require.NoError(t, err)
	assert.InDelta(t, 600, DriveRangeTiles(consts.CubeFuelCapacityBase, 0), 1, "満タンで積荷0の航続")
	assert.InDelta(t, 375, DriveRangeTiles(consts.CubeFuelCapacityBase, 39*consts.MilligramPerKg), 1, "満タンで既定の車体の重さ39kgの航続")
	assert.InDelta(t, 51, DriveRangeTiles(consts.CubeFuelCapacityBase, 539*consts.MilligramPerKg), 1, "満タンで既定の車体に積載の上限500kgを積んだ航続")
	assert.Equal(t, 5000*consts.TurnsPerMinute, FuelBurnTurns(defs, "oil", 10), "oil 10kg の燃焼ターン")
	assert.Equal(t, 1000*consts.TurnsPerMinute, FuelBurnTurns(defs, "wood", 10), "wood 10kg の燃焼ターン")
}

func TestBaselineSnapshot_気候(t *testing.T) {
	t.Parallel()
	calendar := raw.NewCalendarDefs(loadTestMaster(t))
	// 世界温度の季節変動。1年32日で春5→夏ピーク22→冬底付近へ巡る。
	assert.Equal(t, 5, WorldTemperatureAtDay(calendar, 1), "春の中点")
	assert.Equal(t, 22, WorldTemperatureAtDay(calendar, 8), "夏ピーク")
	assert.Equal(t, -29, WorldTemperatureAtDay(calendar, 24), "冬底付近")
}

func TestBaselineSnapshot_身体と経済(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 4, HPDrainPerTurnAtBlood(0), "血液0でのHP減")
	assert.InDelta(t, 1.11, DaysUntilExhausted(DefaultParams(loadTestMaster(t))), 0.02, "過労までの日数")
	assert.InDelta(t, 0.25, SleepTimeFraction(DefaultParams(loadTestMaster(t))), 0.001, "釣り合いに要する睡眠時間の割合")
	assert.InDelta(t, 2000.0*consts.TurnsPerMinute/3, SleepTurnsToFullRecover(DefaultParams(loadTestMaster(t))), 1, "満タンから睡眠で回復し切るターン数")
}

func TestBaselineSnapshot_探索収入(t *testing.T) {
	t.Parallel()
	master := loadTestMaster(t)
	assert.Equal(t, 47.0, ExpectedNetLootValue(master, "ruins_area", 8), "危険度8の廃墟で拾える1個あたりの店売り期待手取り。額面に売却倍率を掛けた値")
	ruins, err := raw.GetDungeon(master, BaselineDungeon)
	require.NoError(t, err)
	assert.Equal(t, 1600.0, ExpectedRunLootIncome(master, ruins, 5), "廃墟5層探索の店売り期待収入")
	assert.InDelta(t, 72.0, CostOfLivingPerDay(master, DefaultParams(master)), 2, "1日の食費。最安食料(ダミー携行食)で満腹度減耗を賄う")
}

func TestBaselineSnapshot_進行カーブ(t *testing.T) {
	t.Parallel()
	master := loadTestMaster(t)
	player, err := LoadCombatantFromMember(master, "ash")
	require.NoError(t, err)
	weapon, err := LoadWeaponFromBodyAttack(master, "bare_hands")
	require.NoError(t, err)
	curve, err := ProgressionCurve(master, player, weapon, "ruins_area", 21, DefaultAttacksPerDay)
	require.NoError(t, err)
	// 床はハードモードで day20 は高い。想定プレイヤーは後半専用敵の強化で目標帯へ緊張が戻った。
	assert.InDelta(t, 0.718, curve[19].DeathFloor, 0.03, "day20 床の死亡確率。後半専用敵の強化でハードモード")
	lo, hi := TargetExpectedDeath(20)
	assert.GreaterOrEqual(t, curve[19].DeathExpected, lo, "day20 想定死亡は目標帯の下限以上")
	assert.LessOrEqual(t, curve[19].DeathExpected, hi, "day20 想定死亡は目標帯の上限以下")
	assert.InDelta(t, 30, curve[19].SkillLevel, 3, "day20 の想定スキル値")
}

func TestBaselineSnapshot_進行成長(t *testing.T) {
	t.Parallel()
	// 能力値0の下限で、スキルを上げるのに要する攻撃回数。減衰で高レベルほど急に増える。
	assert.Equal(t, 210, AttacksToSkillLevel(0, 10), "Lv10到達の攻撃回数")
	assert.Equal(t, 1626, AttacksToSkillLevel(0, 30), "Lv30到達の攻撃回数")
}

func TestBaselineSnapshot_ビルドブレ(t *testing.T) {
	t.Parallel()
	master := loadTestMaster(t)
	defs, err := raw.NewSkillDefs(master)
	require.NoError(t, err)
	// 熟練度はレベル1あたり+5%。Lv20で2.0倍。
	assert.InDelta(t, 2.0, SkillDamageMultiplier(defs, 20), 1e-9, "スキルLv20のダメージ倍率")
	builds, err := RepresentativeBuilds(master)
	require.NoError(t, err)
	stages, err := StageSpreads(master, builds, "ruins_area")
	require.NoError(t, err)
	require.Len(t, stages, 3)
	// 終盤のブレ幅。熟練度を実ゲーム同様 base 全体へ掛ける正しいモデルでは、スキル成長の効果が大きく、
	// ブレ幅は許容帯の仮説を超える。これは計測修正で露見した実態で、許容帯かバフ設計の見直し対象。
	assert.InDelta(t, 2.05, stages[2].MaxSpread, 0.2, "終盤のブレ幅")
}

func TestTargetCheck_InRange_帯の内外(t *testing.T) {
	t.Parallel()
	assert.True(t, TargetCheck{Value: 1.0, Lo: 0.8, Hi: 1.3}.InRange(), "帯内は真")
	assert.False(t, TargetCheck{Value: 1.5, Lo: 0.8, Hi: 1.3}.InRange(), "上限超過は偽")
	assert.False(t, TargetCheck{Value: 0.5, Lo: 0.8, Hi: 1.3}.InRange(), "下限未満は偽")
}

func TestDomainTargets_全ドメインが健全な帯を持つ(t *testing.T) {
	t.Parallel()
	// 目標帯そのものは assert しない。ドメインが揃い帯が妥当な向きかだけを検証する。
	checks := DomainTargets(loadTestMaster(t))
	assert.Len(t, checks, 5, "戦闘以外のスカラー5ドメイン")
	for _, c := range checks {
		assert.Less(t, c.Lo, c.Hi, c.Domain+" の目標帯は下限<上限")
	}
}
