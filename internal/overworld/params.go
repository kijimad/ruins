package overworld

import gc "github.com/kijimaD/ruins/internal/components"

// DefaultGenParams は遊ぶときの地上の生成の調整値を返す
func DefaultGenParams() gc.GenParams {
	return gc.GenParams{
		WideArea: gc.WideAreaParams{
			LootMultiplier: 1, EnemyMultiplier: 1, RoadsideRange: 1, BigPhaseMod: 3,
			ForestCell: 4, LakeCell: 3, SpacingMultiplier: 1,
		},
		Facility: gc.FacilityParams{LootMultiplier: 1, EnemyMultiplier: 1},
	}
}
