package systems

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// StatsChangedSystem はステータス再計算のダーティフラグが立ったら、ステータス補正まわりを再計算する
// TODO: マイナスにならないようにする
type StatsChangedSystem struct{}

// String はシステム名を返す
// schedule.System を満たす
func (sys StatsChangedSystem) String() string {
	return "StatsChangedSystem"
}

// Update はステータス再計算フラグをチェックし、必要に応じてステータスを再計算する
// schedule.System を満たす
func (sys *StatsChangedSystem) Update(world w.World) error {
	var targets []ecs.Entity
	q := query.ActiveFilter1[gc.StatsChanged](world).Query()
	for q.Next() {
		targets = append(targets, q.Entity())
	}

	// 印は実体ごとに1回だけ外し、持つコンポーネントに応じて計算し直す
	for _, entity := range targets {
		world.Components.StatsChanged.Remove(entity)
		if world.Components.Abilities.Has(entity) {
			updateCharacterStats(world, entity)
		}
	}
	return nil
}

// updateCharacterStats は持っている光源をプレイヤーへ写し、重さを計算し直させる。
func updateCharacterStats(world w.World, entity ecs.Entity) {

	// 持っている光源をプレイヤー自身の LightSource へ写す。持ち物は位置を持たず vision に
	// 拾われないので、位置を持つプレイヤーが代わりに光源になる。複数あれば最も明るいもの。
	// プレイヤー限定なのは、発光する member 等の内蔵光源を装備の有無で消さないため。
	if world.Components.Player.Has(entity) && world.Components.LightSource.Has(entity) {
		ls := world.Components.LightSource.Get(entity)
		ls.Enabled = false
		var bestRadius consts.Tile
		lightQuery := query.ActiveFilter1[gc.LightSource](world).Query()
		for lightQuery.Next() {
			litem := lightQuery.Entity()
			if !query.CarriedBy(world, litem, entity) || !query.LightLit(world, litem) {
				continue
			}
			src := world.Components.LightSource.Get(litem)
			if src.Radius > bestRadius {
				bestRadius = src.Radius
				ls.Radius = src.Radius
				ls.Color = src.Color
				ls.Enabled = true
			}
		}
		// 光源が変わったので視界を再計算させる
		query.GetVisionState(world).RequestUpdate()
	}

	if world.Components.WeightCapacity.Has(entity) {
		// 所持重量を再計算する。力が変化した場合に最大重量が変わるので
		if !world.Components.WeightDirty.Has(entity) {
			world.Components.WeightDirty.Add(entity, &gc.WeightDirty{})
		}
	}
}
