package systems

import (
	"testing"

	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAnimationSystem_切り替える絵もコマ送りする(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Resources.Config.DisableAnimation = false
	hearth, err := lifecycle.SpawnProp(world, "hearth", 3, 3)
	require.NoError(t, err)
	sys := &AnimationSystem{}

	keys := make([]string, 0, 2)
	for range 2 {
		for range TotalAnimationDuration / 2 {
			require.NoError(t, sys.Update(world))
		}
		keys = append(keys, world.Components.SwitchSprite.Get(hearth).Key)
	}
	assert.Equal(t, []string{"hearth_on_1", "hearth_on_0"}, keys, "2コマを半分の時間ずつ送る")
}
