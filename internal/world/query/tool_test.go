package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToolOf(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		build  func(world w.World) ecs.Entity
		want   *rawschema.Tool
		wantOk bool
	}{
		{name: "物は物の行の道具を出す", build: func(world w.World) ecs.Entity {
			e := world.ECS.NewEntity()
			world.Components.Item.Add(e, &gc.Item{})
			world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "hammer"})
			return e
		}, want: &rawschema.Tool{Categories: []rawschema.ToolCategoryId{"mining"}, Grade: 1}, wantOk: true},
		{name: "設備でない置物は置物の行の道具を出す", build: func(world w.World) ecs.Entity {
			e := world.ECS.NewEntity()
			world.Components.Prop.Add(e, &gc.Prop{})
			world.Components.PropSource.Add(e, &gc.PropSource{ID: "stove"})
			return e
		}, want: &rawschema.Tool{Categories: []rawschema.ToolCategoryId{"heating"}, Grade: 1}, wantOk: true},
		{name: "据え付けた設備は道具を出さない", build: func(world w.World) ecs.Entity {
			e := world.ECS.NewEntity()
			world.Components.Prop.Add(e, &gc.Prop{})
			world.Components.Deployable.Add(e, &gc.Deployable{})
			world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "stove"})
			return e
		}, wantOk: false},
		{name: "行から生まれていない物は道具を出さない", build: func(world w.World) ecs.Entity {
			e := world.ECS.NewEntity()
			world.Components.Item.Add(e, &gc.Item{})
			return e
		}, wantOk: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			raws := world.Resources.RawMaster
			raws.Props = &[]rawschema.Prop{{Id: "stove", Tool: &rawschema.Tool{Categories: []rawschema.ToolCategoryId{"heating"}, Grade: 1}}}
			world.Resources.RawMaster = raws

			got, ok := query.ToolOf(world, tt.build(world))
			assert.Equal(t, tt.wantOk, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestToolGradesInReach(t *testing.T) {
	t.Parallel()
	at := func(x, y consts.Tile) *gc.GridElement {
		return &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: x, Y: y}}
	}
	tests := []struct {
		name  string
		build func(t *testing.T, world w.World, actor ecs.Entity)
		want  map[rawschema.ToolCategoryId]int
	}{
		{name: "持ち物の道具を数える", build: func(t *testing.T, world w.World, actor ecs.Entity) {
			t.Helper()
			_, err := lifecycle.SpawnItemInBackpack(world, "hammer", 1, actor)
			require.NoError(t, err)
		}, want: map[rawschema.ToolCategoryId]int{"mining": 1}},
		{name: "装備の道具を数える", build: func(_ *testing.T, world w.World, actor ecs.Entity) {
			e := world.ECS.NewEntity()
			world.Components.Item.Add(e, &gc.Item{})
			world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "axe"})
			world.Components.LocationEquipped.Add(e, &gc.LocationEquipped{Owner: actor, EquipmentSlot: gc.SlotHand1})
		}, want: map[rawschema.ToolCategoryId]int{"chopping": 2}},
		{name: "分類ごとに最も高い段を取る", build: func(t *testing.T, world w.World, actor ecs.Entity) {
			t.Helper()
			_, err := lifecycle.SpawnItemInBackpack(world, "hammer", 1, actor)
			require.NoError(t, err)
			_, err = lifecycle.SpawnItemInBackpack(world, "pickaxe", 1, actor)
			require.NoError(t, err)
			_, err = lifecycle.SpawnItemInBackpack(world, "monkey_wrench", 1, actor)
			require.NoError(t, err)
		}, want: map[rawschema.ToolCategoryId]int{"mining": 2, "prying": 1}},
		{name: "使いかけの道具も数える", build: func(t *testing.T, world w.World, actor ecs.Entity) {
			t.Helper()
			e, err := lifecycle.SpawnItemInBackpack(world, "hammer", 1, actor)
			require.NoError(t, err)
			world.Components.Charge.Get(e).Current = 1
		}, want: map[rawschema.ToolCategoryId]int{"mining": 1}},
		{name: "スイッチがオフの持ち物は数えない", build: func(t *testing.T, world w.World, actor ecs.Entity) {
			t.Helper()
			e, err := lifecycle.SpawnItemInBackpack(world, "hammer", 1, actor)
			require.NoError(t, err)
			world.Components.Switch.Add(e, &gc.Switch{On: false})
		}, want: map[rawschema.ToolCategoryId]int{}},
		{name: "ほかの者の持ち物は数えない", build: func(t *testing.T, world w.World, _ ecs.Entity) {
			t.Helper()
			_, err := lifecycle.SpawnItemInBackpack(world, "hammer", 1, world.ECS.NewEntity())
			require.NoError(t, err)
		}, want: map[rawschema.ToolCategoryId]int{}},
		{name: "隣のマスの物を数える", build: func(t *testing.T, world w.World, _ ecs.Entity) {
			t.Helper()
			_, err := lifecycle.SpawnFieldItem(world, "hammer", 6, 6, 1)
			require.NoError(t, err)
		}, want: map[rawschema.ToolCategoryId]int{"mining": 1}},
		{name: "2マス先の物は数えない", build: func(t *testing.T, world w.World, _ ecs.Entity) {
			t.Helper()
			_, err := lifecycle.SpawnFieldItem(world, "hammer", 7, 5, 1)
			require.NoError(t, err)
		}, want: map[rawschema.ToolCategoryId]int{}},
		{name: "隣のマスの働いている置物を数える", build: func(_ *testing.T, world w.World, _ ecs.Entity) {
			e := world.ECS.NewEntity()
			world.Components.Prop.Add(e, &gc.Prop{})
			world.Components.PropSource.Add(e, &gc.PropSource{ID: "stove"})
			world.Components.GridElement.Add(e, at(5, 4))
			world.Components.Switch.Add(e, &gc.Switch{On: true})
		}, want: map[rawschema.ToolCategoryId]int{"heating": 1}},
		{name: "消えた置物は数えない", build: func(_ *testing.T, world w.World, _ ecs.Entity) {
			e := world.ECS.NewEntity()
			world.Components.Prop.Add(e, &gc.Prop{})
			world.Components.PropSource.Add(e, &gc.PropSource{ID: "stove"})
			world.Components.GridElement.Add(e, at(5, 4))
			world.Components.Switch.Add(e, &gc.Switch{On: false})
		}, want: map[rawschema.ToolCategoryId]int{}},
		{name: "隣のマスの物でも置物でもない物は数えない", build: func(_ *testing.T, world w.World, _ ecs.Entity) {
			e := world.ECS.NewEntity()
			world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "hammer"})
			world.Components.GridElement.Add(e, at(5, 6))
		}, want: map[rawschema.ToolCategoryId]int{}},
		{name: "行から生まれていない物は数えない", build: func(_ *testing.T, world w.World, _ ecs.Entity) {
			e := world.ECS.NewEntity()
			world.Components.Item.Add(e, &gc.Item{})
			world.Components.GridElement.Add(e, at(5, 6))
		}, want: map[rawschema.ToolCategoryId]int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			raws := world.Resources.RawMaster
			raws.Props = &[]rawschema.Prop{{Id: "stove", Tool: &rawschema.Tool{Categories: []rawschema.ToolCategoryId{"heating"}, Grade: 1}}}
			world.Resources.RawMaster = raws
			actor := world.ECS.NewEntity()
			world.Components.GridElement.Add(actor, at(5, 5))

			tt.build(t, world, actor)
			assert.Equal(t, tt.want, query.ToolGradesInReach(world, actor))
		})
	}
}

