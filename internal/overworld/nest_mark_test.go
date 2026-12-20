package overworld

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNestMarks_壊れていないスポナーを施設の印に詰め替える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnProp(world, "enemy_spawner", 5, 5)
	require.NoError(t, err)
	broken, err := lifecycle.SpawnProp(world, "enemy_spawner", 9, 9)
	require.NoError(t, err)
	world.Components.Dead.Add(broken, &gc.Dead{})

	assert.Equal(t, []NestMark{{Tile: plane.Coord[consts.Tile]{X: 5, Y: 5}, Facility: "nest"}}, NestMarks(world))
}
