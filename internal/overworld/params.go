package overworld

// GenParams は地上の地図の生成の調整値。広域の層と施設の層に分けて持ち、生成の入口から引数で渡す
type GenParams struct {
	WideArea WideAreaParams
	Facility FacilityParams
}

// WideAreaParams は広域の生成の調整値
type WideAreaParams struct {
	// LootMultiplier は屋外に撒く物を置くタイルの数に掛ける倍率
	LootMultiplier float64
}

// FacilityParams は施設の生成の調整値
type FacilityParams struct {
	// LootMultiplier は収納から引く回数と、床に置く物の山の数に掛ける倍率
	LootMultiplier float64
}

// DefaultGenParams は遊ぶときの調整値を返す
func DefaultGenParams() GenParams {
	return GenParams{
		WideArea: WideAreaParams{LootMultiplier: 1},
		Facility: FacilityParams{LootMultiplier: 1},
	}
}
