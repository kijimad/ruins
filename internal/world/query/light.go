package query

import (
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// LightLit は light が今照らしているかを返す。点いている光源で、働いているときに照らす
func LightLit(world w.World, light ecs.Entity) bool {
	return world.Components.LightSource.Has(light) && world.Components.LightSource.Get(light).Enabled && IsWorking(world, light)
}

// CarriedBy は item が owner のバックパックか装備にあるかを返す
func CarriedBy(world w.World, item, owner ecs.Entity) bool {
	carrier, ok := Carrier(world, item)
	return ok && carrier == owner
}

// Carrier は item を持つ者を返す。バックパックか装備になければ ok は偽
func Carrier(world w.World, item ecs.Entity) (ecs.Entity, bool) {
	switch {
	case world.Components.LocationInBackpack.Has(item):
		return world.Components.LocationInBackpack.Get(item).Owner, true
	case world.Components.LocationEquipped.Has(item):
		return world.Components.LocationEquipped.Get(item).Owner, true
	}
	return ecs.Entity{}, false
}
