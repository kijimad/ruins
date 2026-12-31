package balance

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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
