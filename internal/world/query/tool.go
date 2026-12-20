package query

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// ToolOf は entity が今出す道具を返す。アイテムは物の行の tool を、置物は置物の行の tool を返す。
// 据え付けた設備は置物になっても物の行の id を持つが、道具は出さない
func ToolOf(world w.World, entity ecs.Entity) (*rawschema.Tool, bool) {
	raws := world.Resources.RawMaster
	switch {
	case world.Components.PropSource.Has(entity):
		prop, ok := raw.FindByKey(raws.Props, func(p rawschema.Prop) rawschema.PropId { return p.Id }, world.Components.PropSource.Get(entity).ID)
		if !ok || prop.Tool == nil {
			return nil, false
		}
		return prop.Tool, true
	case world.Components.ItemSource.Has(entity):
		if world.Components.Prop.Has(entity) {
			return nil, false
		}
		return raw.FindTool(raws, world.Components.ItemSource.Get(entity).ID)
	}
	return nil, false
}

// ToolGradesInReach は actor の手が届き、働いている物が出す道具の段を、分類ごとに最も高いものにして返す
func ToolGradesInReach(world w.World, actor ecs.Entity) map[rawschema.ToolCategoryId]int {
	grades := map[rawschema.ToolCategoryId]int{}
	add := func(e ecs.Entity) {
		if !InReach(world, actor, e) || !IsWorking(world, e) {
			return
		}
		tool, ok := ToolOf(world, e)
		if !ok {
			return
		}
		for _, category := range tool.Categories {
			grades[category] = max(grades[category], tool.Grade)
		}
	}

	// 持ち物は拾ったステージに結ばれたまま移るので、現ステージに絞らず InReach の持ち主の判定で絞る
	backpack := ecs.NewFilter1[gc.LocationInBackpack](world.ECS).Query()
	for backpack.Next() {
		add(backpack.Entity())
	}
	equipped := ecs.NewFilter1[gc.LocationEquipped](world.ECS).Query()
	for equipped.Next() {
		add(equipped.Entity())
	}

	// 座標から物を引く索引が無いので、マスにある物と置物を走査して InReach で絞る
	items := ActiveFilter2[gc.Item, gc.GridElement](world).Query()
	for items.Next() {
		add(items.Entity())
	}
	props := ActiveFilter2[gc.Prop, gc.GridElement](world).Query()
	for props.Next() {
		add(props.Entity())
	}
	return grades
}
