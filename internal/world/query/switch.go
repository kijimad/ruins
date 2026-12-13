package query

import (
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// SwitchMarker は持ち物のスイッチの、オンかオフかの訳した表示を返す。持ち物のスイッチを持たなければ空文字
func SwitchMarker(world w.World, entity ecs.Entity) string {
	if !world.Components.ItemSwitch.Has(entity) {
		return ""
	}
	if IsSwitchedOn(world, entity) {
		return T(world, "Switched on")
	}
	return T(world, "Switched off")
}

// IsSwitchedOn は entity が持ち物か設備のスイッチを持ち、オンかを返す
func IsSwitchedOn(world w.World, entity ecs.Entity) bool {
	on, ok := switchState(world, entity)
	return ok && on
}

// IsSwitchedOff は entity が持ち物か設備のスイッチを持ち、オフかを返す。スイッチの無い物は消えていない
func IsSwitchedOff(world w.World, entity ecs.Entity) bool {
	on, ok := switchState(world, entity)
	return ok && !on
}

// switchState は entity のスイッチのオンかオフかと、スイッチを持つかを返す
func switchState(world w.World, entity ecs.Entity) (on bool, ok bool) {
	switch {
	case world.Components.ItemSwitch.Has(entity):
		return world.Components.ItemSwitch.Get(entity).On, true
	case world.Components.FacilitySwitch.Has(entity):
		return world.Components.FacilitySwitch.Get(entity).On, true
	default:
		return false, false
	}
}
