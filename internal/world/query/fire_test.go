package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEstimateBurnTurns_残量がそのままターン数になる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	fire := world.ECS.NewEntity()
	world.Components.Burning.Add(fire, &gc.Burning{Remaining: 17})

	// 火は燃料を貯めず残量だけを持つ。残量は毎ターン1ずつ減るので残量=ターン数
	assert.Equal(t, consts.Turn(17), query.EstimateBurnTurns(world, fire))
}

func TestEstimateBurnTurns_燃えていなければ0(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	notFire := world.ECS.NewEntity()
	assert.Equal(t, consts.Turn(0), query.EstimateBurnTurns(world, notFire))
}

func TestFuelBurnTurns_熱量を効率で割り引く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	fire := world.ECS.NewEntity()
	world.Components.Burning.Add(fire, &gc.Burning{Remaining: 1})
	fuel := world.ECS.NewEntity()
	// 熱量は材質×重量から導く。wood 200/kg × 200g = 40
	world.Components.Material.Add(fuel, &gc.Material{Kind: "wood"})
	world.Components.Weight.Add(fuel, &gc.Weight{Milligram: 200 * consts.MilligramPerGram})

	// 熱量40が地面直の効率50%で20分燃える
	assert.Equal(t, 20*consts.Minute, query.FuelBurnTurns(world, fire, fuel))
}

func TestFireStarterOf_バックパックと装備の火種を見て他人の物は除く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	player := world.ECS.NewEntity()
	_, ok := query.FireStarterOf(world, player)
	assert.False(t, ok, "初期状態では火種を持たない")

	other := world.ECS.NewEntity()
	othersStarter := world.ECS.NewEntity()
	world.Components.FireStarter.Add(othersStarter, &gc.FireStarter{})
	world.Components.LocationInBackpack.Add(othersStarter, &gc.LocationInBackpack{Owner: other})
	_, ok = query.FireStarterOf(world, player)
	assert.False(t, ok, "他人の火種は数えない")

	equippedStarter := world.ECS.NewEntity()
	world.Components.FireStarter.Add(equippedStarter, &gc.FireStarter{})
	world.Components.LocationEquipped.Add(equippedStarter, &gc.LocationEquipped{Owner: player})
	got, ok := query.FireStarterOf(world, player)
	require.True(t, ok)
	assert.Equal(t, equippedStarter, got, "装備した火種も使う")
}

func TestFireStarterOf_オフの物から残量の少ない順に選ぶ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	starter := func(charge int, on bool) ecs.Entity {
		e := world.ECS.NewEntity()
		world.Components.FireStarter.Add(e, &gc.FireStarter{})
		if charge > 0 {
			world.Components.Charge.Add(e, &gc.Charge{Max: 600, Current: charge})
			world.Components.LightSource.Add(e, &gc.LightSource{Radius: 6, Enabled: on})
		}
		world.Components.LocationInBackpack.Add(e, &gc.LocationInBackpack{Owner: player})
		return e
	}

	onLow := starter(100, true)
	got, ok := query.FireStarterOf(world, player)
	require.True(t, ok)
	assert.Equal(t, onLow, got, "オンの物しか無ければそれを使う")

	starter(600, false)
	offLow := starter(400, false)
	got, _ = query.FireStarterOf(world, player)
	assert.Equal(t, offLow, got, "オンの物より先に、オフの物を残量の少ない順に使う")

	endless := starter(0, true)
	got, _ = query.FireStarterOf(world, player)
	assert.Equal(t, endless, got, "残量を持たない物を最初に使う")
}

func TestFireStarterOf_尽きた火種は選ばない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	empty := world.ECS.NewEntity()
	world.Components.FireStarter.Add(empty, &gc.FireStarter{})
	world.Components.Charge.Add(empty, &gc.Charge{Max: 600, Current: 0})
	world.Components.LocationInBackpack.Add(empty, &gc.LocationInBackpack{Owner: player})

	_, ok := query.FireStarterOf(world, player)
	assert.False(t, ok, "尽きた物しか無ければ火を点けられない")

	full := world.ECS.NewEntity()
	world.Components.FireStarter.Add(full, &gc.FireStarter{})
	world.Components.Charge.Add(full, &gc.Charge{Max: 600, Current: 600})
	world.Components.LocationInBackpack.Add(full, &gc.LocationInBackpack{Owner: player})
	got, ok := query.FireStarterOf(world, player)
	require.True(t, ok)
	assert.Equal(t, full, got, "残量の少ない順でも、尽きた物は飛ばす")
}

func TestBurnEfficiency_炉は炉の効率を使い地面直の火は定数を使う(t *testing.T) {
	t.Parallel()
	tests := []struct {
		id   string
		want int
	}{
		{id: "fire", want: query.GroundBurnEfficiency},
		{id: "brazier", want: 100},
		{id: "fireplace", want: 150},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			fire, err := lifecycle.SpawnProp(world, tt.id, 3, 3)
			require.NoError(t, err)
			assert.Equal(t, tt.want, query.BurnEfficiency(world, fire))
		})
	}
}

func TestIsUnlitHearth_炉の熱と灯りは火の入っている間だけ効く(t *testing.T) {
	t.Parallel()
	tests := []struct {
		id     string
		warmth float64
	}{
		{id: "fireplace", warmth: 1.0},
		{id: "brazier", warmth: 0.6},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			hearth, err := lifecycle.SpawnProp(world, tt.id, 3, 3)
			require.NoError(t, err)
			player := world.ECS.NewEntity()

			assert.True(t, query.IsUnlitHearth(world, hearth))
			assert.Zero(t, query.HeatSourceWarmthAt(world, 4, 3))
			assert.False(t, query.LightLit(world, player, hearth))

			world.Components.Burning.Add(hearth, &gc.Burning{Remaining: 5})
			assert.False(t, query.IsUnlitHearth(world, hearth))
			assert.InDelta(t, tt.warmth, query.HeatSourceWarmthAt(world, 4, 3), 1e-9)
			assert.True(t, query.LightLit(world, player, hearth))
		})
	}
}
