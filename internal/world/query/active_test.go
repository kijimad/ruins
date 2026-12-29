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

func TestActiveFilter_退避中を除外し追加除外も効く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	active := world.ECS.NewEntity()
	world.Components.GridElement.Add(active, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}})

	suspended := world.ECS.NewEntity()
	world.Components.GridElement.Add(suspended, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 2, Y: 2}})
	world.Components.Suspended.Add(suspended, &gc.Suspended{})

	tile := world.ECS.NewEntity()
	world.Components.GridElement.Add(tile, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 3}})
	world.Components.Tile.Add(tile, &gc.Tile{})
	world.Components.Passage.Add(tile, &gc.Passage{})
	world.Components.Visibility.Add(tile, &gc.Visibility{})

	// Suspended は除外される。追加除外なし
	var got []ecs.Entity
	q := query.ActiveFilter1[gc.GridElement](world).Query()
	for q.Next() {
		got = append(got, q.Entity())
	}
	assert.Contains(t, got, active, "現ステージのエンティティは含まれる")
	assert.NotContains(t, got, suspended, "Suspended は除外される")
	assert.Contains(t, got, tile, "追加除外なしなら Tile も含まれる")

	// 追加除外 Tile を Without で重ねても効く
	var got2 []ecs.Entity
	q2 := query.ActiveFilter1[gc.GridElement](world).Without(ecs.C[gc.Tile]()).Query()
	for q2.Next() {
		got2 = append(got2, q2.Entity())
	}
	assert.Contains(t, got2, active, "追加除外があっても現ステージは含まれる")
	assert.NotContains(t, got2, suspended, "Suspended は依然除外される")
	assert.NotContains(t, got2, tile, "追加除外の Tile は外れる")
}

func TestActiveFilter3_退避中を除外する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	active := world.ECS.NewEntity()
	world.Components.GridElement.Add(active, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}})
	world.Components.Name.Add(active, &gc.Name{Name: "active"})
	world.Components.Tile.Add(active, &gc.Tile{})
	world.Components.Passage.Add(active, &gc.Passage{})
	world.Components.Visibility.Add(active, &gc.Visibility{})

	suspended := world.ECS.NewEntity()
	world.Components.GridElement.Add(suspended, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 2, Y: 2}})
	world.Components.Name.Add(suspended, &gc.Name{Name: "suspended"})
	world.Components.Tile.Add(suspended, &gc.Tile{})
	world.Components.Passage.Add(suspended, &gc.Passage{})
	world.Components.Visibility.Add(suspended, &gc.Visibility{})
	world.Components.Suspended.Add(suspended, &gc.Suspended{})

	var got []ecs.Entity
	q := query.ActiveFilter3[gc.GridElement, gc.Name, gc.Tile](world).Query()
	for q.Next() {
		got = append(got, q.Entity())
	}
	assert.Contains(t, got, active, "現ステージのエンティティは含まれる")
	assert.NotContains(t, got, suspended, "Suspended は除外される")
}

func TestActiveFilter4_退避中を除外する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	active := world.ECS.NewEntity()
	world.Components.GridElement.Add(active, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}})
	world.Components.Name.Add(active, &gc.Name{Name: "active"})
	world.Components.Tile.Add(active, &gc.Tile{})
	world.Components.Passage.Add(active, &gc.Passage{})
	world.Components.Visibility.Add(active, &gc.Visibility{})
	world.Components.FactionAlly.Add(active, &gc.FactionAlly{})

	suspended := world.ECS.NewEntity()
	world.Components.GridElement.Add(suspended, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 2, Y: 2}})
	world.Components.Name.Add(suspended, &gc.Name{Name: "suspended"})
	world.Components.Tile.Add(suspended, &gc.Tile{})
	world.Components.Passage.Add(suspended, &gc.Passage{})
	world.Components.Visibility.Add(suspended, &gc.Visibility{})
	world.Components.FactionAlly.Add(suspended, &gc.FactionAlly{})
	world.Components.Suspended.Add(suspended, &gc.Suspended{})

	var got []ecs.Entity
	q := query.ActiveFilter4[gc.GridElement, gc.Name, gc.Tile, gc.FactionAlly](world).Query()
	for q.Next() {
		got = append(got, q.Entity())
	}
	assert.Contains(t, got, active, "現ステージのエンティティは含まれる")
	assert.NotContains(t, got, suspended, "Suspended は除外される")
}

