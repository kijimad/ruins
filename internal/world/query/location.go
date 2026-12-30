package query

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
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

// StorableCount は items の先頭から何個まで収納に追加できるかを、合計重量で数えて返す。
// 束から個数を選んで入れるときの上限に使い、items には同じ束の実体を渡す。重さの上限を持たない収納には入れられないので0を返す
func StorableCount(world w.World, storage ecs.Entity, items []ecs.Entity) int {
	if !world.Components.StorageCapacity.Has(storage) {
		return 0
	}
	limit := world.Components.StorageCapacity.Get(storage).Max
	total := CarriedWeight(world, storage)
	for i, it := range items {
		total += GetEntityWeight(world, it)
		if total > limit {
			return i
		}
	}
	return len(items)
}

// RemainsAt は coord にある跡を返す。無ければ false
func RemainsAt(world w.World, coord plane.Coord[consts.Tile]) (ecs.Entity, bool) {
	q := ActiveFilter2[gc.GridElement, gc.Remains](world).Query()
	defer q.Close()
	for q.Next() {
		if world.Components.GridElement.Get(q.Entity()).Coord == coord {
			return q.Entity(), true
		}
	}
	return gc.InvalidEntity, false
}

// WithBelongings は entities と、それらが持つ物を返す。持つ物は収納の中身・装着したモジュール・バックパックの中身・
// 装備で、持つ物がさらに持つ物もたどる。持つ物は GridElement も StageBound も持たず、座標やステージで集める走査に載らないので、
// 地面に置かれた物を持つ物ごと扱う処理はこれで集める。entities を先に、重なりを除いて見つけた順に並べる
func WithBelongings(world w.World, entities []ecs.Entity) []ecs.Entity {
	if len(entities) == 0 {
		return nil
	}
	seen := make(map[ecs.Entity]bool, len(entities))
	out := make([]ecs.Entity, 0, len(entities))
	for _, e := range entities {
		if !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	for grew := true; grew; {
		grew = false
		for _, e := range ownedBy(world, seen) {
			if !seen[e] {
				seen[e] = true
				out = append(out, e)
				grew = true
			}
		}
	}
	return out
}

// ownedBy は owners のどれかを持ち主とする物を返す
func ownedBy(world w.World, owners map[ecs.Entity]bool) []ecs.Entity {
	var out []ecs.Entity
	out = appendOwned(world, owners, out, func(l *gc.LocationInStorage) ecs.Entity { return l.Owner })
	out = appendOwned(world, owners, out, func(l *gc.LocationInstalled) ecs.Entity { return l.Owner })
	out = appendOwned(world, owners, out, func(l *gc.LocationInBackpack) ecs.Entity { return l.Owner })
	out = appendOwned(world, owners, out, func(l *gc.LocationEquipped) ecs.Entity { return l.Owner })
	return out
}

func appendOwned[L any](world w.World, owners map[ecs.Entity]bool, out []ecs.Entity, owner func(*L) ecs.Entity) []ecs.Entity {
	q := ecs.NewFilter1[L](world.ECS).Query()
	for q.Next() {
		if owners[owner(q.Get())] {
			out = append(out, q.Entity())
		}
	}
	return out
}
