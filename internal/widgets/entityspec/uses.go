package entityspec

import (
	"github.com/kijimaD/ruins/internal/activity"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// UseHints は実体の性質・使い道を「用途」見出しでまとめた行の並びを返す。
// 死んだ実体や性質を持たない実体には nil を返す。
func UseHints(world w.World, e ecs.Entity) []SpecRow {
	if !world.ECS.Alive(e) {
		return nil
	}
	c := world.Components

	var uses []string
	if activity.CanEat(world, e) {
		uses = append(uses, query.T(world, "Edible"))
	}
	if c.Book.Has(e) {
		uses = append(uses, query.T(world, "Readable"))
	}
	if activity.CanUse(world, e) {
		uses = append(uses, query.T(world, "Usable"))
	}
	// 武器も防具も装備スロットに付けるので同じ「装備できる」にまとめる
	if c.Wearable.Has(e) || c.Melee.Has(e) || c.Fire.Has(e) {
		uses = append(uses, query.T(world, "Wearable"))
	}
	// 装着アイテムはキューブの車体の設備画面から装着できる
	if c.Deployable.Has(e) {
		uses = append(uses, query.T(world, "Deployable"))
	}
	// 道具は専用コンポーネントを持たず raw 定義の有無で判定する
	if _, ok := raw.FindTool(world.Resources.RawMaster, rawschema.ItemId(query.GetEntityID(e, world))); ok {
		uses = append(uses, query.T(world, "Usable as a tool"))
	}
	if len(uses) == 0 {
		return nil
	}

	rows := make([]SpecRow, 0, len(uses)+1)
	rows = append(rows, SpecRow{Label: query.T(world, "Uses"), Header: true})
	for _, u := range uses {
		rows = append(rows, SpecRow{Label: u, Indent: 1})
	}
	return rows
}
