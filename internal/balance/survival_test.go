package balance

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/stretchr/testify/assert"
)

func TestDaysUntilHungerEmpty_手計算と一致(t *testing.T) {
	t.Parallel()
	// 満腹500、満腹度1は3分で減り、1日は1440分 → 500×3/1440 ≒ 1.04 日。
	assert.InDelta(t, 500.0*3/1440, DaysUntilHungerEmpty(DefaultParams(loadTestMaster(t))), 1e-9)
}

func TestDaysUntilStarving_手計算と一致(t *testing.T) {
	t.Parallel()
	// 33%を割るまでに失う量は 500×0.67=335。335×3/1440 ≒ 0.70 日。
	assert.InDelta(t, 0.70, DaysUntilStarving(DefaultParams(loadTestMaster(t))), 0.01)
}

func TestTurnsToHypothermia_温度帯ごとに一致(t *testing.T) {
	t.Parallel()
	// 低体温帯2.0 / |1分の冷却率| の分を、ターン数にする。冷却率は適温12℃を下回った1℃ごとに0.002。
	// 0℃は0.024で約83分、10℃は0.004で500分、適温は冷えないので0。
	assert.InDelta(t, 2.0/0.124*consts.TurnsPerMinute, TurnsToHypothermia(-50), 1e-9)
	assert.InDelta(t, 2.0/0.024*consts.TurnsPerMinute, TurnsToHypothermia(0), 1e-9)
	assert.InDelta(t, 500*consts.TurnsPerMinute, TurnsToHypothermia(10), 1e-9)
	assert.Equal(t, 0.0, TurnsToHypothermia(12))
}

func TestHPDrainPerTurnAtBlood_崖と段階(t *testing.T) {
	t.Parallel()
	// 危険域40以上は0。40未満で ceil((40-blood)/10) 段階的に増える
	assert.Equal(t, 0, HPDrainPerTurnAtBlood(40))
	assert.Equal(t, 1, HPDrainPerTurnAtBlood(39))
	assert.Equal(t, 1, HPDrainPerTurnAtBlood(30))
	assert.Equal(t, 2, HPDrainPerTurnAtBlood(20))
	assert.Equal(t, 4, HPDrainPerTurnAtBlood(0))
}

func TestDaysUntilTired_手計算と一致(t *testing.T) {
	t.Parallel()
	// 疲労の上限は2000分ぶんのターン数で、1ターンに1溜まる。疲労0.5 × 2000分 / 1440分 ≒ 0.69日
	assert.InDelta(t, 0.694, DaysUntilTired(DefaultParams(loadTestMaster(t))), 0.01)
	// 過労 0.8 × 2000 / 1440 ≒ 1.11日
	assert.InDelta(t, 1.111, DaysUntilExhausted(DefaultParams(loadTestMaster(t))), 0.01)
}

func TestSleepTurnsToFullRecover_手計算と一致(t *testing.T) {
	t.Parallel()
	// 疲労の上限 2000分ぶんのターン数 / 回復3per turn。ゲームは整数回復で実際は切り上げる。
	assert.InDelta(t, 2000.0*consts.TurnsPerMinute/3, SleepTurnsToFullRecover(DefaultParams(loadTestMaster(t))), 0.01)
}

func TestSleepTimeFraction_手計算と一致(t *testing.T) {
	t.Parallel()
	// 起床蓄積1、睡眠回復3なので、釣り合いに要する睡眠時間比は 1/(1+3)=0.25。
	assert.InDelta(t, 0.25, SleepTimeFraction(DefaultParams(loadTestMaster(t))), 1e-9)
}
