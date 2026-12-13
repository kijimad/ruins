package query

import (
	"github.com/kijimaD/ruins/internal/consts"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// groundBurnEfficiency は地面直の火の燃焼効率をパーセント。100 が等倍で、地面直は低効率で薪をすぐ食う。
// 効率は熱の強さでなく燃焼時間に効く。良い火の見返りは暖かさでなく薪の節約になる
const groundBurnEfficiency = 50

// GroundBurnEfficiency は地面直の火の燃焼効率をパーセントで返す公開窓。バランス導出が燃料の
// 燃焼ターンを world 抜きで算出するのに使う。
const GroundBurnEfficiency = groundBurnEfficiency

// BurnEfficiency は火が燃えている場所の燃焼効率をパーセントで返す。炉はその効率を、地面直の火は定数を返す。
// 燃料を燃やし始めるたびにこの値を引く
func BurnEfficiency(world w.World, fire ecs.Entity) int {
	if world.Components.Hearth.Has(fire) {
		return world.Components.Hearth.Get(fire).Efficiency
	}
	return groundBurnEfficiency
}

// IsUnlitHearth は entity が火の入っていない炉かを返す。火の入っていない炉の熱源と灯りは効かない
func IsUnlitHearth(world w.World, entity ecs.Entity) bool {
	return world.Components.Hearth.Has(entity) && !world.Components.Burning.Has(entity)
}

// EstimateBurnTurns は火があと何ターン燃えるかを返す。
// 火は燃料を貯めず残量だけを持ち、残量は毎ターン1ずつ減るので残量がそのままターン数になる。
// 燃えていなければ0
func EstimateBurnTurns(world w.World, fire ecs.Entity) consts.Turn {
	if !world.Components.Burning.Has(fire) {
		return 0
	}
	return world.Components.Burning.Get(fire).Remaining
}

// FuelBurnTurns は fuel を fire へくべたとき増える燃焼ターン数を返す。
// 熱量を火の場所の効率で割り引いた値で、給油メニューの「+Nターン」表示に使う
func FuelBurnTurns(world w.World, fire ecs.Entity, fuel ecs.Entity) consts.Turn {
	return HeatContent(world, fuel).BurnTurns(BurnEfficiency(world, fire))
}
