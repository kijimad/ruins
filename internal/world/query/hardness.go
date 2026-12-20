package query

import (
	"github.com/kijimaD/ruins/internal/raw"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// PropHardness は prop の entity が1撃のダメージから引く硬さを返す。prop でないか硬さを省いた行なら0
func PropHardness(world w.World, entity ecs.Entity) int {
	if !world.Components.Prop.Has(entity) {
		return 0
	}
	return raw.PropHardness(world.Resources.RawMaster, GetEntityID(entity, world))
}
