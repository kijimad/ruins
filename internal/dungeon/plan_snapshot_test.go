package dungeon

import (
	"testing"

	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestSpawnPlanSnapshot_範囲の外の段はエラー(t *testing.T) {
	t.Parallel()

	for _, index := range []int{-1, 1 << 20} {
		world := testutil.InitTestWorld(t)
		_, err := SpawnPlanSnapshot(world, mapplanner.LayoutPlannerType("small_room"), 1, index)
		require.Error(t, err, "index=%d", index)
	}
}
