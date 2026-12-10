package systems

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunTurnEndSystems_登録したDriverSeatSystemが運転席から外れた運転を停める(t *testing.T) {
	t.Parallel()
	center := consts.Coord[consts.Tile]{X: 10, Y: 10}
	tests := []struct {
		name       string
		player     consts.Coord[consts.Tile]
		wantParked bool
	}{
		{"運転席の上なら運転したまま", center, false},
		{"運転席から外れていれば停める", center.Add(consts.Coord[consts.Tile]{X: 5}), true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t, testutil.WithUI())
			_, err := lifecycle.SpawnPlayer(world, tt.player, "ash")
			require.NoError(t, err)
			cube, err := lifecycle.SpawnCube(world, center)
			require.NoError(t, err)
			lifecycle.StartDriving(world, cube)

			updaters, _ := InitializeSystems(world)
			name := (&DriverSeatSystem{}).String()
			sys, ok := updaters[name].(*DriverSeatSystem)
			require.True(t, ok, "InitializeSystems に登録する")
			world.Updaters = map[string]w.Updater{name: sys}

			require.NoError(t, runTurnEndSystems(world))
			assert.Equal(t, tt.wantParked, world.Components.Deployed.Has(cube))
		})
	}
}
