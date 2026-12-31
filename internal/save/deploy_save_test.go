package save

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSaveWorld_停めているか運転しているかをロードで復元する(t *testing.T) {
	t.Parallel()
	sm, err := NewSerializationManager(WithSaveDir(t.TempDir()))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	_, err = lifecycle.SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	driven, err := lifecycle.SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 20, Y: 10})
	require.NoError(t, err)
	lifecycle.StartDriving(world, driven)
	require.NoError(t, sm.SaveWorld(world, "slot1"))

	fresh := testutil.InitTestWorld(t)
	require.NoError(t, sm.LoadWorld(fresh, "slot1"))

	parked := map[plane.Coord[consts.Tile]]bool{}
	q := ecs.NewFilter2[gc.Vehicle, gc.GridElement](fresh.ECS).Query()
	for q.Next() {
		_, g := q.Get()
		parked[g.Coord] = fresh.Components.Deployed.Has(q.Entity())
	}
	assert.Equal(t, map[plane.Coord[consts.Tile]]bool{{X: 10, Y: 10}: true, {X: 20, Y: 10}: false}, parked)
}

func TestSaveWorld_車体の設備と容器の中身と燃料をロードで復元する(t *testing.T) {
	t.Parallel()
	sm, err := NewSerializationManager(WithSaveDir(t.TempDir()))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	vehicle, err := lifecycle.SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{}, "ash")
	require.NoError(t, err)
	chest, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, vehicle, chest, world.Components.GridElement.Get(vehicle).Add(plane.Coord[consts.Tile]{X: -2, Y: 3}))
	require.NoError(t, err)
	_, err = lifecycle.SpawnStorageItem(world, "garlic_bread", 1, chest)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(vehicle).Amount = 1234
	require.NoError(t, sm.SaveWorld(world, "slot1"))

	fresh := testutil.InitTestWorld(t)
	require.NoError(t, sm.LoadWorld(fresh, "slot1"))

	loaded, ok := query.ActiveVehicle(fresh)
	require.True(t, ok)
	assert.Equal(t, gc.EnergyStore{Kind: rawschema.EnergyKindHeat, Amount: 1234}, *fresh.Components.EnergyStore.Get(loaded))
	got := map[plane.Coord[consts.Tile]]string{}
	var contents []string
	frames := 0
	for _, f := range query.BodyFacilities(fresh, loaded) {
		if fresh.Components.VehicleFrame.Has(f) {
			frames++
			continue
		}
		got[fresh.Components.GridElement.Get(f).Coord] = query.SourceIDOf(fresh, f)
		for _, item := range query.GetStorageItems(fresh, f) {
			contents = append(contents, query.SourceIDOf(fresh, item))
		}
	}
	assert.Equal(t, map[plane.Coord[consts.Tile]]string{
		{X: 10, Y: 10}: "deployable_cube_controls",
		{X: 8, Y: 13}:  "deployable_storage",
	}, got, "操縦盤と容器が相対位置を保って戻る")
	assert.Equal(t, 12, frames, "枠も戻る")
	assert.Equal(t, []string{"garlic_bread"}, contents, "容器の中身も戻る")
}

func TestSaveWorld_点け消しとためて使う物をロードで復元する(t *testing.T) {
	t.Parallel()
	sm, err := NewSerializationManager(WithSaveDir(t.TempDir()))
	require.NoError(t, err)

	world := testutil.InitTestWorld(t)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	heater, err := lifecycle.SpawnBackpackItem(world, "deployable_heater", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, vehicle, heater, plane.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	world.Components.Switch.Get(heater).On = true
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	world.Components.Switch.Get(lantern).On = true
	world.Components.EnergyStore.Get(lantern).Amount = 700
	hearth, err := lifecycle.SpawnProp(world, "brazier", 3, 3)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(hearth).Amount = 40
	require.NoError(t, sm.SaveWorld(world, "slot1"))

	fresh := testutil.InitTestWorld(t)
	require.NoError(t, sm.LoadWorld(fresh, "slot1"))

	type energy struct {
		ID       string
		Switch   gc.Switch
		Store    *gc.EnergyStore
		Consumer gc.EnergyConsumer
	}
	var got []energy
	q := ecs.NewFilter2[gc.Switch, gc.EnergyConsumer](fresh.ECS).Query()
	for q.Next() {
		sw, consumer := q.Get()
		e := energy{ID: query.SourceIDOf(fresh, q.Entity()), Switch: *sw, Consumer: *consumer}
		if fresh.Components.EnergyStore.Has(q.Entity()) {
			e.Store = fresh.Components.EnergyStore.Get(q.Entity())
		}
		got = append(got, e)
	}
	assert.ElementsMatch(t, []energy{
		{ID: "deployable_heater", Switch: gc.Switch{On: true}, Consumer: gc.EnergyConsumer{Kind: rawschema.EnergyKindHeat, PerMinute: 3}},
		{ID: "hand_lantern", Switch: gc.Switch{On: true}, Store: &gc.EnergyStore{Kind: rawschema.EnergyKindOil, Amount: 700}, Consumer: gc.EnergyConsumer{Kind: rawschema.EnergyKindOil, PerMinute: 1}},
		{ID: "brazier", Switch: gc.Switch{On: false}, Store: &gc.EnergyStore{Kind: rawschema.EnergyKindHeat, Amount: 40}, Consumer: gc.EnergyConsumer{Kind: rawschema.EnergyKindHeat, PerMinute: 1, Ignite: true}},
		{ID: "torch", Switch: gc.Switch{On: true}, Store: &gc.EnergyStore{Kind: rawschema.EnergyKindHeat, Amount: 600}, Consumer: gc.EnergyConsumer{Kind: rawschema.EnergyKindHeat, PerMinute: 1, Ignite: true}},
	}, got, "最初の松明も含め、スイッチ・ためた量・使う量が戻る")
}

func TestSaveWorld_燃料の蓄えと携行缶の残りをロードで復元する(t *testing.T) {
	t.Parallel()
	sm, err := NewSerializationManager(WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	world := testutil.InitTestWorld(t)
	world.Components.Player.Add(world.ECS.NewEntity(), &gc.Player{})
	reserve, err := lifecycle.SpawnProp(world, "fuel_reserve", 3, 3)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(reserve).Amount = 17000
	can, err := lifecycle.SpawnBackpackItem(world, "fuel_can", 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(can).Amount = 4321
	require.NoError(t, sm.SaveWorld(world, "slot1"))

	fresh := testutil.InitTestWorld(t)
	require.NoError(t, sm.LoadWorld(fresh, "slot1"))

	got := map[string]gc.EnergyStore{}
	q := ecs.NewFilter1[gc.EnergyStore](fresh.ECS).Query()
	for q.Next() {
		got[query.SourceIDOf(fresh, q.Entity())] = *q.Get()
	}
	assert.Equal(t, map[string]gc.EnergyStore{
		"fuel_reserve": {Kind: rawschema.EnergyKindOil, Amount: 17000},
		"fuel_can":     {Kind: rawschema.EnergyKindOil, Amount: 4321},
	}, got)
}
