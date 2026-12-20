package query

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
)

func TestGetEntityID_どの表から生まれた実体もその行のidを返す(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		build func(world w.World, e ecs.Entity)
		want  string
	}{
		{"アイテム", func(world w.World, e ecs.Entity) { world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "sword"}) }, "sword"},
		{"置物", func(world w.World, e ecs.Entity) { world.Components.PropSource.Add(e, &gc.PropSource{ID: "door"}) }, "door"},
		{"タイル", func(world w.World, e ecs.Entity) { world.Components.TileSource.Add(e, &gc.TileSource{ID: "dirt"}) }, "dirt"},
		{"member", func(world w.World, e ecs.Entity) { world.Components.MemberSource.Add(e, &gc.MemberSource{ID: "bat"}) }, "bat"},
		{"地面の飾り", func(world w.World, e ecs.Entity) { world.Components.DecorSource.Add(e, &gc.DecorSource{ID: "grass"}) }, "grass"},
		{"キューブ", func(world w.World, e ecs.Entity) { world.Components.CubeSource.Add(e, &gc.CubeSource{ID: "cube"}) }, "cube"},
		{"行から生まれていない", func(w.World, ecs.Entity) {}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			e := world.ECS.NewEntity()
			tt.build(world, e)
			assert.Equal(t, tt.want, GetEntityID(e, world))
		})
	}
}

func TestGetEntityID_消えた実体は空文字(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	e := world.ECS.NewEntity()
	world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "sword"})
	world.ECS.RemoveEntity(e)
	assert.Empty(t, GetEntityID(e, world))
}

func TestItemIDOf_PropIDOf_据え付けた設備はアイテムの行のidだけを持つ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	e := world.ECS.NewEntity()
	world.Components.Prop.Add(e, &gc.Prop{})
	world.Components.Deployable.Add(e, &gc.Deployable{})
	world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "deployable_heater"})

	type found struct {
		Item   rawschema.ItemId
		ItemOK bool
		Prop   rawschema.PropId
		PropOK bool
	}
	item, itemOK := ItemIDOf(world, e)
	prop, propOK := PropIDOf(world, e)
	assert.Equal(t, found{Item: "deployable_heater", ItemOK: true}, found{item, itemOK, prop, propOK})
}
