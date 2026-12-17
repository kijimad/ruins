package lifecycle_test

import (
	"math/rand/v2"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAddFuel_炉とキューブは燃やせる物の熱量を受ける(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	hearth, err := lifecycle.SpawnProp(world, "fireplace", 2, 2)
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, plane.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)
	world.Components.EnergyStore.Get(cube).Amount = 0
	// wood 200/kg × 50g で熱量10
	wood := func() ecs.Entity {
		e := world.ECS.NewEntity()
		world.Components.Material.Add(e, &gc.Material{Kind: "wood"})
		world.Components.Weight.Add(e, &gc.Weight{Milligram: 50 * consts.MilligramPerGram})
		return e
	}
	toHearth, toCube := wood(), wood()

	assert.Equal(t, []bool{true, true}, []bool{lifecycle.AddFuel(world, hearth, toHearth), lifecycle.AddFuel(world, cube, toCube)})
	assert.Equal(t, []gc.EnergyAmount{10, 10}, []gc.EnergyAmount{world.Components.EnergyStore.Get(hearth).Amount, world.Components.EnergyStore.Get(cube).Amount},
		"同じ薪は炉にもキューブにも同じ熱量で入る")
	assert.Equal(t, []bool{false, false}, []bool{world.ECS.Alive(toHearth), world.ECS.Alive(toCube)}, "入れた物は燃える")
	assert.False(t, world.Components.Switch.Get(hearth).On, "入れても点かない")
}

// 灯りを持たないキューブへくべ、くべ先でなく燃えた松明の側が視界の写し直しを要求するのを確かめる
func TestAddFuel_点いた松明をくべると持ち主と視界に写し直させる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	world.Components.EnergyStore.Get(cube).Amount = 0
	torch, err := lifecycle.SpawnBackpackItem(world, "torch", 1)
	require.NoError(t, err)
	world.Components.Switch.Get(torch).On = true
	world.Components.StatsChanged.Remove(player)
	query.GetVisionState(world).ConsumePendingUpdate()

	assert.Equal(t, []bool{true, false, true, true}, []bool{
		lifecycle.AddFuel(world, cube, torch),
		world.ECS.Alive(torch),
		world.Components.StatsChanged.Has(player),
		query.GetVisionState(world).ConsumePendingUpdate(),
	})
}

func TestAddFuel_上限まで満ちたキューブには入れない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, plane.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)
	fuel := world.ECS.NewEntity()
	world.Components.Material.Add(fuel, &gc.Material{Kind: "wood"})
	world.Components.Weight.Add(fuel, &gc.Weight{Milligram: 50 * consts.MilligramPerGram})

	assert.False(t, lifecycle.AddFuel(world, cube, fuel))
	assert.True(t, world.ECS.Alive(fuel), "満ちていれば燃やさない")
}

func TestAddFuel_油や電気をためる物には入れない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	lantern, err := lifecycle.SpawnFieldItem(world, "hand_lantern", 1, 1, 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(lantern).Amount = 0
	fuel := world.ECS.NewEntity()
	world.Components.Material.Add(fuel, &gc.Material{Kind: "wood"})
	world.Components.Weight.Add(fuel, &gc.Weight{Milligram: 50 * consts.MilligramPerGram})

	assert.False(t, lifecycle.AddFuel(world, lantern, fuel))
	assert.True(t, world.ECS.Alive(fuel))
}

func TestAddFuel_灯油は中身の割合の熱を足して空で残る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	hearth, err := lifecycle.SpawnProp(world, "brazier", 2, 2)
	require.NoError(t, err)
	oil, err := lifecycle.SpawnFieldItem(world, "lamp_oil", 3, 4, 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(oil).Amount = 750

	require.True(t, lifecycle.AddFuel(world, hearth, oil))
	// 灯油は満タンで熱 500。半分なら 250
	assert.Equal(t, gc.EnergyAmount(250), world.Components.EnergyStore.Get(hearth).Amount, "熱は燃やす前の中身で測る")
	require.True(t, world.ECS.Alive(oil))
	assert.Equal(t, []any{gc.EnergyAmount(0), plane.Coord[consts.Tile]{X: 3, Y: 4}}, []any{world.Components.EnergyStore.Get(oil).Amount, world.Components.GridElement.Get(oil).Coord})
}

func TestAddFuel_バックパックの松明をくべると持ち主に灯りを写し直させる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	torch, err := lifecycle.SpawnBackpackItem(world, "torch", 1)
	require.NoError(t, err)
	hearth, err := lifecycle.SpawnProp(world, "brazier", 6, 5)
	require.NoError(t, err)
	world.Components.StatsChanged.Remove(player)

	require.True(t, lifecycle.AddFuel(world, hearth, torch))
	assert.False(t, world.ECS.Alive(torch))
	assert.True(t, world.Components.StatsChanged.Has(player), "くべた松明の灯りを外す")
}

