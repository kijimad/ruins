package systems

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFireSystem_Update(t *testing.T) {
	t.Parallel()

	t.Run("残量を毎ターン減らす", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		sys := &FireSystem{}

		fire := world.ECS.NewEntity()
		world.Components.Burning.Add(fire, &gc.Burning{Remaining: 3})

		require.NoError(t, sys.Update(world))
		assert.Equal(t, consts.Turn(2), world.Components.Burning.Get(fire).Remaining)

		require.NoError(t, sys.Update(world))
		assert.Equal(t, consts.Turn(1), world.Components.Burning.Get(fire).Remaining)
	})

	t.Run("残量が尽きると鎮火して火が消える", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		sys := &FireSystem{}

		fire := world.ECS.NewEntity()
		world.Components.Burning.Add(fire, &gc.Burning{Remaining: 1})

		// 残量1が0になり火は Dead になる。turn-end の dead_cleanup が Burning ごとエンティティを除去する
		require.NoError(t, sys.Update(world))
		assert.Equal(t, consts.Turn(0), world.Components.Burning.Get(fire).Remaining, "残量が尽きる")
		assert.True(t, world.Components.Dead.Has(fire), "燃え尽きた火は Dead になり dead_cleanup が消す")
	})

	t.Run("燃え尽きるとターンの終わりを待たずに火のマスを通れる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		sys := &FireSystem{}

		fire, err := lifecycle.SpawnProp(world, "fire", 3, 3)
		require.NoError(t, err)
		lifecycle.EnsureMarker(world, world.Components.Burning, fire, &gc.Burning{})
		world.Components.Burning.Get(fire).Remaining = 1
		c := consts.Coord[consts.Tile]{X: 3, Y: 3}
		require.True(t, query.GetSpatialIndex(world).IsBlocked(c), "燃えている火は塞ぐ")

		require.NoError(t, sys.Update(world))
		assert.False(t, query.GetSpatialIndex(world).IsBlocked(c))
	})

	t.Run("燃え尽きると火のあった場所に灰が残る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		sys := &FireSystem{}

		coord := consts.Coord[consts.Tile]{X: 4, Y: 7}
		fire := world.ECS.NewEntity()
		world.Components.Burning.Add(fire, &gc.Burning{Remaining: 1})
		world.Components.GridElement.Add(fire, &gc.GridElement{Coord: coord})
		world.Components.RawID.Add(fire, &gc.RawID{ID: "fire"})

		require.NoError(t, sys.Update(world))
		assert.True(t, world.Components.Dead.Has(fire), "燃え尽きた火は Dead になる")

		var ashesAt int
		q := query.ActiveFilter2[gc.GridElement, gc.RawID](world).Query()
		for q.Next() {
			e := q.Entity()
			if world.Components.RawID.Get(e).ID == "ashes" &&
				world.Components.GridElement.Get(e).Coord == coord {
				ashesAt++
			}
		}
		assert.Equal(t, 1, ashesAt, "燃え尽きた跡には灰が1つ残るべき")
	})

	t.Run("炉は燃え尽きても残り、火の入っていない炉に戻る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		sys := &FireSystem{}

		hearth, err := lifecycle.SpawnProp(world, "fireplace", 3, 3)
		require.NoError(t, err)
		world.Components.Burning.Add(hearth, &gc.Burning{Remaining: 1})

		require.NoError(t, sys.Update(world))
		assert.False(t, world.Components.Burning.Has(hearth))
		assert.False(t, world.Components.Dead.Has(hearth))
		assert.True(t, query.IsUnlitHearth(world, hearth))
	})

	t.Run("座標を持たない火は灰を残さない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		sys := &FireSystem{}

		fire := world.ECS.NewEntity()
		world.Components.Burning.Add(fire, &gc.Burning{Remaining: 1})

		require.NoError(t, sys.Update(world))

		var ashesCount int
		q := query.ActiveFilter1[gc.RawID](world).Query()
		for q.Next() {
			if world.Components.RawID.Get(q.Entity()).ID == "ashes" {
				ashesCount++
			}
		}
		assert.Equal(t, 0, ashesCount, "座標がなければ灰の置き場所がないので残さない")
	})

	t.Run("残量ぶんだけ燃えて最後に鎮火する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		sys := &FireSystem{}

		fire := world.ECS.NewEntity()
		world.Components.Burning.Add(fire, &gc.Burning{Remaining: 3})

		for range 2 {
			require.NoError(t, sys.Update(world))
			assert.False(t, world.Components.Dead.Has(fire), "まだ燃えている")
		}
		// 3ターン目で残量0になり Dead になる
		require.NoError(t, sys.Update(world))
		assert.True(t, world.Components.Dead.Has(fire), "燃え尽きて Dead になる")
	})
}
