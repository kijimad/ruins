package lifecycle

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// AddFuel は fuel の熱量を熱のためる物 store へ足して fuel を燃やす。上限があれば上限で止める。
// 熱をためない物か、上限まで満ちていれば何もせず false を返す
func AddFuel(world w.World, store ecs.Entity, fuel ecs.Entity) bool {
	if !world.Components.EnergyStore.Has(store) || world.Components.EnergyStore.Get(store).Kind != rawschema.EnergyKindHeat || store == fuel {
		return false
	}
	heat := gc.EnergyAmount(query.HeatContent(world, fuel))
	if heat <= 0 {
		return false
	}
	added := heat
	if space, bounded := query.EnergySpace(world, store); bounded {
		if space <= 0 {
			return false
		}
		added = min(heat, space)
	}
	world.Components.EnergyStore.Get(store).Amount += added
	burnFuel(world, fuel)
	SyncLight(world, store)
	return true
}

// TransferEnergy は同じ種別のためる物どうしで、受ける側の空きと渡す側の残りの少ない方を移し、移した量を返す。
// 渡す側が尽きたらスイッチを切る
func TransferEnergy(world w.World, from, to ecs.Entity) gc.EnergyAmount {
	moved := query.TransferableEnergy(world, from, to)
	if moved <= 0 {
		return 0
	}
	world.Components.EnergyStore.Get(from).Amount -= moved
	world.Components.EnergyStore.Get(to).Amount += moved
	if world.Components.EnergyStore.Get(from).Amount <= 0 {
		SwitchOff(world, from)
	}
	SyncLight(world, from)
	SyncLight(world, to)
	return moved
}

// DrainEnergy は store から amount を引く。足りなければ残りを全部引いて空にする
func DrainEnergy(world w.World, store ecs.Entity, amount gc.EnergyAmount) {
	energy := world.Components.EnergyStore.Get(store)
	energy.Amount = max(energy.Amount-amount, 0)
}

// ConsumeEnergy は store から amount を引く。足りていれば引いて true、足りなければ何も引かず false を返す
func ConsumeEnergy(world w.World, store ecs.Entity, amount gc.EnergyAmount) bool {
	if amount <= 0 {
		return true
	}
	if !world.Components.EnergyStore.Has(store) || world.Components.EnergyStore.Get(store).Amount < amount {
		return false
	}
	world.Components.EnergyStore.Get(store).Amount -= amount
	return true
}

// SwitchOff は entity のスイッチを切る。灯りなら持ち主と視界に写し直させる。スイッチを持たないかオフなら何もしない
func SwitchOff(world w.World, entity ecs.Entity) {
	if !query.IsSwitchedOn(world, entity) {
		return
	}
	world.Components.Switch.Get(entity).On = false
	SyncLight(world, entity)
}

// SyncLight は灯りの entity が照らすかどうかが変わりうるとき、持ち主に灯りを写し直させ、視界を計算し直させる。灯りでない物には何もしない
func SyncLight(world w.World, entity ecs.Entity) {
	if !world.Components.LightSource.Has(entity) {
		return
	}
	if owner, carried := query.Carrier(world, entity); carried {
		EnsureMarker(world, world.Components.StatsChanged, owner, &gc.StatsChanged{})
	}
	query.GetVisionState(world).RequestUpdate()
}

// burnFuel は燃やした item を片付ける。ためるだけの入れ物は中身だけが燃え、空で残る。ほかの物は消え、灯りなら持ち主と視界に写し直させる
func burnFuel(world w.World, item ecs.Entity) {
	if query.IsEnergyContainer(world, item) {
		world.Components.EnergyStore.Get(item).Amount = 0
		return
	}
	SyncLight(world, item)
	RemoveItem(world, item)
}
