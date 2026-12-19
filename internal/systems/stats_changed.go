package systems

import (
	gc "github.com/kijimaD/ruins/internal/components"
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

// updateCharacterStats は重さを計算し直させる。
func updateCharacterStats(world w.World, entity ecs.Entity) {

	if world.Components.WeightCapacity.Has(entity) {
		// 所持重量を再計算する。力が変化した場合に最大重量が変わるので
		if !world.Components.WeightDirty.Has(entity) {
			world.Components.WeightDirty.Add(entity, &gc.WeightDirty{})
		}
	}
}
