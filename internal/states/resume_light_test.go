package states_test

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/save"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 新規開始の直後に保存しても、ロードした直後から持っている松明が点いて照らすことを固定する。
// 灯りは持ち主へ写さず持った物から読むので、ロードのあとに作り直す物が無い
func TestSaveLoad_ロードした直後に持っている松明が点いている(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	manager, err := save.NewSerializationManager(save.WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	require.NoError(t, manager.SaveWorld(world, "s"))

	loaded := testutil.InitTestWorld(t)
	require.NoError(t, manager.LoadWorld(loaded, "s"))
	p2, err := query.GetPlayerEntity(loaded)
	require.NoError(t, err)

	var lit []bool
	for _, stack := range query.BackpackStacks(loaded, p2) {
		if loaded.Components.LightSource.Has(stack.Rep) {
			lit = append(lit, query.LightLit(loaded, stack.Rep))
		}
	}
	assert.Equal(t, []bool{true}, lit, "ロードした直後に松明が点いている")
}
