package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
)

func TestPassCostAt(t *testing.T) {
	t.Parallel()
	at := plane.Coord[consts.Tile]{X: 3, Y: 3}

	t.Run("空間インデックスが構築できなければ地形があっても0", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t, testutil.WithStageLevel(gc.Level{}))
		floor := world.ECS.NewEntity()
		world.Components.GridElement.Add(floor, &gc.GridElement{Coord: at})
		world.Components.Passage.Add(floor, &gc.Passage{Passable: true, Cost: 2})
		assert.Equal(t, 0, query.PassCostAt(world, at))
	})

	t.Run("何も無いマスは0", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		assert.Equal(t, 0, query.PassCostAt(world, at))
	})

	t.Run("通れる地形のコストを重ねて足す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		floor := world.ECS.NewEntity()
		world.Components.GridElement.Add(floor, &gc.GridElement{Coord: at})
		world.Components.Passage.Add(floor, &gc.Passage{Passable: true, Cost: 2})
		rubble := world.ECS.NewEntity()
		world.Components.GridElement.Add(rubble, &gc.GridElement{Coord: at})
		world.Components.Passage.Add(rubble, &gc.Passage{Passable: true, Cost: 3})

		assert.Equal(t, 5, query.PassCostAt(world, at))
	})

	t.Run("通れない地形のコストは数えない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		wall := world.ECS.NewEntity()
		world.Components.GridElement.Add(wall, &gc.GridElement{Coord: at})
		world.Components.Passage.Add(wall, &gc.Passage{Passable: false, Cost: 5})

		assert.Equal(t, 0, query.PassCostAt(world, at))
	})

	t.Run("壊れた地形は数えない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		broken := world.ECS.NewEntity()
		world.Components.GridElement.Add(broken, &gc.GridElement{Coord: at})
		world.Components.Passage.Add(broken, &gc.Passage{Passable: true, Cost: 4})
		world.Components.Dead.Add(broken, &gc.Dead{})

		assert.Equal(t, 0, query.PassCostAt(world, at))
	})

	t.Run("退避中のステージの地形は数えない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		floor := world.ECS.NewEntity()
		world.Components.GridElement.Add(floor, &gc.GridElement{Coord: at})
		world.Components.Passage.Add(floor, &gc.Passage{Passable: true, Cost: 2})
		suspended := world.ECS.NewEntity()
		world.Components.GridElement.Add(suspended, &gc.GridElement{Coord: at})
		world.Components.Passage.Add(suspended, &gc.Passage{Passable: true, Cost: 3})
		world.Components.Suspended.Add(suspended, &gc.Suspended{})

		assert.Equal(t, 2, query.PassCostAt(world, at))
	})
}
