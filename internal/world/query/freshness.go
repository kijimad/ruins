package query

import (
	"math"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// 劣化の速さの調整値
const (
	// perishFrozenTemp はこれ以下で食料が凍り、劣化が止まる気温。℃
	perishFrozenTemp = 0
	// perishRefTemp は劣化の速さが基準の 1 になる気温。℃
	perishRefTemp = 20
	// perishDoublingTemp は気温がこれだけ上がると劣化の速さが倍になる温度。℃
	perishDoublingTemp = 10
	// placeSearchDepth は置き場所をたどる段数の上限。最も深いのはキューブに畳んだ収納の中の物で3段。持ち主が循環してもこの段数で止める
	placeSearchDepth = 4
)

// PerishRateAt は気温 temp での劣化の速さを返す。基準の気温で 1、凍る気温以下で 0 になる
func PerishRateAt(temp int) float64 {
	if temp <= perishFrozenTemp {
		return 0
	}
	return math.Exp2(float64(temp-perishRefTemp) / perishDoublingTemp)
}

// PerishRate は entity の置き場所の気温での劣化の速さを返す。置き場所か気温が決まらなければ ok は偽
func PerishRate(world w.World, entity ecs.Entity) (float64, bool) {
	place, ok := placeOf(world, entity)
	if !ok {
		return 0, false
	}
	_, temp, ok := AmbientAt(world, place.X, place.Y)
	if !ok {
		return 0, false
	}
	return PerishRateAt(temp), true
}

// placeOf は item が置かれたマスを返す。地面ならそのマス、持ち物と装備なら持つ者のマス、
// 収納ならその収納のマス、キューブに畳み込んだ物ならキューブのマスになる
func placeOf(world w.World, item ecs.Entity) (consts.Coord[consts.Tile], bool) {
	e := item
	for range placeSearchDepth {
		if !world.ECS.Alive(e) {
			return consts.Coord[consts.Tile]{}, false
		}
		if world.Components.GridElement.Has(e) {
			return world.Components.GridElement.Get(e).Coord, true
		}
		switch {
		case world.Components.LocationInBackpack.Has(e):
			e = world.Components.LocationInBackpack.Get(e).Owner
		case world.Components.LocationEquipped.Has(e):
			e = world.Components.LocationEquipped.Get(e).Owner
		case world.Components.LocationInStorage.Has(e):
			e = world.Components.LocationInStorage.Get(e).Owner
		case world.Components.LocationStowed.Has(e):
			e = world.Components.LocationStowed.Get(e).Owner
		default:
			return consts.Coord[consts.Tile]{}, false
		}
	}
	return consts.Coord[consts.Tile]{}, false
}

// EffectiveRot は now 時点の累積劣化量を返す。Perishable の RotAccrued に、RotUpdatedTurn からの
// 経過ぶんを持っている速さで加える。読み取り専用で副作用はない。段階算出と合流判定が通る。
func EffectiveRot(world w.World, entity ecs.Entity, now consts.Turn) consts.Turn {
	p := world.Components.Perishable.Get(entity)
	elapsed := now - p.RotUpdatedTurn
	return p.RotAccrued + consts.Turn(math.Round(float64(elapsed)*p.Rate))
}

// FreshnessStageOf は entity の鮮度段階を返す。Perishable を持たなければ ok=false。
// 鮮度の算出をここへ集約し、食べる処理と表示が同じ判定を通す
func FreshnessStageOf(world w.World, entity ecs.Entity) (rawschema.FreshnessStageId, bool) {
	if !world.Components.Perishable.Has(entity) {
		return "", false
	}
	now := GetGameTime(world).TotalTurns
	stages := world.Components.Perishable.Get(entity).StagesElapsed(EffectiveRot(world, entity, now))
	return world.Resources.NeedDefs.FreshnessAt(stages).Level, true
}

// FreshnessMarker はメニュー行に添える鮮度の訳語を返す。新鮮や非腐敗は空文字。
// 呼び出し側は空なら何も足さない
func FreshnessMarker(world w.World, entity ecs.Entity) string {
	stage, ok := FreshnessStageOf(world, entity)
	if !ok || !world.Resources.NeedDefs.FreshnessOf(stage).Marker {
		return ""
	}
	return FreshnessName(world, stage)
}

// FreshnessName は鮮度の段階の訳した表示名を返す
func FreshnessName(world w.World, stage rawschema.FreshnessStageId) string {
	return T(world, world.Resources.NeedDefs.FreshnessOf(stage).Name)
}
