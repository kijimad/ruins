package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFreshnessStageOf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		now  consts.Turn // 生成は TotalTurns=0。bread の StageLength は 3000
		want rawschema.FreshnessStageId
	}{
		{"新鮮", 0, rawschema.Fresh},
		{"劣化", 3000, rawschema.Stale},
		{"腐敗", 6000, rawschema.Rotten},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			bread, err := lifecycle.SpawnFieldItem(world, "bread", 5, 5, 1)
			require.NoError(t, err)
			query.GetGameTime(world).TotalTurns = tt.now

			stage, ok := query.FreshnessStageOf(world, bread)
			require.True(t, ok, "bread は腐敗する")
			assert.Equal(t, tt.want, stage)
		})
	}

	t.Run("Perishableを持たない食料はok=false", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		sword, err := lifecycle.SpawnFieldItem(world, "wooden_sword", 5, 5, 1)
		require.NoError(t, err)

		_, ok := query.FreshnessStageOf(world, sword)
		assert.False(t, ok)
	})
}

func TestFreshnessMarker(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		now     consts.Turn
		wantHas bool
	}{
		{"新鮮はマーカー無し", 0, false},
		{"劣化はマーカーあり", 3000, true},
		{"腐敗はマーカーあり", 6000, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			bread, err := lifecycle.SpawnFieldItem(world, "bread", 5, 5, 1)
			require.NoError(t, err)
			query.GetGameTime(world).TotalTurns = tt.now

			assert.Equal(t, tt.wantHas, query.FreshnessMarker(world, bread) != "")
		})
	}
}

func TestPerishRateAt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		temp int
		want float64
	}{
		{"氷点下は凍って止まる", -5, 0},
		{"凍る気温ちょうどは止まる", 0, 0},
		{"10℃は基準の半分", 10, 0.5},
		{"20℃は基準", 20, 1},
		{"30℃は基準の倍", 30, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.InDelta(t, tt.want, query.PerishRateAt(tt.temp), 1e-9)
		})
	}
}

func TestPerishRate_持ち物は持つ者のマスの気温で決まる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	bread, err := lifecycle.SpawnBackpackItem(world, "bread", 1)
	require.NoError(t, err)
	temp, err := query.AmbientTemperatureAt(world, 5, 5)
	require.NoError(t, err)

	rate, ok := query.PerishRate(world, bread)

	require.True(t, ok)
	assert.InDelta(t, query.PerishRateAt(temp), rate, 1e-9)
}

func TestPerishRate_地面の物は置かれたマスの気温で決まる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	bread, err := lifecycle.SpawnFieldItem(world, "bread", 7, 3, 1)
	require.NoError(t, err)
	temp, err := query.AmbientTemperatureAt(world, 7, 3)
	require.NoError(t, err)

	rate, ok := query.PerishRate(world, bread)

	require.True(t, ok)
	assert.InDelta(t, query.PerishRateAt(temp), rate, 1e-9)
}

func TestPerishRate_収納の中の物は収納のマスの気温で決まる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	crate, err := lifecycle.SpawnProp(world, "crate", 6, 4)
	require.NoError(t, err)
	bread, err := lifecycle.SpawnStorageItem(world, "bread", 1, crate)
	require.NoError(t, err)
	temp, err := query.AmbientTemperatureAt(world, 6, 4)
	require.NoError(t, err)

	rate, ok := query.PerishRate(world, bread)

	require.True(t, ok)
	assert.InDelta(t, query.PerishRateAt(temp), rate, 1e-9)
}

func TestPerishRate_キューブに畳んだ収納の中の物はキューブのマスの気温で決まる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 8, Y: 8})
	require.NoError(t, err)
	crate, err := lifecycle.SpawnProp(world, "crate", 6, 4)
	require.NoError(t, err)
	bread, err := lifecycle.SpawnStorageItem(world, "bread", 1, crate)
	require.NoError(t, err)
	lifecycle.MoveToStowed(world, crate, cube, consts.Coord[consts.Tile]{X: 1, Y: 0})
	temp, err := query.AmbientTemperatureAt(world, 8, 8)
	require.NoError(t, err)

	rate, ok := query.PerishRate(world, bread)

	require.True(t, ok)
	assert.InDelta(t, query.PerishRateAt(temp), rate, 1e-9)
}

func TestPerishRate_ダンジョンが無ければ気温が決まらない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	bread, err := lifecycle.SpawnFieldItem(world, "bread", 5, 5, 1)
	require.NoError(t, err)
	world.Components.Dungeon.Remove(world.Resources.SingletonEntity)

	_, ok := query.PerishRate(world, bread)

	assert.False(t, ok)
}

func TestPerishRate_持ち主が消えると置き場所が決まらない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	bread, err := lifecycle.SpawnBackpackItem(world, "bread", 1)
	require.NoError(t, err)
	world.ECS.RemoveEntity(player)

	_, ok := query.PerishRate(world, bread)

	assert.False(t, ok)
}

func TestPerishRate_持ち主が循環すると置き場所が決まらない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	a := world.ECS.NewEntity()
	b := world.ECS.NewEntity()
	world.Components.LocationInStorage.Add(a, &gc.LocationInStorage{Owner: b})
	world.Components.LocationInStorage.Add(b, &gc.LocationInStorage{Owner: a})

	_, ok := query.PerishRate(world, a)

	assert.False(t, ok)
}

func TestEffectiveRot_持っている速さで経過を加える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	bread, err := lifecycle.SpawnFieldItem(world, "bread", 5, 5, 1)
	require.NoError(t, err)
	p := world.Components.Perishable.Get(bread)
	p.RotAccrued = 100
	p.RotUpdatedTurn = 200
	p.Rate = 0.5

	assert.Equal(t, consts.Turn(100+400), query.EffectiveRot(world, bread, 1000))
}
