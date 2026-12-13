package components

import (
	"github.com/kijimaD/ruins/internal/consts"
)

// Burning は今まさに燃えているエンティティに付く状態。地面のタイルに宿る。
// 燃料を貯め込まず残量だけを持ち、くべた燃料は Remaining へ畳み込む。
// Burning がある間だけ同じエンティティの HeatSource が暖房として効く。
type Burning struct {
	Remaining consts.Turn // 残りの燃焼ターン数。毎ターン減り、0 以下で Burning が外れて火が消える。着火や給油でここへ燃料が畳み込まれる
}

// Hearth は燃料をくべて火を入れる炉に付く。火を入れると同じエンティティに Burning が付き、燃えている間だけ
// HeatSource と LightSource が効く。燃え尽きても炉は残り、Burning だけが外れる
type Hearth struct {
	Efficiency int // 燃焼効率の百分率。地面直の火の効率の代わりに使う
}
