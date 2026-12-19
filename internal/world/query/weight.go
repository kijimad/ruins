package query

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

const (
	// baseCarryingWeight は基本所持可能重量
	baseCarryingWeight = consts.Milligram(10 * consts.MilligramPerKg)
	// strengthWeightMultiplier は筋力1あたりの追加所持可能重量
	strengthWeightMultiplier = consts.Milligram(2 * consts.MilligramPerKg)
)

// CarriedWeight は owner が持つ物の重さの合計を返す。バックパック・装備・収納の位置で絞って走査する。
// 収納とキューブの中身の重さもこれで数える。装着した設備の重さは数えない
func CarriedWeight(world w.World, owner ecs.Entity) consts.Milligram {
	return ownedWeight[gc.LocationInBackpack](world, owner, func(l *gc.LocationInBackpack) ecs.Entity { return l.Owner }) +
		ownedWeight[gc.LocationEquipped](world, owner, func(l *gc.LocationEquipped) ecs.Entity { return l.Owner }) +
		ownedWeight[gc.LocationInStorage](world, owner, func(l *gc.LocationInStorage) ecs.Entity { return l.Owner })
}

// carriedWeightByOwner は CarriedWeight と同じ物の重さを、持ち主ごとに1回の走査で集める
func carriedWeightByOwner(world w.World) map[ecs.Entity]consts.Milligram {
	byOwner := map[ecs.Entity]consts.Milligram{}
	addOwnedWeights[gc.LocationInBackpack](world, byOwner, func(l *gc.LocationInBackpack) ecs.Entity { return l.Owner })
	addOwnedWeights[gc.LocationEquipped](world, byOwner, func(l *gc.LocationEquipped) ecs.Entity { return l.Owner })
	addOwnedWeights[gc.LocationInStorage](world, byOwner, func(l *gc.LocationInStorage) ecs.Entity { return l.Owner })
	return byOwner
}

func addOwnedWeights[L any](world w.World, byOwner map[ecs.Entity]consts.Milligram, ownerOf func(*L) ecs.Entity) {
	q := ecs.NewFilter2[L, gc.Weight](world.ECS).Query()
	for q.Next() {
		loc, weight := q.Get()
		byOwner[ownerOf(loc)] += weight.Milligram
	}
}

// ownedWeight は位置 L にあり、持ち主が owner の物の重さを足す。退避中のステージにある物も数える
func ownedWeight[L any](world w.World, owner ecs.Entity, ownerOf func(*L) ecs.Entity) consts.Milligram {
	var total consts.Milligram
	q := ecs.NewFilter2[L, gc.Weight](world.ECS).Query()
	for q.Next() {
		loc, weight := q.Get()
		if ownerOf(loc) == owner {
			total += weight.Milligram
		}
	}
	return total
}

// CarryLimit は過積載にならずに運べる重さを、筋力と熟練度から導く。能力値を持たなければ ok は偽
func CarryLimit(world w.World, entity ecs.Entity) (limit consts.Milligram, ok bool) {
	abilities, ok := AbilitiesOf(world, entity)
	if !ok {
		return 0, false
	}
	return carryLimitWith(world, entity, &abilities), true
}

// carryLimitWith は導いた能力値 abilities から運べる重さを求める
func carryLimitWith(world w.World, entity ecs.Entity, abilities *gc.AbilityTotals) consts.Milligram {
	limit := calculateMaxCarryingWeight(*abilities)
	return consts.Milligram(proficiencyValueWith(world, entity, abilities, rawschema.ProficiencyIdMaxWeight).ApplyInt(int(limit)))
}

// calculateMaxCarryingWeight は筋力ステータスから所持可能重量を計算する
func calculateMaxCarryingWeight(abilities gc.AbilityTotals) consts.Milligram {
	return baseCarryingWeight + consts.Milligram(abilities.Strength.Total())*strengthWeightMultiplier
}
