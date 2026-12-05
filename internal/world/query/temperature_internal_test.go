package query

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
)

// comfortableRange は非公開の純粋計算なので内部テストで直接検証する。
func TestComfortableRange(t *testing.T) {
	t.Parallel()

	t.Run("断熱なしの場合の快適温度範囲", func(t *testing.T) {
		t.Parallel()
		lower, upper := comfortableRange(Insulation{Cold: 0, Heat: 0})
		assert.Equal(t, 11, lower)
		assert.Equal(t, 30, upper)
	})

	t.Run("耐寒ありの場合は下限が下がる", func(t *testing.T) {
		t.Parallel()
		lower, upper := comfortableRange(Insulation{Cold: 10, Heat: 0})
		assert.Equal(t, 1, lower)
		assert.Equal(t, 30, upper)
	})

	t.Run("耐熱ありの場合は上限が上がる", func(t *testing.T) {
		t.Parallel()
		lower, upper := comfortableRange(Insulation{Cold: 0, Heat: 10})
		assert.Equal(t, 11, lower)
		assert.Equal(t, 40, upper)
	})

	t.Run("両方ありの場合", func(t *testing.T) {
		t.Parallel()
		lower, upper := comfortableRange(Insulation{Cold: 15, Heat: 5})
		assert.Equal(t, -4, lower)
		assert.Equal(t, 35, upper)
	})
}

// TestSleepableTemperatureRange_装備なしは快適帯をmarginぶん広げる は、断熱が無いエンティティの
// 入眠可能な温度帯が、快適温度の下限・上限それぞれから sleepTemperatureMargin ぶん広がることを固定する。
func TestSleepableTemperatureRange_装備なしは快適帯をmarginぶん広げる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	e := world.ECS.NewEntity()

	lower, upper := SleepableTemperatureRange(world, e, gc.TileEnvironment{Shelter: rawschema.Outdoor})

	assert.Equal(t, ComfortableTempLower-sleepTemperatureMargin, lower)
	assert.Equal(t, ComfortableTempUpper+sleepTemperatureMargin, upper)
}

// TestSleepableTemperatureRange_吹きさらしの風で下限が上がる は、裸で雷雨の吹きさらしにいると
// 風で耐寒が -4 になり、眠れる気温の下限が 11 − 5 = 6 から 11 + 4 − 5 = 10 に上がることを固定する
func TestSleepableTemperatureRange_吹きさらしの風で下限が上がる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	EnsureSeamlessBand(world)
	GetWeather(world).Current = gc.WeatherThunderstorm
	e := world.ECS.NewEntity()

	lower, upper := SleepableTemperatureRange(world, e, gc.TileEnvironment{Shelter: rawschema.Outdoor})

	assert.Equal(t, 10, lower)
	assert.Equal(t, ComfortableTempUpper+sleepTemperatureMargin, upper, "風は耐暑を変えない")
}

// TestEquippedProtection は装備の走査が、耐寒と耐暑を足した値と全身の防水と防風を同時に返し、別の者の装備は数えないことを固定する
func TestEquippedProtection(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	owner := world.ECS.NewEntity()
	for _, wearable := range []gc.Wearable{
		{EquipmentCategory: rawschema.EquipmentCategoryTORSO, InsulationCold: 10, InsulationHeat: 5, WaterproofPercent: 24, WindproofPercent: 32},
		{EquipmentCategory: rawschema.EquipmentCategoryHEAD, InsulationCold: 3, InsulationHeat: 2, WindproofPercent: 8},
	} {
		item := world.ECS.NewEntity()
		world.Components.LocationEquipped.Add(item, &gc.LocationEquipped{Owner: owner})
		world.Components.Wearable.Add(item, &wearable)
	}
	othersItem := world.ECS.NewEntity()
	world.Components.LocationEquipped.Add(othersItem, &gc.LocationEquipped{Owner: world.ECS.NewEntity()})
	world.Components.Wearable.Add(othersItem, &gc.Wearable{InsulationCold: 7, InsulationHeat: 7, WaterproofPercent: 7, WindproofPercent: 7})

	ins, proof := equippedProtection(world, owner)

	assert.Equal(t, Insulation{Cold: 13, Heat: 7}, ins)
	assert.Equal(t, Weatherproof{Water: 24, Wind: 40}, proof)
}

// latitudeColdForDepth は非公開の純粋計算なので内部テストで直接検証する。
// 具体値でなく勾配の形、すなわち手前0・単調増加・頭打ちを固定する。
func TestLatitudeColdForDepth(t *testing.T) {
	t.Parallel()

	t.Run("手前と負の距離では寒くならない", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, 0, latitudeColdForDepth(0), "起点は勾配なし")
		assert.Equal(t, 0, latitudeColdForDepth(-5), "負の距離も0")
	})

	t.Run("奥へ進むほど単調に寒くなる", func(t *testing.T) {
		t.Parallel()
		prev := latitudeColdForDepth(0)
		for d := 1; d <= latitudeColdMax*latitudeColdChunksPerDegree; d++ {
			cur := latitudeColdForDepth(d)
			assert.GreaterOrEqual(t, cur, prev, "距離が増えれば寒さは減らない")
			prev = cur
		}
	})

	t.Run("十分奥では頭打ちになる", func(t *testing.T) {
		t.Parallel()
		depthCap := latitudeColdMax * latitudeColdChunksPerDegree
		assert.Equal(t, latitudeColdMax, latitudeColdForDepth(depthCap), "上限に到達する")
		assert.Equal(t, latitudeColdMax, latitudeColdForDepth(depthCap*10), "上限を超えて寒くならない")
	})
}
