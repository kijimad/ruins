package systems

import (
	"testing"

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
		{"点けている暖房は1ターンに3食う", true, 100, 97, true},
		{"ちょうど払える燃料なら払って点いたまま", true, 3, 0, true},
		{"払えなければ払わず消える", true, 2, 2, false},
		{"消えている暖房は食わない", false, 100, 100, false},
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
			world.Components.Switch.Get(heater).On = tt.on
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
	world.Components.Switch.Get(heater).On = true
	assert.Equal(t, 0.5, query.HeatSourceWarmthAt(world, 9, 12), "点けると半径2の内を暖める")
}

func TestRunTurnEndSystems_登録したFacilityFuelSystemが点けた設備の燃料を払う(t *testing.T) {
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
	world.Components.Switch.Get(lamp).On = true
	before := world.Components.Charge.Get(cube).Current

	updaters, _ := InitializeSystems(world)
	name := (&FacilityFuelSystem{}).String()
	sys, ok := updaters[name].(*FacilityFuelSystem)
	require.True(t, ok, "InitializeSystems に登録する")
	world.Updaters = map[string]w.Updater{name: sys}

	require.NoError(t, runTurnEndSystems(world))
	assert.Equal(t, before-1, world.Components.Charge.Get(cube).Current)
}