func TestInActiveStage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		set  func(t *testing.T, world w.World) ecs.Entity
		want bool
	}{
		{"現ステージの床の物は真", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			item, err := lifecycle.SpawnFieldItem(world, "bread", 3, 3, 1)
			require.NoError(t, err)
			return item
		}, true},
		{"退避した床の物は偽", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			item, err := lifecycle.SpawnFieldItem(world, "bread", 3, 3, 1)
			require.NoError(t, err)
			world.Components.Suspended.Add(item, &gc.Suspended{})
			return item
		}, false},
		{"自分が退避していても持ち主が現ステージにいれば真", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			owner, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			item, err := lifecycle.SpawnItemInBackpack(world, "bread", 1, owner)
			require.NoError(t, err)
			world.Components.Suspended.Add(item, &gc.Suspended{})
			return item
		}, true},
		{"位置を持たない持ち主の持ち物は持ち主が退避していなければ真", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			owner := world.ECS.NewEntity()
			item, err := lifecycle.SpawnItemInBackpack(world, "bread", 1, owner)
			require.NoError(t, err)
			require.False(t, world.Components.GridElement.Has(owner), "持ち主が位置を持たない状態で確かめる")
			return item
		}, true},
		{"持ち主が退避していれば偽", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			owner, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			item, err := lifecycle.SpawnItemInBackpack(world, "bread", 1, owner)
			require.NoError(t, err)
			world.Components.Suspended.Add(owner, &gc.Suspended{})
			return item
		}, false},
		{"退避した収納の中身は偽", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			chest, err := lifecycle.SpawnProp(world, "wood_chest", 3, 3)
			require.NoError(t, err)
			item, err := lifecycle.SpawnStorageItem(world, "bread", 1, chest)
			require.NoError(t, err)
			world.Components.Suspended.Add(chest, &gc.Suspended{})
			return item
		}, false},
		{"自分が退避していても装備している者が現ステージにいれば真", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			owner, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			item, err := lifecycle.SpawnItemInBackpack(world, "hammer", 1, owner)
			require.NoError(t, err)
			lifecycle.MoveToEquip(world, item, owner, gc.SlotHand1)
			world.Components.Suspended.Add(item, &gc.Suspended{})
			return item
		}, true},
		{"装備している者が退避していれば偽", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			owner, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			item, err := lifecycle.SpawnItemInBackpack(world, "hammer", 1, owner)
			require.NoError(t, err)
			lifecycle.MoveToEquip(world, item, owner, gc.SlotHand1)
			world.Components.Suspended.Add(owner, &gc.Suspended{})
			return item
		}, false},
		{"持ち物の収納の中身は持ち主が現ステージにいれば真", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			owner, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			box, err := lifecycle.SpawnItemInBackpack(world, "deployable_storage", 1, owner)
			require.NoError(t, err)
			item, err := lifecycle.SpawnStorageItem(world, "bread", 1, box)
			require.NoError(t, err)
			world.Components.Suspended.Add(item, &gc.Suspended{})
			world.Components.Suspended.Add(box, &gc.Suspended{})
			return item
		}, true},
		{"持ち物の収納の中身は持ち主が退避していれば偽", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			owner, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			box, err := lifecycle.SpawnItemInBackpack(world, "deployable_storage", 1, owner)
			require.NoError(t, err)
			item, err := lifecycle.SpawnStorageItem(world, "bread", 1, box)
			require.NoError(t, err)
			world.Components.Suspended.Add(owner, &gc.Suspended{})
			return item
		}, false},
		{"装着したモジュールはキューブが現ステージにあれば真", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 3, Y: 3})
			require.NoError(t, err)
			owner, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			module, err := lifecycle.SpawnItemInBackpack(world, "cube_fuel_module", 1, owner)
			require.NoError(t, err)
			lifecycle.MoveToInstalled(world, module, cube, 0)
			return module
		}, true},
		{"装着したモジュールはキューブが退避していれば偽", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 3, Y: 3})
			require.NoError(t, err)
			owner, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			module, err := lifecycle.SpawnItemInBackpack(world, "cube_fuel_module", 1, owner)
			require.NoError(t, err)
			lifecycle.MoveToInstalled(world, module, cube, 0)
			world.Components.Suspended.Add(cube, &gc.Suspended{})
			return module
		}, false},
		{"持ち主が循環して上限に達すれば偽", func(_ *testing.T, world w.World) ecs.Entity {
			a := world.ECS.NewEntity()
			b := world.ECS.NewEntity()
			world.Components.LocationInStorage.Add(a, &gc.LocationInStorage{Owner: b})
			world.Components.LocationInStorage.Add(b, &gc.LocationInStorage{Owner: a})
			return a
		}, false},
		{"死んだ持ち主の持ち物は偽", func(t *testing.T, world w.World) ecs.Entity {
			t.Helper()
			owner := world.ECS.NewEntity()
			item, err := lifecycle.SpawnItemInBackpack(world, "bread", 1, owner)
			require.NoError(t, err)
			world.ECS.RemoveEntity(owner)
			return item
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			entity := tt.set(t, world)

			assert.Equal(t, tt.want, query.InActiveStage(world, entity))
		})
	}
}
