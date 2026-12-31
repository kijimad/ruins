package systems

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPassTurnEnd_VehicleDriverSystemが車体から外れた運転を停める(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	tests := []struct {
		name       string
		player     plane.Coord[consts.Tile]
		wantParked bool
	}{
		{"乗り物の位置なら運転したまま", center, false},
		{"位置でない車体のマスでも運転したまま", center.Add(plane.Coord[consts.Tile]{X: -2, Y: 3}), false},
		{"車体から外れていれば停める", center.Add(plane.Coord[consts.Tile]{X: 5}), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t, testutil.WithUI())
			_, err := lifecycle.SpawnPlayer(world, tt.player, "ash")
			require.NoError(t, err)
			vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
			require.NoError(t, err)
			lifecycle.StartDriving(world, vehicle)

			world.Schedule, world.Drawing, err = NewSchedule(world)
			require.NoError(t, err)

			require.NoError(t, world.Schedule.Run(world, w.PassTurnEnd))
			assert.Equal(t, tt.wantParked, world.Components.Deployed.Has(vehicle))
		})
	}
}
