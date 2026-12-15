package query

import (
	gc "github.com/kijimaD/ruins/internal/components"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// SpriteKeyOf は entity の今描く絵のキーを返す。SwitchSprite を持ち働いていればその絵、ほかは SpriteRender の絵。
// 絵を持たなければ空
func SpriteKeyOf(world w.World, entity ecs.Entity) string {
	if world.Components.SwitchSprite.Has(entity) && IsWorking(world, entity) {
		return world.Components.SwitchSprite.Get(entity).Key
	}
	if !world.Components.SpriteRender.Has(entity) {
		return ""
	}
	return world.Components.SpriteRender.Get(entity).SpriteKey
}

// SpriteOf は entity の今描く絵を返す。働いて絵が切り替わっていれば、キーだけを替えた写しを返す。絵を持たなければ nil
func SpriteOf(world w.World, entity ecs.Entity) *gc.SpriteRender {
	if !world.Components.SpriteRender.Has(entity) {
		return nil
	}
	sr := world.Components.SpriteRender.Get(entity)
	key := SpriteKeyOf(world, entity)
	if key == sr.SpriteKey {
		return sr
	}
	switched := *sr
	switched.SpriteKey = key
	return &switched
}
