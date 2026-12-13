package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
)

func TestLightLit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		enabled bool
		charge  *gc.Charge
		place   func(light, player, other ecs.Entity, world w.World)
		want    bool
	}{
		{name: "点いた床の灯りは照らす", enabled: true, place: func(l, _, _ ecs.Entity, world w.World) {
			world.Components.GridElement.Add(l, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}})
		}, want: true},
		{name: "消えた床の灯りは照らさない", enabled: false, place: func(l, _, _ ecs.Entity, world w.World) {
			world.Components.GridElement.Add(l, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}})
		}, want: false},
		{name: "プレイヤーの手持ち欄の灯りは照らす", enabled: true, place: func(l, p, _ ecs.Entity, world w.World) {
			world.Components.LocationEquipped.Add(l, &gc.LocationEquipped{Owner: p, EquipmentSlot: gc.SlotHand3})
		}, want: true},
		{name: "ほかの者の手持ち欄の灯りは照らさない", enabled: true, place: func(l, _, o ecs.Entity, world w.World) {
			world.Components.LocationEquipped.Add(l, &gc.LocationEquipped{Owner: o, EquipmentSlot: gc.SlotHand1})
		}, want: false},
		{name: "消えた手持ち欄の灯りは照らさない", enabled: false, place: func(l, p, _ ecs.Entity, world w.World) {
			world.Components.LocationEquipped.Add(l, &gc.LocationEquipped{Owner: p, EquipmentSlot: gc.SlotHand1})
		}, want: false},
		{name: "スイッチを切った床の灯りは照らさない", enabled: true, place: func(l, _, _ ecs.Entity, world w.World) {
			world.Components.ItemSwitch.Add(l, &gc.ItemSwitch{On: false})
			world.Components.GridElement.Add(l, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}})
		}, want: false},
		{name: "スイッチを入れた持ち物の灯りは照らす", enabled: true, place: func(l, p, _ ecs.Entity, world w.World) {
			world.Components.ItemSwitch.Add(l, &gc.ItemSwitch{On: true})
			world.Components.LocationInBackpack.Add(l, &gc.LocationInBackpack{Owner: p})
		}, want: true},
		{name: "残量の残る床の灯りは照らす", enabled: true, charge: &gc.Charge{Max: 600, Current: 1}, place: func(l, _, _ ecs.Entity, world w.World) {
			world.Components.GridElement.Add(l, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}})
		}, want: true},
		{name: "残量が尽きた床の灯りは照らさない", enabled: true, charge: &gc.Charge{Max: 600, Current: 0}, place: func(l, _, _ ecs.Entity, world w.World) {
			world.Components.GridElement.Add(l, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}})
		}, want: false},
		{name: "プレイヤーのバックパックの灯りは照らす", enabled: true, place: func(l, p, _ ecs.Entity, world w.World) {
			world.Components.LocationInBackpack.Add(l, &gc.LocationInBackpack{Owner: p})
		}, want: true},
		{name: "ほかの者のバックパックの灯りは照らさない", enabled: true, place: func(l, _, o ecs.Entity, world w.World) {
			world.Components.LocationInBackpack.Add(l, &gc.LocationInBackpack{Owner: o})
		}, want: false},
		{name: "床にもバックパックにも装備にも無い灯りは照らさない", enabled: true, place: func(_, _, _ ecs.Entity, _ w.World) {}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, other, light := world.ECS.NewEntity(), world.ECS.NewEntity(), world.ECS.NewEntity()
			world.Components.LightSource.Add(light, &gc.LightSource{Radius: 4, Enabled: tt.enabled})
			if tt.charge != nil {
				world.Components.Charge.Add(light, tt.charge)
			}
			tt.place(light, player, other, world)
			assert.Equal(t, tt.want, query.LightLit(world, player, light))
		})
	}
}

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
			world.Components.GridElement.Add(i, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 1, Y: 1}})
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
