package balance

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/world/query"
)

// DriveRangeTiles は燃料ポイント fuel と積載重量 load で乗り物を運転できる歩数を返す。query.DriveFuelCost を
// そのまま使い燃費式に自動追従する。積荷が重いほど1歩のコストが上がり航続が縮む重量↔移動のトレード。
func DriveRangeTiles(fuel consts.Heat, load consts.Milligram) float64 {
	cost := query.DriveFuelCost(load)
	if cost <= 0 {
		return 0
	}
	return float64(fuel) / float64(cost)
}

// BaseFuelCapacity は raw の乗り物のうち、一番大きい燃料タンクの容量を返す。燃料で走る乗り物が無ければ0
func BaseFuelCapacity(master rawschema.Raws) consts.Heat {
	most := 0
	for _, v := range raw.PtrSlice(master.Vehicles) {
		if v.EnergyStore != nil && v.EnergyStore.Max != nil {
			most = max(most, *v.EnergyStore.Max)
		}
	}
	return consts.Heat(most)
}

// hearthPerMinute は炉が毎分使う熱量。炉はどれも同じ速さ・熱・灯りで、違いは絵と置かれる場所だけにする
const hearthPerMinute = 1

// FuelBurnTurns は material を weightKg だけ炉に入れたとき増える燃焼ターン数を返す。熱量を炉の速さで割る。
// MaterialDefs.HeatOf と consts.Heat.BurnTurns に自動追従する。移動燃料と同じ熱量が炉では燃焼時間へ変わる。
func FuelBurnTurns(defs gc.MaterialDefs, material rawschema.MaterialId, weightKg int) consts.Turn {
	weight := consts.Milligram(weightKg) * consts.MilligramPerKg
	return defs.HeatOf(material, weight).BurnTurns(hearthPerMinute)
}
