package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
)

func TestCarrier(t *testing.T) {
	t.Parallel()

	type result struct {
		carrier ecs.Entity
		ok      bool
	}
	tests := []struct {
		name  string
		place func(item, owner ecs.Entity, world w.World)
		want  func(owner ecs.Entity) result
	}{
		{name: "バックパックのアイテムは持ち主を返す", place: func(i, o ecs.Entity, world w.World) {
			world.Components.LocationInBackpack.Add(i, &gc.LocationInBackpack{Owner: o})
		}, want: func(o ecs.Entity) result { return result{carrier: o, ok: true} }},
		{name: "装備したアイテムは持ち主を返す", place: func(i, o ecs.Entity, world w.World) {
			world.Components.LocationEquipped.Add(i, &gc.LocationEquipped{Owner: o, EquipmentSlot: gc.SlotHand1})
		}, want: func(o ecs.Entity) result { return result{carrier: o, ok: true} }},
		{name: "床のアイテムは持ち主が無い", place: func(i, _ ecs.Entity, world w.World) {
			world.Components.GridElement.Add(i, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}})
		}, want: func(ecs.Entity) result { return result{} }},
		{name: "どこにも無いアイテムは持ち主が無い", place: func(_, _ ecs.Entity, _ w.World) {}, want: func(ecs.Entity) result { return result{} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			owner, item := world.ECS.NewEntity(), world.ECS.NewEntity()
			tt.place(item, owner, world)
			carrier, ok := query.Carrier(world, item)
			assert.Equal(t, tt.want(owner), result{carrier: carrier, ok: ok})
		})
	}
}
