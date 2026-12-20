package query_test

import (
	"slices"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMinDepthForDanger_DangerLevelForDepthと往復する(t *testing.T) {
	t.Parallel()

	for d := consts.MinDanger; d <= 40; d++ {
		depth := query.MinDepthForDanger(d)
		assert.Equal(t, d, query.DangerLevelForDepth(depth), "危険度 %d の一番浅い深さ", d)
		if d > consts.MinDanger {
			assert.Equal(t, d-1, query.DangerLevelForDepth(depth-1), "1つ浅い深さは1つ下の危険度 %d", d)
		}
	}
}

func TestRegionPlan_At_段の範囲の端と果てまで受け持つ段(t *testing.T) {
	t.Parallel()

	raws := rawschema.Raws{Regions: &[]rawschema.Region{
		{Id: "south", MinDanger: 1, MaxDanger: new(3), Weight: 1, Districts: []rawschema.DistrictId{"town"}},
		{Id: "north", MinDanger: 4, Weight: 1, Districts: []rawschema.DistrictId{"lab"}},
	}}
	plan := query.RegionsOf(raws, 1)
	got := map[consts.Danger]string{}
	for _, d := range []consts.Danger{1, 3, 4, 100} {
		got[d] = string(plan.At(d).Id)
	}
	assert.Equal(t, map[consts.Danger]string{1: "south", 3: "south", 4: "north", 100: "north"}, got)

	lo, ok := plan.FirstDangerWith("lab")
	require.True(t, ok)
	assert.Equal(t, consts.Danger(4), lo)
	_, ok = plan.FirstDangerWith("farm")
	assert.False(t, ok, "どの段も出さない区域")

	assert.True(t, query.RegionsOf(rawschema.Raws{}, 1).Empty(), "リージョンの表が無ければ空")
}

func TestRegionsOf_同じ段の候補は種で引き分ける(t *testing.T) {
	t.Parallel()

	raws := rawschema.Raws{Regions: &[]rawschema.Region{
		{Id: "city", MinDanger: 1, Weight: 1, Districts: []rawschema.DistrictId{"town"}},
		{Id: "harbor", MinDanger: 1, Weight: 1, Districts: []rawschema.DistrictId{"town"}},
	}}
	seen := map[string]bool{}
	for seed := range uint64(50) {
		first := query.RegionsOf(raws, seed).At(1).Id
		again := query.RegionsOf(raws, seed).At(1).Id
		assert.Equal(t, first, again, "同じ種は同じリージョン")
		seen[string(first)] = true
	}
	assert.Equal(t, map[string]bool{"city": true, "harbor": true}, seen)
}

func TestRegionsOf_同じスライスの配列か行の数を替えると作り直す(t *testing.T) {
	t.Parallel()

	rows := &[]rawschema.Region{{Id: "old", MinDanger: 1, Weight: 1, Districts: []rawschema.DistrictId{"town"}}}
	raws := rawschema.Raws{Regions: rows}
	require.Equal(t, rawschema.RegionId("old"), query.RegionsOf(raws, 1).At(1).Id)

	*rows = []rawschema.Region{{Id: "new", MinDanger: 1, Weight: 1, Districts: []rawschema.DistrictId{"town"}}}
	assert.Equal(t, rawschema.RegionId("new"), query.RegionsOf(raws, 1).At(1).Id, "配列が替われば覚えた並びを使わない")

	*rows = append(*rows, rawschema.Region{Id: "added", MinDanger: 1, Weight: 1, Districts: []rawschema.DistrictId{"town"}})
	got := map[string]bool{}
	for seed := range uint64(50) {
		got[string(query.RegionsOf(raws, seed).At(1).Id)] = true
	}
	assert.Equal(t, map[string]bool{"new": true, "added": true}, got, "行の数が替われば作り直す")
}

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
