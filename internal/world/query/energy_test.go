package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsWorking(t *testing.T) {
	t.Parallel()
	floor := func(e, _ ecs.Entity, world w.World) {
		world.Components.GridElement.Add(e, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}})
	}
	tests := []struct {
		name   string
		on     *bool
		amount *gc.EnergyAmount
		place  func(e, owner ecs.Entity, world w.World)
		want   bool
	}{
		{name: "スイッチを持たない床の物は働く", place: floor, want: true},
		{name: "オンの床の物は働く", on: new(true), place: floor, want: true},
		{name: "オフの床の物は働かない", on: new(false), place: floor, want: false},
		{name: "オンで残りのある物は働く", on: new(true), amount: new(gc.EnergyAmount(1)), place: floor, want: true},
		{name: "オンでも残りの無い物は働かない", on: new(true), amount: new(gc.EnergyAmount(0)), place: floor, want: false},
		{name: "バックパックの物は働く", on: new(true), place: func(e, o ecs.Entity, world w.World) {
			world.Components.LocationInBackpack.Add(e, &gc.LocationInBackpack{Owner: o})
		}, want: true},
		{name: "手持ち欄の物は働く", on: new(true), place: func(e, o ecs.Entity, world w.World) {
			world.Components.LocationEquipped.Add(e, &gc.LocationEquipped{Owner: o, EquipmentSlot: gc.SlotHand1})
		}, want: true},
		{name: "床にも持ち物にも無い物は働かない", on: new(true), place: func(_, _ ecs.Entity, _ w.World) {}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			owner, e := world.ECS.NewEntity(), world.ECS.NewEntity()
			if tt.on != nil {
				world.Components.Switch.Add(e, &gc.Switch{On: *tt.on})
			}
			if tt.amount != nil {
				world.Components.EnergyStore.Add(e, &gc.EnergyStore{Kind: rawschema.EnergyKindOil, Amount: *tt.amount})
				world.Components.EnergyConsumer.Add(e, &gc.EnergyConsumer{Kind: rawschema.EnergyKindOil, PerMinute: 1})
			}
			tt.place(e, owner, world)
			assert.Equal(t, tt.want, query.IsWorking(world, e))
		})
	}
}

func TestLightLit_消えた光源は働いていても照らさない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	light := world.ECS.NewEntity()
	world.Components.LightSource.Add(light, &gc.LightSource{Radius: 4, Enabled: false})
	world.Components.GridElement.Add(light, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}})
	assert.False(t, query.LightLit(world, light))
	world.Components.LightSource.Get(light).Enabled = true
	assert.True(t, query.LightLit(world, light))
}

