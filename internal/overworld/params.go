package overworld

import (
	"errors"
	"fmt"
	"math"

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

// validateGenParams は p の法、格子の間隔、間隔の倍率が有限の正の数で、量の倍率が有限の0以上の数で、道沿いの半径が負でないかを確かめる。
// 法と格子の間隔と間隔の倍率は割る数か枠の高さになるので、0以下や NaN、無限大では生成が壊れる。
// 量の倍率は0で何も置かない意味になるので0を通す。NaN や無限大は整数に直すと値が定まらない
func validateGenParams(p gc.GenParams) error {
	wa, fa := p.WideArea, p.Facility
	finite := func(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
	positive := func(x float64) bool { return finite(x) && x > 0 }
	amount := func(x float64) bool { return finite(x) && x >= 0 }
	if wa.BigPhaseMod <= 0 || wa.RoadsideRange < 0 || !positive(wa.ForestCell) || !positive(wa.LakeCell) || !positive(wa.SpacingMultiplier) ||
		!amount(wa.LootMultiplier) || !amount(wa.EnemyMultiplier) || !amount(fa.LootMultiplier) || !amount(fa.EnemyMultiplier) {
		return fmt.Errorf("%w: %+v", errInvalidGenParams, p)
	}
	return nil
}
