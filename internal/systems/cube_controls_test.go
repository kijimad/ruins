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

func TestRunTurnEndSystems_登録したCubeControlsSystemが操縦盤から外れた運転を停める(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	tests := []struct {
		name       string
		player     plane.Coord[consts.Tile]
		wantParked bool
	}{
		{"操縦盤の上なら運転したまま", center, false},
		{"操縦盤から外れていれば停める", center.Add(plane.Coord[consts.Tile]{X: 5}), true},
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
			name := (&CubeControlsSystem{}).String()
			sys, ok := updaters[name].(*CubeControlsSystem)
			require.True(t, ok, "InitializeSystems に登録する")
			world.Updaters = map[string]w.Updater{name: sys}

			require.NoError(t, runTurnEndSystems(world))
			assert.Equal(t, tt.wantParked, world.Components.Deployed.Has(cube))
		})
	}
}
