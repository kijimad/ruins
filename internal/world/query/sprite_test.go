package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/rawschema"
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
		{"点いた石組は点いた絵の最初のコマ", "hearth", true, 10, "hearth_on_0"},
		{"点いていても空の石組はいつもの絵", "hearth", true, 0, "hearth"},
		{"消えた暖炉はいつもの絵", "fireplace", false, 10, "fireplace"},
		{"点いた暖炉は点いた絵", "fireplace", true, 10, "fireplace_on"},
		{"点いた火鉢は点いた絵", "brazier", true, 10, "brazier_on"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			e, err := lifecycle.SpawnProp(world, rawschema.PropId(tt.id), 3, 3)
			require.NoError(t, err)
			world.Components.Switch.Get(e).On = tt.on
			world.Components.EnergyStore.Get(e).Amount = tt.amount
			assert.Equal(t, tt.want, query.SpriteKeyOf(world, e))
		})
	}
}

func TestSpriteOf_切り替えた絵はいつもの絵を書き換えず写しで返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	brazier, err := lifecycle.SpawnProp(world, "brazier", 3, 3)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(brazier).Amount = 10
	world.Components.Switch.Get(brazier).On = true

	assert.Equal(t, []string{"brazier_on", "brazier"}, []string{
		query.SpriteOf(world, brazier).SpriteKey,
		world.Components.SpriteRender.Get(brazier).SpriteKey,
	})
}

func TestSpriteOf_絵を持たない物はnilでキーは空(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	e := world.ECS.NewEntity()
	world.Components.SwitchSprite.Add(e, &gc.SwitchSprite{Key: "hearth_on_0"})
	assert.Nil(t, query.SpriteOf(world, e))
	assert.Empty(t, query.SpriteKeyOf(world, e))
}
