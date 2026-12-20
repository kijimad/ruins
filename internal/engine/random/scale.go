package random

import "math"

// Scale は n に0以上の倍率 m を掛けた数を返す。端数は、その大きさの確率で1に切り上げるので、期待値は n*m になる。
// 端数が無ければ r を引かないので、倍率1は乱数の消費も含めて n をそのまま返す
func Scale(r Roller, n int, m float64) int {
	v := float64(n) * m
	q := math.Floor(v)
	if f := v - q; f > 0 && r.Float64() < f {
		q++
	}
	return int(q)
}
