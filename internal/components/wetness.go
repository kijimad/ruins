package components

import "github.com/kijimaD/ruins/internal/consts"

// WetnessMax は濡れの量の上限。乾く量を整数で数えても、0℃ 少し上の湿った所の小さな値が0に丸まらないよう大きく取る。
// 1ターンに乾く量は1分のターン数が増えるほど小さくなるので、上限も1分のターン数 consts.Minute を掛けて広げる。時間の量ではない
const WetnessMax = 100000 * int(consts.Minute)

// Wetness は体の濡れの量。0 で乾いている。段階の境目は NeedDefs の Wetness が持ち、Current/Max の比で決める
type Wetness Pool[int]

// NewWetness は乾いた状態の濡れを作る
func NewWetness() *Wetness {
	return &Wetness{Max: WetnessMax}
}

// Ratio は濡れの割合を 0 から 1 で返す
func (w *Wetness) Ratio() float64 {
	if w.Max <= 0 {
		return 0
	}
	return float64(w.Current) / float64(w.Max)
}

// Stage は今の濡れの段階を返す。量が0のときだけ乾いた段階で、0より大きければ濡れた段階のどれかになる
func (w *Wetness) Stage(defs NeedDefs) WetnessStage {
	return defs.WetnessStageAt(w.Current, w.Ratio())
}
