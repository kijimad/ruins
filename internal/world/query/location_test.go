package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetStorageItems_収納内のアイテムだけを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	storage := world.ECS.NewEntity()
	otherStorage := world.ECS.NewEntity()

	item := world.ECS.NewEntity()
	world.Components.LocationInStorage.Add(item, &gc.LocationInStorage{Owner: storage})

	otherItem := world.ECS.NewEntity()
	world.Components.LocationInStorage.Add(otherItem, &gc.LocationInStorage{Owner: otherStorage})

	items := query.GetStorageItems(world, storage)
	assert.Equal(t, []ecs.Entity{item}, items)
}

func TestGetStorageItems_収納内が空なら空を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	storage := world.ECS.NewEntity()
	items := query.GetStorageItems(world, storage)
	assert.Empty(t, items)
}

func TestHasStorageItems_中身があればtrueを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	storage := world.ECS.NewEntity()
	item := world.ECS.NewEntity()
	world.Components.LocationInStorage.Add(item, &gc.LocationInStorage{Owner: storage})

	assert.True(t, query.HasStorageItems(world, storage))
}

func TestHasStorageItems_空ならfalseを返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	storage := world.ECS.NewEntity()
	assert.False(t, query.HasStorageItems(world, storage))
}

func TestHasStorageItems_別の収納の中身は数えない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	storage := world.ECS.NewEntity()
	otherStorage := world.ECS.NewEntity()
	item := world.ECS.NewEntity()
	world.Components.LocationInStorage.Add(item, &gc.LocationInStorage{Owner: otherStorage})

	assert.False(t, query.HasStorageItems(world, storage))
}

func TestGetStorageCurrentWeight_WeightCapacityがあれば現在重量を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	storage := world.ECS.NewEntity()
	world.Components.WeightCapacity.Add(storage, &gc.WeightCapacity{
		Current: consts.MustParseWeight("3 kg"),
		Max:     consts.MustParseWeight("10 kg"),
	})

	got := query.GetStorageCurrentWeight(world, storage)
	assert.Equal(t, consts.MustParseWeight("3 kg"), got)
}

func TestGetStorageCurrentWeight_WeightCapacityが無ければ0(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	storage := world.ECS.NewEntity()
	got := query.GetStorageCurrentWeight(world, storage)
	assert.Equal(t, consts.Milligram(0), got)
}

func TestCanAddToStorage_容量内なら追加できる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	storage := world.ECS.NewEntity()
	world.Components.WeightCapacity.Add(storage, &gc.WeightCapacity{
		Current: consts.MustParseWeight("3 kg"),
		Max:     consts.MustParseWeight("10 kg"),
	})

	item := world.ECS.NewEntity()
	world.Components.Weight.Add(item, &gc.Weight{Milligram: consts.MustParseWeight("5 kg")})

	assert.True(t, query.CanAddToStorage(world, storage, item))
}

func TestCanAddToStorage_容量を超えるなら追加できない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	storage := world.ECS.NewEntity()
	world.Components.WeightCapacity.Add(storage, &gc.WeightCapacity{
		Current: consts.MustParseWeight("8 kg"),
		Max:     consts.MustParseWeight("10 kg"),
	})

	item := world.ECS.NewEntity()
	world.Components.Weight.Add(item, &gc.Weight{Milligram: consts.MustParseWeight("5 kg")})

	assert.False(t, query.CanAddToStorage(world, storage, item))
}

func TestCanAddToStorage_残量ちょうどなら追加できる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	storage := world.ECS.NewEntity()
	world.Components.WeightCapacity.Add(storage, &gc.WeightCapacity{
		Current: consts.MustParseWeight("5 kg"),
		Max:     consts.MustParseWeight("10 kg"),
	})

	item := world.ECS.NewEntity()
	world.Components.Weight.Add(item, &gc.Weight{Milligram: consts.MustParseWeight("5 kg")})

	assert.True(t, query.CanAddToStorage(world, storage, item))
}

func TestCanAddToStorage_WeightCapacityが無ければ追加できない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	storage := world.ECS.NewEntity()
	item := world.ECS.NewEntity()

	assert.False(t, query.CanAddToStorage(world, storage, item))
}

func TestStorableCount_束の先頭から収納に入る個数を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	storage := world.ECS.NewEntity()
	world.Components.WeightCapacity.Add(storage, &gc.WeightCapacity{Current: consts.MustParseWeight("5 kg"), Max: consts.MustParseWeight("10 kg")})
	items := make([]ecs.Entity, 4)
	for i := range items {
		items[i] = world.ECS.NewEntity()
		world.Components.Weight.Add(items[i], &gc.Weight{Milligram: consts.MustParseWeight("2 kg")})
	}

	// 残量5kgに1個2kgは2個まで入る
	assert.Equal(t, 2, query.StorableCount(world, storage, items))
	assert.Equal(t, 1, query.StorableCount(world, storage, items[:1]), "束が上限より少なければ束の全部")
	assert.Equal(t, 0, query.StorableCount(world, world.ECS.NewEntity(), items), "WeightCapacityが無ければ入らない")

	over := world.ECS.NewEntity()
	world.Components.WeightCapacity.Add(over, &gc.WeightCapacity{Current: consts.MustParseWeight("12 kg"), Max: consts.MustParseWeight("10 kg")})
	weightless := world.ECS.NewEntity()
	world.Components.Weight.Add(weightless, &gc.Weight{Milligram: 0})
	assert.Equal(t, 0, query.StorableCount(world, over, []ecs.Entity{weightless}), "重さの上限を既に超えた収納には重さ0の品も入らない")
}

func TestRemainsAt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		suspended bool
		at        plane.Coord[consts.Tile]
		want      bool
	}{
		{"同じマスの跡を返す", false, plane.Coord[consts.Tile]{X: 3, Y: 4}, true},
		{"違うマスの跡は返さない", false, plane.Coord[consts.Tile]{X: 4, Y: 4}, false},
		{"退避中のステージの跡は返さない", true, plane.Coord[consts.Tile]{X: 3, Y: 4}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			e, err := lifecycle.SpawnRemains(world, "oil_stain", plane.Coord[consts.Tile]{X: 3, Y: 4})
			require.NoError(t, err)
			if tt.suspended {
				world.Components.Suspended.Add(e, &gc.Suspended{})
			}

			got, ok := query.RemainsAt(world, tt.at)
			assert.Equal(t, tt.want, ok)
			if tt.want {
				assert.Equal(t, e, got)
			}
		})
	}
}
