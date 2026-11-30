package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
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

// TestCanAddStackToStorage は束の合計重量で追加可否を判定することを固定する。
// 個々には収まる品でも、束の合計が容量を超えるなら丸ごと拒否する
func TestCanAddStackToStorage(t *testing.T) {
	t.Parallel()

	newStorage := func(world w.World, current, capMax string) ecs.Entity {
		storage := world.ECS.NewEntity()
		world.Components.WeightCapacity.Add(storage, &gc.WeightCapacity{
			Current: consts.MustParseWeight(current),
			Max:     consts.MustParseWeight(capMax),
		})
		return storage
	}
	newItems := func(world w.World, each string, count int) []ecs.Entity {
		items := make([]ecs.Entity, count)
		for i := range count {
			e := world.ECS.NewEntity()
			world.Components.Weight.Add(e, &gc.Weight{Milligram: consts.MustParseWeight(each)})
			items[i] = e
		}
		return items
	}

	t.Run("合計が残量ちょうどなら追加できる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		storage := newStorage(world, "4 kg", "10 kg")
		assert.True(t, query.CanAddStackToStorage(world, storage, newItems(world, "2 kg", 3)))
	})

	t.Run("合計が残量を超えるなら丸ごと拒否する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		storage := newStorage(world, "5 kg", "10 kg")
		// 1個2kgは個々には収まるが、3個の合計6kgは残量5kgを超える
		assert.False(t, query.CanAddStackToStorage(world, storage, newItems(world, "2 kg", 3)))
	})

	t.Run("空の束は重さの上限を超えた収納にも追加できる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		storage := newStorage(world, "12 kg", "10 kg")
		assert.True(t, query.CanAddStackToStorage(world, storage, nil))
	})

	t.Run("WeightCapacityが無ければ追加できない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		storage := world.ECS.NewEntity()
		assert.False(t, query.CanAddStackToStorage(world, storage, newItems(world, "1 kg", 1)))
	})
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
}

func TestRemainsAt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		suspended bool
		at        consts.Coord[consts.Tile]
		want      bool
	}{
		{"同じマスの跡を返す", false, consts.Coord[consts.Tile]{X: 3, Y: 4}, true},
		{"違うマスの跡は返さない", false, consts.Coord[consts.Tile]{X: 4, Y: 4}, false},
		{"退避中のステージの跡は返さない", true, consts.Coord[consts.Tile]{X: 3, Y: 4}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			e, err := lifecycle.SpawnRemains(world, "oil_stain", consts.Coord[consts.Tile]{X: 3, Y: 4})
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
