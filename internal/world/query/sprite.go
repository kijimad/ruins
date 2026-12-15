package query

import (
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// SpriteKeyOf は entity の今描く絵のキーを返す。SwitchSprite を持ち働いていればその絵、ほかは SpriteRender の絵
func SpriteKeyOf(world w.World, entity ecs.Entity) string {
	if world.Components.SwitchSprite.Has(entity) && IsWorking(world, entity) {
		return world.Components.SwitchSprite.Get(entity).Key
	}
	return world.Components.SpriteRender.Get(entity).SpriteKey
}
