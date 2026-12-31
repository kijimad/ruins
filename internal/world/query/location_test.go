package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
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

func TestStorableCount_束の先頭から収納に入る個数を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	storage := world.ECS.NewEntity()
	world.Components.StorageCapacity.Add(storage, &gc.StorageCapacity{Max: consts.MustParseWeight("10 kg")})
	stored := world.ECS.NewEntity()
	world.Components.Weight.Add(stored, &gc.Weight{Milligram: consts.MustParseWeight("5 kg")})
	world.Components.LocationInStorage.Add(stored, &gc.LocationInStorage{Owner: storage})
	items := make([]ecs.Entity, 4)
	for i := range items {
		items[i] = world.ECS.NewEntity()
		world.Components.Weight.Add(items[i], &gc.Weight{Milligram: consts.MustParseWeight("2 kg")})
	}

	// 残量5kgに1個2kgは2個まで入る
	assert.Equal(t, 2, query.StorableCount(world, storage, items))
	assert.Equal(t, 1, query.StorableCount(world, storage, items[:1]), "束が上限より少なければ束の全部")
	assert.Equal(t, 0, query.StorableCount(world, world.ECS.NewEntity(), items), "StorageCapacityが無ければ入らない")

	over := world.ECS.NewEntity()
	world.Components.StorageCapacity.Add(over, &gc.StorageCapacity{Max: consts.MustParseWeight("10 kg")})
	overStored := world.ECS.NewEntity()
	world.Components.Weight.Add(overStored, &gc.Weight{Milligram: consts.MustParseWeight("12 kg")})
	world.Components.LocationInStorage.Add(overStored, &gc.LocationInStorage{Owner: over})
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

func TestWithBelongings(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		build func(t *testing.T, world w.World) (owners, want []ecs.Entity)
	}{
		{
			name: "owners が空なら空を返す",
			build: func(t *testing.T, world w.World) ([]ecs.Entity, []ecs.Entity) {
				t.Helper()
				owner := world.ECS.NewEntity()
				item := world.ECS.NewEntity()
				world.Components.LocationInBackpack.Add(item, &gc.LocationInBackpack{Owner: owner})
				return nil, nil
			},
		},
		{
			name: "重ねて渡した owners は1つにまとめる",
			build: func(t *testing.T, world w.World) ([]ecs.Entity, []ecs.Entity) {
				t.Helper()
				root := world.ECS.NewEntity()
				return []ecs.Entity{root, root}, []ecs.Entity{root}
			},
		},
		{
			name: "持つ物が持つ物も4種の置き場所をたどる",
			build: func(t *testing.T, world w.World) ([]ecs.Entity, []ecs.Entity) {
				t.Helper()
				vehicle := world.ECS.NewEntity()
				module := world.ECS.NewEntity()
				world.Components.LocationInstalled.Add(module, &gc.LocationInstalled{Owner: vehicle})
				stored := world.ECS.NewEntity()
				world.Components.LocationInStorage.Add(stored, &gc.LocationInStorage{Owner: module})
				packed := world.ECS.NewEntity()
				world.Components.LocationInBackpack.Add(packed, &gc.LocationInBackpack{Owner: stored})
				worn := world.ECS.NewEntity()
				world.Components.LocationEquipped.Add(worn, &gc.LocationEquipped{Owner: packed})
				return []ecs.Entity{vehicle}, []ecs.Entity{vehicle, module, stored, packed, worn}
			},
		},
		{
			name: "owners を渡した順に先に並べ持つ物をあとに並べる",
			build: func(t *testing.T, world w.World) ([]ecs.Entity, []ecs.Entity) {
				t.Helper()
				first := world.ECS.NewEntity()
				second := world.ECS.NewEntity()
				item := world.ECS.NewEntity()
				world.Components.LocationInBackpack.Add(item, &gc.LocationInBackpack{Owner: first})
				return []ecs.Entity{second, first}, []ecs.Entity{second, first, item}
			},
		},
		{
			name: "owners に無い持ち主の物は拾わない",
			build: func(t *testing.T, world w.World) ([]ecs.Entity, []ecs.Entity) {
				t.Helper()
				root := world.ECS.NewEntity()
				mine := world.ECS.NewEntity()
				world.Components.LocationInBackpack.Add(mine, &gc.LocationInBackpack{Owner: root})
				other := world.ECS.NewEntity()
				theirs := world.ECS.NewEntity()
				world.Components.LocationInBackpack.Add(theirs, &gc.LocationInBackpack{Owner: other})
				return []ecs.Entity{root}, []ecs.Entity{root, mine}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			owners, want := tt.build(t, world)
			assert.Equal(t, want, query.WithBelongings(world, owners))
		})
	}
}

//nolint:paralleltest // AllocsPerRun は並列のテストの最中に呼ぶと panic する
func TestWithBelongings_ownersが空なら割り当てない(t *testing.T) {
	world := testutil.InitTestWorld(t)
	owner := world.ECS.NewEntity()
	item := world.ECS.NewEntity()
	world.Components.LocationInBackpack.Add(item, &gc.LocationInBackpack{Owner: owner})
	require.True(t, world.Components.LocationInBackpack.Has(item), "走査すれば当たる持ち物がある")

	allocs := testing.AllocsPerRun(100, func() { query.WithBelongings(world, nil) })

	assert.Zero(t, allocs, "owners が空なら world を走査しない")
}