func TestTransferEnergy(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(lantern).Amount = 100
	world.Components.Switch.Get(lantern).On = true
	oil, err := lifecycle.SpawnBackpackItem(world, "lamp_oil", 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(oil).Amount = 1400
	battery, err := lifecycle.SpawnBackpackItem(world, "battery", 1)
	require.NoError(t, err)

	assert.Equal(t, gc.EnergyAmount(0), lifecycle.TransferEnergy(world, battery, lantern), "種別の違う物の間では移さない")
	assert.Equal(t, gc.EnergyAmount(100), lifecycle.TransferEnergy(world, lantern, oil), "受ける側の空きまで抜く")
	assert.Equal(t, []any{gc.EnergyAmount(0), gc.EnergyAmount(1500), false}, []any{
		world.Components.EnergyStore.Get(lantern).Amount,
		world.Components.EnergyStore.Get(oil).Amount,
		query.IsSwitchedOn(world, lantern),
	}, "抜いて尽きたランタンはスイッチが切れる")

	world.Components.StatsChanged.Remove(player)
	assert.Equal(t, gc.EnergyAmount(1500), lifecycle.TransferEnergy(world, oil, lantern), "渡す側の残りまで満たす")
	assert.True(t, world.Components.StatsChanged.Has(player), "灯りの残りが変わると持ち主に写し直させる")
}

func TestDrainEnergy(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, plane.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)
	world.Components.EnergyStore.Get(cube).Amount = 4

	lifecycle.DrainEnergy(world, cube, 3)
	first := world.Components.EnergyStore.Get(cube).Amount
	lifecycle.DrainEnergy(world, cube, 3)
	assert.Equal(t, []gc.EnergyAmount{1, 0}, []gc.EnergyAmount{first, world.Components.EnergyStore.Get(cube).Amount}, "足りなければ残りを全部引く")
}

func TestConsumeEnergy(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, plane.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)
	world.Components.EnergyStore.Get(cube).Amount = 10

	assert.Equal(t, []any{true, gc.EnergyAmount(4)}, []any{lifecycle.ConsumeEnergy(world, cube, 6), world.Components.EnergyStore.Get(cube).Amount})
	assert.Equal(t, []any{false, gc.EnergyAmount(4)}, []any{lifecycle.ConsumeEnergy(world, cube, 5), world.Components.EnergyStore.Get(cube).Amount}, "足りなければ引かない")
}

func TestSpawnFieldLoot_ためる物は残りが4段階のどれかになる(t *testing.T) {
	t.Parallel()
	tests := []struct {
		rawID string
		want  []gc.EnergyAmount
	}{
		{rawID: "battery", want: []gc.EnergyAmount{250, 500, 750, 1000}},
		{rawID: "flashlight", want: []gc.EnergyAmount{250, 500, 750, 1000}},
		{rawID: "lamp_oil", want: []gc.EnergyAmount{375, 750, 1125, 1500}},
		{rawID: "torch", want: []gc.EnergyAmount{150, 300, 450, 600}},
	}
	for _, tt := range tests {
		t.Run(tt.rawID, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)

			require.NoError(t, lifecycle.SpawnFieldLoot(world, tt.rawID, 3, 4, 40, rand.New(rand.NewPCG(1, 2))))

			seen := map[gc.EnergyAmount]bool{}
			q := ecs.NewFilter1[gc.EnergyStore](world.ECS).Query()
			for q.Next() {
				seen[q.Get().Amount] = true
			}
			got := make([]gc.EnergyAmount, 0, len(seen))
			for v := range seen {
				got = append(got, v)
			}
			assert.ElementsMatch(t, tt.want, got, "40個がそれぞれ別に引かれ、4段階がすべて出る")
		})
	}
}

func TestSpawnFieldLoot_同じ場所に先に置いた物は書き換えない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	first, err := lifecycle.SpawnFieldItem(world, "battery", 3, 4, 1)
	require.NoError(t, err)

	require.NoError(t, lifecycle.SpawnFieldLoot(world, "battery", 3, 4, 20, rand.New(rand.NewPCG(1, 2))))

	assert.Equal(t, gc.EnergyAmount(1000), world.Components.EnergyStore.Get(first).Amount)
}

func TestSpawnFieldLoot_耐久は満タンのまま(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	require.NoError(t, lifecycle.SpawnFieldLoot(world, "broom", 3, 4, 3, rand.New(rand.NewPCG(1, 2))))

	var got []int
	q := ecs.NewFilter1[gc.Charge](world.ECS).Query()
	for q.Next() {
		got = append(got, q.Get().Current)
	}
	assert.Equal(t, []int{80, 80, 80}, got)
}

func TestSpawnStorageLoot_同じ乱数なら同じ残りになる(t *testing.T) {
	t.Parallel()
	amounts := func() []gc.EnergyAmount {
		world := testutil.InitTestWorld(t)
		storage := world.ECS.NewEntity()
		require.NoError(t, lifecycle.SpawnStorageLoot(world, "battery", 6, storage, rand.New(rand.NewPCG(7, 8))))
		var got []gc.EnergyAmount
		q := ecs.NewFilter1[gc.EnergyStore](world.ECS).Query()
		for q.Next() {
			got = append(got, q.Get().Amount)
		}
		return got
	}

	first, second := amounts(), amounts()
	assert.Len(t, first, 6)
	assert.Equal(t, first, second)
}