func TestEnergySourceOf(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	installed, err := lifecycle.SpawnBackpackItem(world, "deployable_heater", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, vehicle, installed, plane.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	dropped, err := lifecycle.SpawnFieldItem(world, "deployable_heater", 11, 11, 1)
	require.NoError(t, err)
	lantern, err := lifecycle.SpawnFieldItem(world, "hand_lantern", 11, 11, 1)
	require.NoError(t, err)
	hearth, err := lifecycle.SpawnProp(world, "brazier", 9, 9)
	require.NoError(t, err)

	type source struct {
		Entity ecs.Entity
		OK     bool
	}
	got := func(e ecs.Entity) source {
		s, ok := query.EnergySourceOf(world, e)
		return source{s, ok}
	}
	assert.Equal(t, []source{
		{vehicle, true},
		{gc.InvalidEntity, false},
		{lantern, true},
		{hearth, true},
	}, []source{got(installed), got(dropped), got(lantern), got(hearth)},
		"車体に置いた設備は乗り物から、自分にためる物は自分から引く。車体のマスに落ちたアイテムは引けない")
}

func TestRemaining(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	lantern, err := lifecycle.SpawnFieldItem(world, "hand_lantern", 1, 1, 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(lantern).Amount = 750
	broom, err := lifecycle.SpawnFieldItem(world, "broom", 1, 1, 1)
	require.NoError(t, err)
	world.Components.Charge.Get(broom).Current = 20
	hearth, err := lifecycle.SpawnProp(world, "fireplace", 2, 2)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(hearth).Amount = 30
	bread, err := lifecycle.SpawnFieldItem(world, "bread", 1, 1, 1)
	require.NoError(t, err)

	type remaining struct {
		Current, Max int
		OK           bool
	}
	got := func(e ecs.Entity) remaining {
		c, m, ok := query.Remaining(world, e)
		return remaining{c, m, ok}
	}
	assert.Equal(t, []remaining{{750, 1500, true}, {20, 80, true}, {30, 0, true}, {0, 0, false}},
		[]remaining{got(lantern), got(broom), got(hearth), got(bread)},
		"ためる物はためた量、耐久を持つ物は耐久、上限の無い炉は上限0")

	ratio, ok := query.RemainingRatio(world, lantern)
	assert.Equal(t, []any{0.5, true}, []any{ratio, ok})
	_, ok = query.RemainingRatio(world, hearth)
	assert.False(t, ok, "上限の無い物は割合を持たない")
	assert.Equal(t, []string{"750", "20", ""}, []string{query.RemainingMarker(world, lantern), query.RemainingMarker(world, broom), query.RemainingMarker(world, bread)})
}

func TestIsEnergyContainer(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
	oil, err := lifecycle.SpawnBackpackItem(world, "lamp_oil", 1)
	require.NoError(t, err)
	can, err := lifecycle.SpawnBackpackItem(world, "fuel_can", 1)
	require.NoError(t, err)
	battery, err := lifecycle.SpawnBackpackItem(world, "battery", 1)
	require.NoError(t, err)
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	reserve, err := lifecycle.SpawnProp(world, "fuel_reserve", 1, 1)
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", plane.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)

	got := map[ecs.Entity]bool{}
	for _, e := range []ecs.Entity{oil, can, battery, lantern, reserve, vehicle} {
		got[e] = query.IsEnergyContainer(world, e)
	}
	assert.Equal(t, map[ecs.Entity]bool{oil: true, can: true, battery: true, lantern: false, reserve: false, vehicle: false}, got,
		"入れ物は、ためるだけの持ち物。使う灯り、置き物の蓄え、乗り物は入れ物でない")
}

func TestAddableHeat(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	firewood, err := lifecycle.SpawnFieldItem(world, "firewood", 1, 1, 1)
	require.NoError(t, err)
	hearth, err := lifecycle.SpawnProp(world, "brazier", 2, 2)
	require.NoError(t, err)
	torch, err := lifecycle.SpawnFieldItem(world, "torch", 1, 1, 1)
	require.NoError(t, err)
	capacity, ok := query.EnergyCapacity(world, torch)
	require.True(t, ok)

	unbounded := query.AddableHeat(world, hearth, firewood)
	world.Components.EnergyStore.Get(torch).Amount = capacity - 5
	almostFull := query.AddableHeat(world, torch, firewood)
	world.Components.EnergyStore.Get(torch).Amount = capacity
	full := query.AddableHeat(world, torch, firewood)
	assert.Equal(t, []gc.EnergyAmount{gc.EnergyAmount(query.HeatContent(world, firewood)), 5, 0}, []gc.EnergyAmount{unbounded, almostFull, full},
		"上限の無い炉には薪の熱量がそのまま、上限のある松明には空きの分だけ入り、満タンなら0")
}

func TestTransferableEnergy(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	lantern, err := lifecycle.SpawnFieldItem(world, "hand_lantern", 1, 1, 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(lantern).Amount = 1000
	oil, err := lifecycle.SpawnFieldItem(world, "lamp_oil", 1, 1, 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(oil).Amount = 300
	battery, err := lifecycle.SpawnFieldItem(world, "battery", 1, 1, 1)
	require.NoError(t, err)
	torch, err := lifecycle.SpawnFieldItem(world, "torch", 1, 1, 1)
	require.NoError(t, err)
	hearth, err := lifecycle.SpawnProp(world, "fireplace", 2, 2)
	require.NoError(t, err)

	assert.Equal(t, []gc.EnergyAmount{300, 1000, 0, 0, 0}, []gc.EnergyAmount{
		query.TransferableEnergy(world, oil, lantern),
		query.TransferableEnergy(world, lantern, oil),
		query.TransferableEnergy(world, battery, lantern),
		query.TransferableEnergy(world, torch, hearth),
		query.TransferableEnergy(world, lantern, lantern),
	}, "同じ種別の間だけ、受ける側の空きと渡す側の残りの少ない方を移す。熱は移さない")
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

func TestFireStarterOf_使い切りの物から消えている物を残りの少ない順に選ぶ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	lighter := func(amount gc.EnergyAmount, on bool) ecs.Entity {
		e := world.ECS.NewEntity()
		world.Components.FireStarter.Add(e, &gc.FireStarter{})
		world.Components.Switch.Add(e, &gc.Switch{On: on})
		world.Components.EnergyStore.Add(e, &gc.EnergyStore{Kind: rawschema.EnergyKindOil, Amount: amount})
		world.Components.EnergyConsumer.Add(e, &gc.EnergyConsumer{Kind: rawschema.EnergyKindOil, PerMinute: 1})
		world.Components.LocationInBackpack.Add(e, &gc.LocationInBackpack{Owner: player})
		return e
	}

	onLow := lighter(100, true)
	got, ok := query.FireStarterOf(world, player)
	require.True(t, ok)
	assert.Equal(t, onLow, got, "点いている物しか無ければそれを使う")

	lighter(300, false)
	offLow := lighter(200, false)
	got, _ = query.FireStarterOf(world, player)
	assert.Equal(t, offLow, got, "点いている物より先に、消えている物を残りの少ない順に使う")

	match := world.ECS.NewEntity()
	world.Components.FireStarter.Add(match, &gc.FireStarter{})
	world.Components.LocationInBackpack.Add(match, &gc.LocationInBackpack{Owner: player})
	got, _ = query.FireStarterOf(world, player)
	assert.Equal(t, match, got, "使い切りの物を最初に使う")
}

func TestFireStarterOf_着火の量に足りない物は選ばない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	short := world.ECS.NewEntity()
	world.Components.FireStarter.Add(short, &gc.FireStarter{})
	world.Components.EnergyStore.Add(short, &gc.EnergyStore{Kind: rawschema.EnergyKindOil, Amount: query.IgniteEnergyCost - 1})
	world.Components.LocationInBackpack.Add(short, &gc.LocationInBackpack{Owner: player})

	_, ok := query.FireStarterOf(world, player)
	assert.False(t, ok, "油の足りない物しか無ければ火を点けられない")
}