func TestToolGradesInReach_炉(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		prop   string
		on     bool
		amount gc.EnergyAmount
		want   map[rawschema.ToolCategoryId]int
	}{
		{name: "点いて燃料が残る石組は熱を出す", prop: "hearth", on: true, amount: 60, want: map[rawschema.ToolCategoryId]int{"heating": 1}},
		{name: "点いて燃料が残る暖炉は熱を出す", prop: "fireplace", on: true, amount: 60, want: map[rawschema.ToolCategoryId]int{"heating": 1}},
		{name: "点いて燃料が残る火鉢は熱を出す", prop: "brazier", on: true, amount: 60, want: map[rawschema.ToolCategoryId]int{"heating": 1}},
		{name: "消えた石組は熱を出さない", prop: "hearth", on: false, amount: 60, want: map[rawschema.ToolCategoryId]int{}},
		{name: "燃料が尽きた石組は熱を出さない", prop: "hearth", on: true, amount: 0, want: map[rawschema.ToolCategoryId]int{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			actor := world.ECS.NewEntity()
			world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
			e, err := lifecycle.SpawnProp(world, rawschema.PropId(tt.prop), 6, 5)
			require.NoError(t, err)
			world.Components.EnergyStore.Get(e).Amount = tt.amount
			world.Components.Switch.Get(e).On = tt.on

			assert.Equal(t, tt.want, query.ToolGradesInReach(world, actor))
		})
	}
}
