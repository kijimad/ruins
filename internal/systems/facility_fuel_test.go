package systems

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFacilityFuelSystem(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		on       bool
		fuel     int
		wantFuel int
		wantOn   bool
	}{
		{"点けている暖房は1ターンに3使う", true, 100, 97, true},
		{"ちょうど足りる燃料なら使って点いたまま", true, 3, 0, true},
		{"足りなければ使わず消える", true, 2, 2, false},
		{"消えている暖房は使わない", false, 100, 100, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
			require.NoError(t, err)
			heater, err := lifecycle.SpawnBackpackItem(world, "deployable_heater", 1)
			require.NoError(t, err)
			_, err = lifecycle.PlaceFacility(world, cube, heater, consts.Coord[consts.Tile]{X: 9, Y: 11})
			require.NoError(t, err)
			world.Components.FacilitySwitch.Get(heater).On = tt.on
			world.Components.Charge.Get(cube).Current = tt.fuel

			require.NoError(t, (&FacilityFuelSystem{}).Update(world))
			assert.Equal(t, tt.wantFuel, world.Components.Charge.Get(cube).Current)
			assert.Equal(t, tt.wantOn, query.IsSwitchedOn(world, heater))
		})
	}
}

func TestHeatSourceWarmthAt_車体の暖房は点けている間だけ暖める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	heater, err := lifecycle.SpawnBackpackItem(world, "deployable_heater", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, heater, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)

	assert.Equal(t, 0.0, query.HeatSourceWarmthAt(world, 9, 12), "消えている間は暖めない")
	world.Components.FacilitySwitch.Get(heater).On = true
	assert.Equal(t, 0.5, query.HeatSourceWarmthAt(world, 9, 12), "点けると半径2の内を暖める")
}

func TestFacilityFuelSystem_分の切れ目のターンにだけ燃料を使う(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		turn consts.Turn
		want int
	}{
		{"分の切れ目のターンは使う", consts.Minute, 97},
		{"分の途中のターンは使わない", consts.Minute + 1, 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
			require.NoError(t, err)
			heater, err := lifecycle.SpawnBackpackItem(world, "deployable_heater", 1)
			require.NoError(t, err)
			_, err = lifecycle.PlaceFacility(world, cube, heater, consts.Coord[consts.Tile]{X: 9, Y: 11})
			require.NoError(t, err)
			world.Components.FacilitySwitch.Get(heater).On = true
			world.Components.Charge.Get(cube).Current = 100
			query.GetGameTime(world).TotalTurns = tt.turn

			require.NoError(t, (&FacilityFuelSystem{}).Update(world))
			assert.Equal(t, tt.want, world.Components.Charge.Get(cube).Current)
		})
	}
}

func TestRunTurnEndSystems_登録したFacilityFuelSystemが点けた設備の燃料を使う(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	lamp, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, lamp, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	world.Components.FacilitySwitch.Get(lamp).On = true
	before := world.Components.Charge.Get(cube).Current

	updaters, _ := InitializeSystems(world)
	name := (&FacilityFuelSystem{}).String()
	sys, ok := updaters[name].(*FacilityFuelSystem)
	require.True(t, ok, "InitializeSystems に登録する")
	world.Updaters = map[string]w.Updater{name: sys}

	require.NoError(t, runTurnEndSystems(world))
	assert.Equal(t, before-1, world.Components.Charge.Get(cube).Current)
}

func TestFacilityFuelSystem_足りないときはIDの若い設備から使う(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	lamp, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	heater, err := lifecycle.SpawnBackpackItem(world, "deployable_heater", 1)
	require.NoError(t, err)
	require.Less(t, lamp.ID(), heater.ID())
	_, err = lifecycle.PlaceFacility(world, cube, heater, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, lamp, consts.Coord[consts.Tile]{X: 8, Y: 12})
	require.NoError(t, err)
	world.Components.FacilitySwitch.Get(lamp).On = true
	world.Components.FacilitySwitch.Get(heater).On = true
	world.Components.Charge.Get(cube).Current = 3

	require.NoError(t, (&FacilityFuelSystem{}).Update(world))
	assert.Equal(t, []any{2, true, false}, []any{
		world.Components.Charge.Get(cube).Current,
		query.IsSwitchedOn(world, lamp),
		query.IsSwitchedOn(world, heater),
	}, "作業灯が1使い、残り2ではストーブに足りない")
}

func TestFacilityFuelSystem_車体から外れた設備は消して外れたとログに出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	lamp, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, lamp, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	world.Components.FacilitySwitch.Get(lamp).On = true
	world.Components.GridElement.Get(lamp).Coord = consts.Coord[consts.Tile]{X: 30, Y: 30}

	require.NoError(t, (&FacilityFuelSystem{}).Update(world))
	assert.False(t, query.IsSwitchedOn(world, lamp))
	assert.Equal(t, []string{query.T(world, "%s went out because it is off the cube body.", "Work Lamp")}, query.GetGameLog(world).GetHistory())
}

func TestCollectLitLights_車体の作業灯は点けている間だけ照らす(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	lamp, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, lamp, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)

	assert.Empty(t, collectLitLights(world), "消えている間は照らさない")
	world.Components.FacilitySwitch.Get(lamp).On = true
	lights := collectLitLights(world)
	require.Len(t, lights, 1)
	assert.Equal(t, []any{consts.Coord[consts.Tile]{X: 9, Y: 11}, consts.Tile(4)}, []any{lights[0].pos.Coord, lights[0].light.Radius})
}

func TestFacilityFuelSystem_車体のマスに落ちたアイテムの設備は消えていて燃料を使わず照らさない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	lamp, err := lifecycle.SpawnFieldItem(world, "deployable_lamp", 9, 11, 1)
	require.NoError(t, err)
	before := world.Components.Charge.Get(cube).Current

	require.NoError(t, (&FacilityFuelSystem{}).Update(world))
	assert.Equal(t, gc.FacilitySwitch{On: false}, *world.Components.FacilitySwitch.Get(lamp))
	assert.Equal(t, before, world.Components.Charge.Get(cube).Current)
	assert.Empty(t, collectLitLights(world))
}
