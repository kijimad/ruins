package raw

import "github.com/kijimaD/ruins/internal/rawschema"

// BiomeContains は年平均の気温 temp と年降水量 precip が、生物群系の行 b の範囲に入るかを返す。範囲は下限を含み上限を含まず、
// 省いた側は果てまで続く。標高の下限は見ない
func BiomeContains(b rawschema.Biome, temp, precip float64) bool {
	in := func(v float64, lo, hi *int) bool {
		return (lo == nil || v >= float64(*lo)) && (hi == nil || v < float64(*hi))
	}
	return in(temp, b.MinTemp, b.MaxTemp) && in(precip, b.MinPrecip, b.MaxPrecip)
}
