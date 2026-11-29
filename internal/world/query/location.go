package query

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// HasStorageItems は収納に中身が1つでもあるかを返す。1つ見つけ次第打ち切るので、
// スライスを組む GetStorageItems と違い確保が無く、有無判定だけの用途に向く。
func HasStorageItems(world w.World, storage ecs.Entity) bool {
	q := ecs.NewFilter1[gc.LocationInStorage](world.ECS).Query()
	for q.Next() {
		if world.Components.LocationInStorage.Get(q.Entity()).Owner == storage {
			q.Close()
			return true
		}
	}
	return false
}

// GetStorageItems は収納内のアイテムを取得する
func GetStorageItems(world w.World, storage ecs.Entity) []ecs.Entity {
	var items []ecs.Entity
	itemsQuery := ecs.NewFilter1[gc.LocationInStorage](world.ECS).Query()
	for itemsQuery.Next() {
		entity := itemsQuery.Entity()
		loc := world.Components.LocationInStorage.Get(entity)
		if loc.Owner == storage {
			items = append(items, entity)
		}
	}
	return items
}

// GetEntityWeight はエンティティ1個の重量を返す。1個1エンティティなので個数は掛けない。
// 総重量は所有エンティティを1個ずつ合算して求める。
func GetEntityWeight(world w.World, entity ecs.Entity) consts.Milligram {
	if !world.Components.Weight.Has(entity) {
		return 0
	}
	return world.Components.Weight.Get(entity).Milligram
}

// GetStorageCurrentWeight は収納の現在重量を返す
func GetStorageCurrentWeight(world w.World, storage ecs.Entity) consts.Milligram {
	if !world.Components.WeightCapacity.Has(storage) {
		return 0
	}
	return world.Components.WeightCapacity.Get(storage).Current
}

// CanAddToStorage は収納にアイテムを追加できるか判定する
func CanAddToStorage(world w.World, storage ecs.Entity, item ecs.Entity) bool {
	if !world.Components.WeightCapacity.Has(storage) {
		return false
	}
	wc := world.Components.WeightCapacity.Get(storage)
	return wc.Current+GetEntityWeight(world, item) <= wc.Max
}

// CanAddStackToStorage は items をまとめて収納に追加できるか、合計重量で判定する。
// スタック丸ごとの移動可否を1回で判定するために使う。
func CanAddStackToStorage(world w.World, storage ecs.Entity, items []ecs.Entity) bool {
	if !world.Components.WeightCapacity.Has(storage) {
		return false
	}
	var total consts.Milligram
	for _, it := range items {
		total += GetEntityWeight(world, it)
	}
	wc := world.Components.WeightCapacity.Get(storage)
	return wc.Current+total <= wc.Max
}

// StorableCount は items の先頭から何個まで収納に追加できるかを、合計重量で数えて返す。
// 束から個数を選んで入れるときの上限に使う
func StorableCount(world w.World, storage ecs.Entity, items []ecs.Entity) int {
	if !world.Components.WeightCapacity.Has(storage) {
		return 0
	}
	wc := world.Components.WeightCapacity.Get(storage)
	total := wc.Current
	for i, it := range items {
		total += GetEntityWeight(world, it)
		if total > wc.Max {
			return i
		}
	}
	return len(items)
}

// RemainsAt は coord にある跡を返す。無ければ false
func RemainsAt(world w.World, coord consts.Coord[consts.Tile]) (ecs.Entity, bool) {
	q := ActiveFilter2[gc.GridElement, gc.Remains](world).Query()
	defer q.Close()
	for q.Next() {
		if world.Components.GridElement.Get(q.Entity()).Coord == coord {
			return q.Entity(), true
		}
	}
	return gc.InvalidEntity, false
}
