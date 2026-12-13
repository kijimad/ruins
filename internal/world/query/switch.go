package query

import (
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// SwitchMarker はスイッチを持つ物の、オンかオフかの訳した表示を返す。スイッチを持たなければ空文字
func SwitchMarker(world w.World, entity ecs.Entity) string {
	if !world.Components.Switch.Has(entity) {
		return ""
	}
	if IsSwitchedOn(world, entity) {
		return T(world, "Switched on")
	}
	return T(world, "Switched off")
}

// IsSwitchedOn は entity がスイッチを持ち、オンかを返す
func IsSwitchedOn(world w.World, entity ecs.Entity) bool {
	return world.Components.Switch.Has(entity) && world.Components.Switch.Get(entity).On
}

// SwitchAllows は entity のスイッチが働くことを許すかを返す。スイッチの無い物は常に許す。
// 燃料を使う設備は車体に装着している間だけスイッチを持つので、スイッチが無ければ許さない
func SwitchAllows(world w.World, entity ecs.Entity) bool {
	if world.Components.Switch.Has(entity) {
		return IsSwitchedOn(world, entity)
	}
	return !world.Components.FacilityFuel.Has(entity)
}
