package states

import (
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

func TestVehicleModuleChoiceAt_装着済みは先頭が外す(t *testing.T) {
	t.Parallel()

	installed := ecs.Entity{}
	c0 := ecs.Entity{}
	props := VehicleModuleSelectProps{Candidates: []ecs.Entity{c0}, Installed: &installed}

	got, ok := vehicleModuleChoiceAt(props, 0)
	require.True(t, ok)
	assert.True(t, got.remove, "先頭は外す")

	got, ok = vehicleModuleChoiceAt(props, 1)
	require.True(t, ok)
	assert.False(t, got.remove, "候補は外すの後ろへ詰まる")

	_, ok = vehicleModuleChoiceAt(props, 2)
	assert.False(t, ok, "範囲外は false")
}

func TestVehicleModuleChoiceAt_空きは候補だけ(t *testing.T) {
	t.Parallel()

	c0 := ecs.Entity{}
	props := VehicleModuleSelectProps{Candidates: []ecs.Entity{c0}, Installed: nil}

	got, ok := vehicleModuleChoiceAt(props, 0)
	require.True(t, ok)
	assert.False(t, got.remove, "空きスロットは先頭から候補")
}

func TestVehicleModuleMenuFetch_スロット範囲外はエラー(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle := world.ECS.NewEntity()

	m := world.ECS.NewEntity()
	world.Components.VehicleModule.Add(m, &gc.VehicleModule{FuelCapacityBonus: 100})
	world.Components.LocationInstalled.Add(m, &gc.LocationInstalled{Owner: vehicle, Slot: 99})

	st := &VehicleModuleMenuState{vehicle: vehicle}
	_, err := st.Fetch(world)
	require.Error(t, err, "範囲外スロットは握りつぶさず error で返す")
}

func TestVehicleModuleMenuFetch_スロット重複はエラー(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle := world.ECS.NewEntity()

	// 同じスロット0を指す2モジュールは不整合。片方を黙って捨てず error で返す
	for range 2 {
		m := world.ECS.NewEntity()
		world.Components.VehicleModule.Add(m, &gc.VehicleModule{FuelCapacityBonus: 100})
		world.Components.LocationInstalled.Add(m, &gc.LocationInstalled{Owner: vehicle, Slot: 0})
	}

	st := &VehicleModuleMenuState{vehicle: vehicle}
	_, err := st.Fetch(world)
	require.Error(t, err, "スロット重複は握りつぶさず error で返す")
}

func TestApplyVehicleModuleChoice_プレイヤー不在はエラー(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle := world.ECS.NewEntity()

	m := world.ECS.NewEntity()
	world.Components.VehicleModule.Add(m, &gc.VehicleModule{FuelCapacityBonus: 100})

	// プレイヤーを用意しない。装着先の解決に必要なので握りつぶさず error で返す
	err := applyVehicleModuleChoice(world, vehicle, 0, vehicleModuleChoice{entity: m}, nil)
	require.Error(t, err, "プレイヤー不在は握りつぶさず error で返す")
}

func TestApplyVehicleModuleChoice_バックパックから装着する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})

	m := world.ECS.NewEntity()
	world.Components.VehicleModule.Add(m, &gc.VehicleModule{FuelCapacityBonus: 100})
	world.Components.LocationInBackpack.Add(m, &gc.LocationInBackpack{Owner: player})

	err = applyVehicleModuleChoice(world, vehicle, 0, vehicleModuleChoice{entity: m}, nil)
	require.NoError(t, err)

	assert.True(t, world.Components.LocationInstalled.Has(m), "装着で LocationInstalled が付く")
	assert.Equal(t, 0, world.Components.LocationInstalled.Get(m).Slot, "指定スロットに入る")
	assert.False(t, world.Components.LocationInBackpack.Has(m), "バックパックからは外れる")
	capacity, ok := query.VehicleFuelCapacity(world, vehicle)
	require.True(t, ok)
	assert.Equal(t, consts.Heat(3100), capacity, "キューブの行の容量3000に、装着で燃料タンクが広がる")
}

func TestApplyVehicleModuleChoice_外してバックパックへ戻す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})

	m := world.ECS.NewEntity()
	world.Components.VehicleModule.Add(m, &gc.VehicleModule{FuelCapacityBonus: 100})
	world.Components.LocationInstalled.Add(m, &gc.LocationInstalled{Owner: vehicle})

	err = applyVehicleModuleChoice(world, vehicle, 0, vehicleModuleChoice{remove: true}, &m)
	require.NoError(t, err)

	assert.True(t, world.Components.LocationInBackpack.Has(m), "外すとバックパックへ戻る")
	assert.False(t, world.Components.LocationInstalled.Has(m), "装着は外れる")
	capacity, ok := query.VehicleFuelCapacity(world, vehicle)
	require.True(t, ok)
	assert.Equal(t, consts.Heat(3000), capacity, "外すとキューブの行の容量へ戻る")
}

func TestApplyVehicleModuleChoice_スロットを外しても他は繰り上がらない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})

	backpackModule := func() ecs.Entity {
		e := world.ECS.NewEntity()
		world.Components.VehicleModule.Add(e, &gc.VehicleModule{FuelCapacityBonus: 100})
		world.Components.LocationInBackpack.Add(e, &gc.LocationInBackpack{Owner: player})
		return e
	}

	// スロット0と1にモジュールを装着する
	m0 := backpackModule()
	require.NoError(t, applyVehicleModuleChoice(world, vehicle, 0, vehicleModuleChoice{entity: m0}, nil))
	m1 := backpackModule()
	require.NoError(t, applyVehicleModuleChoice(world, vehicle, 1, vehicleModuleChoice{entity: m1}, nil))

	// スロット0を外す。スロット1のモジュールはスロット1のまま繰り上がらない
	require.NoError(t, applyVehicleModuleChoice(world, vehicle, 0, vehicleModuleChoice{remove: true}, &m0))

	require.True(t, world.Components.LocationInstalled.Has(m1))
	assert.Equal(t, 1, world.Components.LocationInstalled.Get(m1).Slot, "スロット1のまま繰り上がらない")
}
