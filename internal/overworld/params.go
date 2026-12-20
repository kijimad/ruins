package overworld

import "github.com/kijimaD/ruins/internal/consts"

// GenParams は地上の地図の生成の調整値。広域の層と施設の層に分けて持ち、生成の入口から引数で渡す
type GenParams struct {
	WideArea WideAreaParams
	Facility FacilityParams
}

// WideAreaParams は広域の生成の調整値
type WideAreaParams struct {
	// LootMultiplier は屋外に撒く物を置くタイルの数に掛ける倍率
	LootMultiplier float64
	// EnemyMultiplier は市街地の街路に湧かせる敵の数に掛ける倍率
	EnemyMultiplier float64
	// RoadsideRange は道沿いの散布にする半径。道・集落のチャンクと区域からこのチャンク数以内を道沿いにする
	RoadsideRange consts.Chunk
	// BigPhaseMod は大物を乗せる位相の法。候補タイルを (x + scatterBigPhaseK*y) mod P へ分け、
	// 大物は位相0のタイルにだけ乗せる。実効の密度が 1/P に薄まり、P が通りやすさのつまみになる
	BigPhaseMod consts.Tile
}

// FacilityParams は施設の生成の調整値
type FacilityParams struct {
	// LootMultiplier は収納から引く回数と、床に置く物の山の数に掛ける倍率
	LootMultiplier float64
	// EnemyMultiplier は絵の敵のマスに敵を置く確率。1マスに1体までなので、1以上はすべてのマスに置く
	EnemyMultiplier float64
}

// DefaultGenParams は遊ぶときの調整値を返す
func DefaultGenParams() GenParams {
	return GenParams{
		WideArea: WideAreaParams{LootMultiplier: 1, EnemyMultiplier: 1, RoadsideRange: 1, BigPhaseMod: 3},
		Facility: FacilityParams{LootMultiplier: 1, EnemyMultiplier: 1},
	}
}
