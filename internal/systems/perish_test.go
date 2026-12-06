package systems

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPerishSystem_間隔のターンでそれまでの劣化を書き込み気温から速さを決め直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	bread, err := lifecycle.SpawnFieldItem(world, "bread", 5, 5, 1)
	require.NoError(t, err)
	temp, err := query.AmbientTemperatureAt(world, 5, 5)
	require.NoError(t, err)
	now := 3 * perishUpdateInterval
	query.GetGameTime(world).TotalTurns = now

	require.NoError(t, (&PerishSystem{}).Update(world))

	p := world.Components.Perishable.Get(bread)
	assert.Equal(t, now, p.RotAccrued, "生成からの経過を基準の速さで書き込む")
	assert.Equal(t, now, p.RotUpdatedTurn)
	assert.InDelta(t, query.PerishRateAt(temp), p.Rate, 1e-9)
}

func TestPerishSystem_間隔でないターンは何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	bread, err := lifecycle.SpawnFieldItem(world, "bread", 5, 5, 1)
	require.NoError(t, err)
	query.GetGameTime(world).TotalTurns = perishUpdateInterval + 1

	require.NoError(t, (&PerishSystem{}).Update(world))

	p := world.Components.Perishable.Get(bread)
	assert.Equal(t, consts.Turn(0), p.RotAccrued)
	assert.Equal(t, consts.Turn(0), p.RotUpdatedTurn)
	assert.InDelta(t, 1.0, p.Rate, 1e-9)
}
