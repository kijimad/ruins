package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpriteKeyOf(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		id     string
		on     bool
		amount gc.EnergyAmount
		want   string
	}{
		{"消えた石組はいつもの絵", "hearth", false, 10, "hearth"},
		{"点いた石組は点いた絵", "hearth", true, 10, "hearth_on"},
		{"点いていても空の石組はいつもの絵", "hearth", true, 0, "hearth"},
		{"切り替える絵を持たない火鉢は点いてもいつもの絵", "brazier", true, 10, "brazier"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			e, err := lifecycle.SpawnProp(world, tt.id, 3, 3)
			require.NoError(t, err)
			world.Components.Switch.Get(e).On = tt.on
			world.Components.EnergyStore.Get(e).Amount = tt.amount
			assert.Equal(t, tt.want, query.SpriteKeyOf(world, e))
		})
	}
}
