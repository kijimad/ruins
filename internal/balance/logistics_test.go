package balance

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDriveRangeTiles_手計算と一致(t *testing.T) {
	t.Parallel()
	// 燃料1000、積載0kg。燃費は基準5なので 1000/5 = 200 歩。
	assert.InDelta(t, 200, DriveRangeTiles(1000, 0), 1e-9)
	// 積載150kg なら燃費 5+15=20。1000/20 = 50 歩。積荷が航続を直接削る
	assert.InDelta(t, 50, DriveRangeTiles(1000, 150*consts.MilligramPerKg), 1e-9)
}

func TestDriveRangeTiles_燃費が0以下なら0除算を避けて0(t *testing.T) {
	t.Parallel()
	// 燃費が0になる負の積載。基準燃料を、燃料1ポイントぶんの重さの倍数で打ち消す
	zeroKg := consts.Milligram(-consts.DriveFuelBase * consts.DriveFuelKgPerPoint)
	assert.Equal(t, 0.0, DriveRangeTiles(1000, zeroKg*consts.MilligramPerKg), "燃費がちょうど0")
	assert.Equal(t, 0.0, DriveRangeTiles(1000, (zeroKg-consts.DriveFuelKgPerPoint)*consts.MilligramPerKg), "燃費が負")
}

func TestFuelBurnTurns_熱量と炉の速さで決まる(t *testing.T) {
	t.Parallel()
	defs, err := raw.NewMaterialDefs(loadTestMaster(t))
	require.NoError(t, err)
	// wood 1kg は熱量200で、毎分1を使う炉で200分燃える。重量に比例する
	assert.Equal(t, 200*consts.Minute, FuelBurnTurns(defs, "wood", 1))
	assert.Equal(t, 2000*consts.Minute, FuelBurnTurns(defs, "wood", 10))
	// OIL は kg あたり熱量が高いので同じ重さでも長く燃える
	assert.Greater(t, FuelBurnTurns(defs, "oil", 10), FuelBurnTurns(defs, "wood", 10))
	// 不燃材質は0
	assert.Equal(t, consts.Turn(0), FuelBurnTurns(defs, "metal", 10))
}
