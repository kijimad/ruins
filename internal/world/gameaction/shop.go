package gameaction

import (
	"errors"
	"fmt"

	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

var (
	// errConsumeCurrency は購入代金の支払いに失敗したときに返す
	errConsumeCurrency = errors.New("failed to consume currency")
	// errAddCurrency は売却代金の付与に失敗し、品を手元へ戻したときに返す
	errAddCurrency = errors.New("failed to add currency")
	// errTradeCountInvalid は売り買いする個数が1未満であることを示す。構築ミスのシステムエラー
	errTradeCountInvalid = errors.New("trade count is less than 1")
)

// BuyStock はプレイヤーが商人の在庫アイテムを count 個買う。一覧の1行はスタック代表なので、
// 同一スタックから count 個を買い、代金は個数×単価にする。実体を商人の収納からバックパックへ移す。
// 通貨が足りなければ何もせずエラーを返す
func BuyStock(world w.World, player ecs.Entity, item ecs.Entity, count int) error {
	if count < 1 {
		return errTradeCountInvalid
	}
	// 額と移す個数を揃えるため、先に束から移す実体を切り出し、その数で値段を出す
	units := query.StackUnits(world, item, count)
	price := query.BuyPrice(world, player, item, len(units))

	if !query.HasCurrency(world, player, price) {
		return fmt.Errorf("not enough currency: need %d, have %d", price, query.GetCurrency(world, player))
	}
	if !query.ConsumeCurrency(world, player, price) {
		return errConsumeCurrency
	}

	// 実体をバックパックへ移す。移送に失敗したら通貨を返して整合を保つ
	if _, err := lifecycle.MoveMembersToBackpack(world, units, player); err != nil {
		if refundErr := query.AddCurrency(world, player, price); refundErr != nil {
			return fmt.Errorf("move failed and refund also failed: %w (refund error: %w)", err, refundErr)
		}
		return fmt.Errorf("failed to move items to backpack: %w", err)
	}

	return nil
}

// SellStock はプレイヤーが持ち物を商人へ count 個売る。一覧の1行はスタック代表なので、
// 同一スタックから count 個を売り、代金は個数×単価で受け取る。実体は商人の収納へ移り店頭に並ぶ
func SellStock(world w.World, player ecs.Entity, merchant ecs.Entity, item ecs.Entity, count int) error {
	if count < 1 {
		return errTradeCountInvalid
	}
	// 移す実体と額は移動前に確定する。移動後は位置が変わり、束の数え上げ範囲がずれる
	units := query.StackUnits(world, item, count)
	price := query.SellPrice(world, player, item, len(units))

	if _, err := lifecycle.MoveMembersToStorage(world, units, merchant); err != nil {
		return fmt.Errorf("failed to move items to merchant storage: %w", err)
	}
	// 代金の付与に失敗したら移した実体を手元へ戻し、品も金も失わないようにする。BuyStock の返金と対称
	if err := query.AddCurrency(world, player, price); err != nil {
		if _, rbErr := lifecycle.MoveMembersToBackpack(world, units, player); rbErr != nil {
			return fmt.Errorf("payment failed and item rollback also failed: %w (rollback error: %w)", err, rbErr)
		}
		return fmt.Errorf("%w: %w", errAddCurrency, err)
	}

	return nil
}
