package query

import (
	"strconv"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// IgniteEnergyCost は火種に油をためる物が、火を点けるたびに使う量
const IgniteEnergyCost gc.EnergyAmount = 30

// IsWorking は entity が今働いているかを返す。スイッチがオフでなく、何かを使う物なら引き先に残りがあり、
// 持ち物なら持たれているか床にあるとき
func IsWorking(world w.World, entity ecs.Entity) bool {
	if world.Components.Switch.Has(entity) && !world.Components.Switch.Get(entity).On {
		return false
	}
	if world.Components.EnergyConsumer.Has(entity) {
		source, ok := EnergySourceOf(world, entity)
		if !ok || world.Components.EnergyStore.Get(source).Amount <= 0 {
			return false
		}
	}
	return IsPlacedOrCarried(world, entity)
}

// InReach は actor の手が target に届くかを返す。actor が持っているか、足元か隣のマスに置いてあれば届く
func InReach(world w.World, actor, target ecs.Entity) bool {
	if CarriedBy(world, target, actor) {
		return true
	}
	if !world.Components.GridElement.Has(actor) || !world.Components.GridElement.Has(target) {
		return false
	}
	return plane.Chebyshev(world.Components.GridElement.Get(actor).Coord, world.Components.GridElement.Get(target).Coord) <= 1
}

// IsPlacedOrCarried は entity がマスに置いてあるか、持たれているかを返す。収納の中の物は偽
func IsPlacedOrCarried(world w.World, entity ecs.Entity) bool {
	if world.Components.GridElement.Has(entity) {
		return true
	}
	_, carried := Carrier(world, entity)
	return carried
}

// EnergySourceOf は consumer が引くためる物を返す。自分が同じ種別の EnergyStore を持てば自分、
// 持たなければ車体に置いた設備として紐づく乗り物。乗り物の種別が違うか、紐づく乗り物が無ければ ok は偽
func EnergySourceOf(world w.World, consumer ecs.Entity) (ecs.Entity, bool) {
	if !world.Components.EnergyConsumer.Has(consumer) {
		return gc.InvalidEntity, false
	}
	kind := world.Components.EnergyConsumer.Get(consumer).Kind
	if world.Components.EnergyStore.Has(consumer) {
		return consumer, world.Components.EnergyStore.Get(consumer).Kind == kind
	}
	if !world.Components.Prop.Has(consumer) {
		return gc.InvalidEntity, false
	}
	vehicle, ok := FacilityVehicle(world, consumer)
	if !ok || !world.Components.EnergyStore.Has(vehicle) || world.Components.EnergyStore.Get(vehicle).Kind != kind {
		return gc.InvalidEntity, false
	}
	return vehicle, true
}

// EnergyCapacity は store がためられる量の上限を返す。乗り物は装着したモジュールから、ほかは raw の行から導く。
// 上限が無ければ ok は偽
func EnergyCapacity(world w.World, store ecs.Entity) (gc.EnergyAmount, bool) {
	if world.Components.Vehicle.Has(store) {
		c, ok := VehicleFuelCapacity(world, store)
		return gc.EnergyAmount(c), ok
	}
	raws := world.Resources.RawMaster
	switch {
	case world.Components.ItemSource.Has(store):
		m, ok := raw.FindItemEnergyMax(raws, world.Components.ItemSource.Get(store).ID)
		return gc.EnergyAmount(m), ok
	case world.Components.PropSource.Has(store):
		m, ok := raw.FindPropEnergyMax(raws, world.Components.PropSource.Get(store).ID)
		return gc.EnergyAmount(m), ok
	}
	return 0, false
}

// EnergySpace は store の上限までの空きを返す。上限が無ければ ok は偽
func EnergySpace(world w.World, store ecs.Entity) (gc.EnergyAmount, bool) {
	capacity, ok := EnergyCapacity(world, store)
	if !ok {
		return 0, false
	}
	return max(0, capacity-world.Components.EnergyStore.Get(store).Amount), true
}

// IsEnergyContainer は entity が、ためるだけで自分では使わない持ち運べる入れ物かを返す。ランプ油や電池や携行缶がそうで、
// 燃やすと中身だけが燃えて空で残る。燃料の蓄えのような置き物は入れ物でなく、補充メニューで入れる先と抜く元になる
func IsEnergyContainer(world w.World, entity ecs.Entity) bool {
	return world.Components.Item.Has(entity) && world.Components.EnergyStore.Has(entity) && !world.Components.EnergyConsumer.Has(entity)
}

// AddableHeat は燃やせる fuel を熱のためる store へ入れたときに増える熱量を返す。上限があれば空きで削る
func AddableHeat(world w.World, store, fuel ecs.Entity) gc.EnergyAmount {
	heat := gc.EnergyAmount(HeatContent(world, fuel))
	if space, bounded := EnergySpace(world, store); bounded {
		return min(heat, space)
	}
	return heat
}

// TransferableEnergy は同じ種別の from から to へ移せる量を返す。to の空きと from の残りの少ない方で、移せなければ0
func TransferableEnergy(world w.World, from, to ecs.Entity) gc.EnergyAmount {
	if from == to || !world.Components.EnergyStore.Has(from) || !world.Components.EnergyStore.Has(to) {
		return 0
	}
	src, dst := world.Components.EnergyStore.Get(from), world.Components.EnergyStore.Get(to)
	if src.Kind != dst.Kind || raw.BurnsFuel(world.Resources.RawMaster, src.Kind) {
		return 0
	}
	space, bounded := EnergySpace(world, to)
	if !bounded {
		return src.Amount
	}
	return min(space, src.Amount)
}

// Remaining は entity の残りの量と上限を返す。ためる物ならその量、耐久を持てばその量。どちらも無ければ ok は偽。
// 上限の無いためる物は max が0になる
func Remaining(world w.World, entity ecs.Entity) (current, maxAmount int, ok bool) {
	if world.Components.EnergyStore.Has(entity) {
		capacity, _ := EnergyCapacity(world, entity)
		return int(world.Components.EnergyStore.Get(entity).Amount), int(capacity), true
	}
	if world.Components.Charge.Has(entity) {
		charge := world.Components.Charge.Get(entity)
		return charge.Current, charge.Max, true
	}
	return 0, 0, false
}

// RemainingRatio は残りの上限に対する割合を 0 から 1 で返す。残りを持たないか上限が無ければ ok は偽
func RemainingRatio(world w.World, entity ecs.Entity) (float64, bool) {
	current, maxAmount, ok := Remaining(world, entity)
	if !ok || maxAmount <= 0 {
		return 0, false
	}
	return max(0, min(1, float64(current)/float64(maxAmount))), true
}

// RemainingMarker は名前に添える残りの数を返す。残りを持たない物は空文字を返す
func RemainingMarker(world w.World, entity ecs.Entity) string {
	current, _, ok := Remaining(world, entity)
	if !ok {
		return ""
	}
	return strconv.Itoa(current)
}

// remainingKey は束ねるキーと並べ替えに使う残りの量を返す。残りを持たなければ -1
func remainingKey(world w.World, entity ecs.Entity) int {
	current, _, ok := Remaining(world, entity)
	if !ok {
		return -1
	}
	return current
}
