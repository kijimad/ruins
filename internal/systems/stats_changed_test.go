package systems

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestStatsChangedSystem_持っている光源をプレイヤーへ転写する は携行光源の中核を固定する。
// 持っている点いた松明の半径がプレイヤーの LightSource に写り、消すか手放すと消灯する。
func TestStatsChangedSystem_持っている光源をプレイヤーへ転写する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	sys := &StatsChangedSystem{}

	// 最初の松明は点いて渡るので照らす
	require.NoError(t, sys.Update(world))
	require.True(t, world.Components.LightSource.Has(player))
	ls := world.Components.LightSource.Get(player)
	assert.Equal(t, []any{true, 6}, []any{ls.Enabled, int(ls.Radius)}, "点いた松明の半径がプレイヤーへ写る")

	var torch ecs.Entity
	for _, stack := range query.BackpackStacks(world, player) {
		if world.Components.LightSource.Has(stack.Rep) {
			torch = stack.Rep
		}
	}
	require.NotEqual(t, ecs.Entity{}, torch)
	lifecycle.SwitchOff(world, torch)
	require.NoError(t, sys.Update(world))
	assert.False(t, world.Components.LightSource.Get(player).Enabled, "消すと消灯する")

	world.Components.Switch.Get(torch).On = true
	lifecycle.MoveUnitsToField(world, torch, 1, plane.Coord[consts.Tile]{X: 5, Y: 5}, player)
	require.NoError(t, sys.Update(world))
	assert.False(t, world.Components.LightSource.Get(player).Enabled, "点いたまま手放しても消灯する")
}
