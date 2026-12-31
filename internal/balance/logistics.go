package balance

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// hearthPerMinute は炉が毎分使う熱量。炉はどれも同じ速さ・熱・灯りで、違いは絵と置かれる場所だけにする
const hearthPerMinute = 1

// FuelBurnTurns は material を weightKg だけ炉に入れたとき増える燃焼ターン数を返す。熱量を炉の速さで割る。
// MaterialDefs.HeatOf と consts.Heat.BurnTurns に自動追従する。移動燃料と同じ熱量が炉では燃焼時間へ変わる。
func FuelBurnTurns(defs gc.MaterialDefs, material rawschema.MaterialId, weightKg int) consts.Turn {
	weight := consts.Milligram(weightKg) * consts.MilligramPerKg
	return defs.HeatOf(material, weight).BurnTurns(hearthPerMinute)
}
