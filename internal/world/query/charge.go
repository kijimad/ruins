package query

import (
	"strconv"

	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// ChargeRatio は残量の上限に対する割合を 0 から 1 で返す。残量を持たなければ ok は偽。上限は1以上に決まる
func ChargeRatio(world w.World, entity ecs.Entity) (float64, bool) {
	if !world.Components.Charge.Has(entity) {
		return 0, false
	}
	charge := world.Components.Charge.Get(entity)
	return max(0, min(1, float64(charge.Current)/float64(charge.Max))), true
}

// AcceptedFuelOf は item が受ける燃料の種別を返す。使い切りの物は ok が偽
func AcceptedFuelOf(world w.World, item ecs.Entity) (rawschema.FuelKindId, bool) {
	if !world.Components.RawID.Has(item) {
		return "", false
	}
	return raw.FindAcceptedFuel(world.Resources.RawMaster, world.Components.RawID.Get(item).ID)
}

// FuelKindOf は燃料の fuel の種別を返す。燃料でない物は ok が偽
func FuelKindOf(world w.World, fuel ecs.Entity) (rawschema.FuelKindId, bool) {
	if !world.Components.RawID.Has(fuel) {
		return "", false
	}
	return raw.FindFuelKind(world.Resources.RawMaster, world.Components.RawID.Get(fuel).ID)
}

// FuelKindMatches は fuel が燃料で、その種別が want かを返す
func FuelKindMatches(world w.World, want rawschema.FuelKindId, fuel ecs.Entity) bool {
	got, ok := FuelKindOf(world, fuel)
	return ok && got == want
}

// TransferableCharge は from から to へ移せる量を返す。to の空きと from の残りの少ない方
func TransferableCharge(world w.World, from, to ecs.Entity) int {
	fromCharge := world.Components.Charge.Get(from)
	toCharge := world.Components.Charge.Get(to)
	return max(0, min(toCharge.Max-toCharge.Current, fromCharge.Current))
}

// TransferablePercent は from から to へ移せる量を、to の上限に対する百分率で返す。端数は切り捨て、移せる量があれば1以上にする。
// from と to は Charge を持つ
func TransferablePercent(world w.World, from, to ecs.Entity) int {
	amount := TransferableCharge(world, from, to)
	if amount == 0 {
		return 0
	}
	return max(1, amount*100/world.Components.Charge.Get(to).Max)
}

// ChargeKindOf は item が残量を移し合う燃料の種別を返す。灯りは受ける種別、燃料は自分の種別を返し、どちらでもなければ ok が偽
func ChargeKindOf(world w.World, item ecs.Entity) (rawschema.FuelKindId, bool) {
	if kind, ok := AcceptedFuelOf(world, item); ok {
		return kind, true
	}
	return FuelKindOf(world, item)
}

// ChargeMarker は名前に添える残量の数を返す。残量を持たない物は空文字を返す
func ChargeMarker(world w.World, entity ecs.Entity) string {
	if !world.Components.Charge.Has(entity) {
		return ""
	}
	return strconv.Itoa(world.Components.Charge.Get(entity).Current)
}
