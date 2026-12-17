package query

import (
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// 価格倍率
const (
	BuyPriceMultiplier  = 2.0 // 購入価格は価値の2倍
	SellPriceMultiplier = 0.5 // 売却価格は価値の半分
)

// CalculateBuyPrice は購入価格を計算する（価値の2倍）
func CalculateBuyPrice(baseValue int) consts.Currency {
	return consts.Currency(float64(baseValue) * BuyPriceMultiplier)
}

// CalculateSellPrice は売却価格を計算する（価値の半分）
func CalculateSellPrice(baseValue int) consts.Currency {
	return consts.Currency(float64(baseValue) * SellPriceMultiplier)
}

// BuyPrice はプレイヤーが entity を count 個買うときの、交渉スキルの買値倍率込みの購入価格を返す。
// 店頭の表示価格と取引価格をこの1関数で揃える。店頭の表示には束の数を渡す。
// 1個の値段を倍率込みで切り上げてから個数を掛ける。まとめ買いと1個ずつの買いで額が揃い、端数で安く買えない。
// 倍率は0未満を0とみなす。負の倍率では整数の割り算が0の側へ丸まり、切り上げにならない
func BuyPrice(world w.World, player ecs.Entity, entity ecs.Entity, count int) consts.Currency {
	price := int(CalculateBuyPrice(GetItemValue(world, entity)))
	pct := max(int(ProficiencyValue(world, player, rawschema.ProficiencyIdBuyPrice)), 0)
	base := int(consts.PercentBase)
	return consts.Currency((price*pct + base - 1) / base * count)
}

// SellPrice はプレイヤーが entity を count 個売るときの、交渉スキルの売値倍率込みの売却価格を返す。
// 店頭の表示価格と取引価格をこの1関数で揃える。店頭の表示には束の数を渡す。
// 買値と違いまとめて切り捨てる。分けて売るとプレイヤーが損をするだけで、安い品もまとめれば値が付く。
// 無価値な品は素直に 0 を返す。売却自体は他の品と同様に可能で、対価が 0 になるだけ
func SellPrice(world w.World, player ecs.Entity, entity ecs.Entity, count int) consts.Currency {
	base := GetItemValue(world, entity) * count
	price := CalculateSellPrice(base)
	return consts.Currency(ProficiencyValue(world, player, rawschema.ProficiencyIdSellPrice).ApplyInt(int(price)))
}

// GetItemValue はアイテムの基本価値を取得する。ためるだけの入れ物は中身の割合を掛け、空の入れ物は価値0になる
func GetItemValue(world w.World, entity ecs.Entity) int {
	if !world.Components.Value.Has(entity) {
		return 0
	}
	value := world.Components.Value.Get(entity).Value
	if !IsEnergyContainer(world, entity) {
		return value
	}
	if current, capacity, _ := Remaining(world, entity); capacity > 0 {
		return value * current / capacity
	}
	return value
}
