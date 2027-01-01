package query_test

import (
	"slices"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
)

func TestClimateTemperatureAt_行のリージョンの寒さの差を足す(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	query.GetGameTime(world).TotalTurns = 0
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	sb := query.EnsureSeamlessBand(world)
	sb.ChunkH, sb.Rows, sb.NorthIndex = 30, 3, 4
	base := query.ClimateTemperatureAt(world, 45)

	regions := slices.Clone(*world.Resources.RawMaster.Regions)
	for i := range regions {
		regions[i].ColdOffset = new(int32(-4))
	}
	world.Resources.RawMaster.Regions = &regions
	assert.Equal(t, base-4, query.ClimateTemperatureAt(world, 45))
}
