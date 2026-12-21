package overworld

import (
	"errors"
	"fmt"
	"math"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// errInvalidGenParams は帯の生成の調整値が、生成で割る数や枠の高さに使えない値のときに返す
var errInvalidGenParams = errors.New("invalid overworld generation params")

// DefaultGenParams は raws の地上の生成の調整値を返す。新規開始で帯に写す。
// raws に表が無ければゼロ値を返し、ValidateGenParams が使えない値として止める
func DefaultGenParams(raws rawschema.Raws) gc.GenParams {
	g := raws.OverworldGen
	if g == nil {
		return gc.GenParams{}
	}
	wa, fa := g.WideArea, g.Facility
	return gc.GenParams{
		WideArea: gc.WideAreaParams{
			LootMultiplier: wa.LootMultiplier, EnemyMultiplier: wa.EnemyMultiplier,
			RoadsideRange: consts.Chunk(wa.RoadsideRange), BigPhaseMod: consts.Tile(wa.BigPhaseMod),
			ForestCell: wa.ForestCell, LakeCell: wa.LakeCell, SpacingMultiplier: wa.SpacingMultiplier,
		},
		Facility: gc.FacilityParams{LootMultiplier: fa.LootMultiplier, EnemyMultiplier: fa.EnemyMultiplier},
	}
}

// ValidateGenParams は p の法、格子の間隔、間隔の倍率が有限の正の数で、量の倍率が有限の0以上の数で、道沿いの半径が負でないかを確かめる。
// 法と格子の間隔と間隔の倍率は割る数か枠の高さになるので、0以下や NaN、無限大では生成が壊れる。
// 量の倍率は0で何も置かない意味になるので0を通す。NaN や無限大は整数に直すと値が定まらない
func ValidateGenParams(p gc.GenParams) error {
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
