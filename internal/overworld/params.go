package overworld

import (
	"errors"
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
)

// errInvalidGenParams は帯の生成の調整値が、生成で割る数や枠の高さに使えない値のときに返す
var errInvalidGenParams = errors.New("invalid overworld generation params")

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

// validateGenParams は p の法、格子の間隔、間隔の倍率が正かを確かめる。どれも割る数か枠の高さになるので、0以下では生成が壊れる。
// 量の倍率は0で何も置かない意味になるので確かめない
func validateGenParams(p gc.GenParams) error {
	wa := p.WideArea
	if wa.BigPhaseMod <= 0 || wa.ForestCell <= 0 || wa.LakeCell <= 0 || wa.SpacingMultiplier <= 0 {
		return fmt.Errorf("%w: %+v", errInvalidGenParams, wa)
	}
	return nil
}
