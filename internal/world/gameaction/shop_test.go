package gameaction

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCalculateBuyPrice(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		baseValue int
		want      consts.Currency
	}{
		{"価値100のアイテム", 100, 200},
		{"価値50のアイテム", 50, 100},
		{"価値0のアイテム", 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := query.CalculateBuyPrice(tt.baseValue)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCalculateSellPrice(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		baseValue int
		want      consts.Currency
	}{
		{"価値100のアイテム", 100, 50},
		{"価値50のアイテム", 50, 25},
		{"価値0のアイテム", 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := query.CalculateSellPrice(tt.baseValue)
			assert.Equal(t, tt.want, got)
		})
	}
}

// woodenSwordValue は wooden_sword の基準価値。価格計算の期待値に使う
const woodenSwordValue = 80

func TestBuyStock(t *testing.T) {
	t.Parallel()

	t.Run("在庫アイテムの購入成功", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// SpawnPlayer は Wallet を備えるので、所持金は Get して上書きする
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)
		world.Components.Wallet.Get(player).Currency = 1000

		merchant := world.ECS.NewEntity()
		item, err := lifecycle.SpawnStorageItem(world, "wooden_sword", 1, merchant)
		require.NoError(t, err)

		// 表示価格と取引で引かれる額は同じ1関数から出る
		expected := query.BuyPrice(world, player, item, query.GetEntityCount(world, item))
		require.NoError(t, BuyStock(world, player, item, query.GetEntityCount(world, item)))

		// 実体がプレイヤーのバックパックへ移り、商人の在庫から消えている
		require.True(t, world.Components.LocationInBackpack.Has(item))
		assert.Equal(t, player, world.Components.LocationInBackpack.Get(item).Owner)
		assert.False(t, world.Components.LocationInStorage.Has(item))

		assert.Equal(t, 1000-expected, query.GetCurrency(world, player))
	})

	t.Run("通貨不足で購入失敗", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)
		world.Components.Wallet.Get(player).Currency = 10

		merchant := world.ECS.NewEntity()
		item, err := lifecycle.SpawnStorageItem(world, "wooden_sword", 1, merchant)
		require.NoError(t, err)

		require.Error(t, BuyStock(world, player, item, query.GetEntityCount(world, item)))
		// 在庫に残ったまま
		assert.True(t, world.Components.LocationInStorage.Has(item))
	})

	t.Run("スタックは丸ごと買い代金は個数分になる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)
		world.Components.Wallet.Get(player).Currency = 1000

		merchant := world.ECS.NewEntity()
		rep, err := lifecycle.SpawnStorageItem(world, "wooden_sword", 3, merchant)
		require.NoError(t, err)

		// 表示価格は個数込み。取引で引かれる額と同じ1関数から出る
		expected := query.BuyPrice(world, player, rep, query.GetEntityCount(world, rep))
		require.NoError(t, BuyStock(world, player, rep, query.GetEntityCount(world, rep)))

		// 3個ともバックパックへ移り、在庫に同種は残らない
		assert.Equal(t, 3, query.GetEntityCount(world, rep), "バックパックのスタックが3個になる")
		assert.True(t, world.Components.LocationInBackpack.Has(rep))
		assert.Empty(t, query.GetStorageItems(world, merchant), "在庫は空になる")
		assert.Equal(t, 1000-expected, query.GetCurrency(world, player))
	})

	t.Run("束から選んだ個数だけ買い代金はその個数分になる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)
		world.Components.Wallet.Get(player).Currency = 1000
		merchant := world.ECS.NewEntity()
		rep, err := lifecycle.SpawnStorageItem(world, "wooden_sword", 3, merchant)
		require.NoError(t, err)

		expected := query.BuyPrice(world, player, rep, 2)
		require.NoError(t, BuyStock(world, player, rep, 2))

		assert.Len(t, query.GetStorageItems(world, merchant), 1, "在庫に1個残る")
		got, ok := query.FindStackInInventory(world, player, "wooden_sword")
		require.True(t, ok)
		assert.Equal(t, 2, query.GetEntityCount(world, got), "バックパックに2個入る")
		assert.Equal(t, 1000-expected, query.GetCurrency(world, player))
	})

	t.Run("束の数を超える個数を渡すと束の全部を買い代金も束の数の分になる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)
		world.Components.Wallet.Get(player).Currency = 1000
		merchant := world.ECS.NewEntity()
		rep, err := lifecycle.SpawnStorageItem(world, "wooden_sword", 3, merchant)
		require.NoError(t, err)

		expected := query.BuyPrice(world, player, rep, 3)
		require.NoError(t, BuyStock(world, player, rep, 10))

		assert.Empty(t, query.GetStorageItems(world, merchant), "在庫は空になる")
		got, ok := query.FindStackInInventory(world, player, "wooden_sword")
		require.True(t, ok)
		assert.Equal(t, 3, query.GetEntityCount(world, got), "バックパックに3個入る")
		assert.Equal(t, 1000-expected, query.GetCurrency(world, player))
	})

	t.Run("スタック全量の代金が払えなければ買えない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)
		// 1個分は払えるが3個分には足りない額にする
		world.Components.Wallet.Get(player).Currency = query.CalculateBuyPrice(woodenSwordValue) * 2

		merchant := world.ECS.NewEntity()
		rep, err := lifecycle.SpawnStorageItem(world, "wooden_sword", 3, merchant)
		require.NoError(t, err)

		require.Error(t, BuyStock(world, player, rep, query.GetEntityCount(world, rep)))
		// 在庫に3個とも残り、所持金も減らない
		assert.Equal(t, 3, query.GetEntityCount(world, rep))
		assert.True(t, world.Components.LocationInStorage.Has(rep))
		assert.Equal(t, query.CalculateBuyPrice(woodenSwordValue)*2, query.GetCurrency(world, player))
	})

	// query.Player のコールバック内で購入すると実体移送がクエリ反復中に走り
	// ワールドロック違反でパニックしていた回帰ケース
	t.Run("query.Player経由の購入でパニックしない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// query.Player は Player と FactionAlly を要求する。SpawnPlayer が両方備える
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)
		world.Components.Wallet.Get(player).Currency = 1000

		merchant := world.ECS.NewEntity()
		item, err := lifecycle.SpawnStorageItem(world, "wooden_sword", 1, merchant)
		require.NoError(t, err)

		expected := query.BuyPrice(world, player, item, query.GetEntityCount(world, item))
		var buyErr error
		require.NotPanics(t, func() {
			query.Player(world, func(p ecs.Entity) {
				buyErr = BuyStock(world, p, item, query.GetEntityCount(world, item))
			})
		})
		require.NoError(t, buyErr)
		assert.Equal(t, 1000-expected, query.GetCurrency(world, player))
	})
}

func TestSellStock(t *testing.T) {
	t.Parallel()

	t.Run("1個の売却", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)
		world.Components.Wallet.Get(player).Currency = 0

		merchant := world.ECS.NewEntity()

		item, err := lifecycle.SpawnBackpackItem(world, "wooden_sword", 1)
		require.NoError(t, err)

		// 表示価格と取引で得る額は同じ1関数から出る
		expected := query.SellPrice(world, player, item, query.GetEntityCount(world, item))
		require.NoError(t, SellStock(world, player, merchant, item, query.GetEntityCount(world, item)))

		// 代金を受け取り、実体が商人の在庫へ並ぶ
		assert.Equal(t, expected, query.GetCurrency(world, player))
		require.True(t, world.Components.LocationInStorage.Has(item))
		assert.Equal(t, merchant, world.Components.LocationInStorage.Get(item).Owner)
	})

	t.Run("束から選んだ個数だけ売り代金はその個数分になる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)
		world.Components.Wallet.Get(player).Currency = 0
		merchant := world.ECS.NewEntity()
		rep, err := lifecycle.SpawnBackpackItem(world, "wooden_sword", 5)
		require.NoError(t, err)

		expected := query.SellPrice(world, player, rep, 2)
		require.NoError(t, SellStock(world, player, merchant, rep, 2))

		assert.Len(t, query.GetStorageItems(world, merchant), 2, "在庫に2個並ぶ")
		left, ok := query.FindStackInInventory(world, player, "wooden_sword")
		require.True(t, ok)
		assert.Equal(t, 3, query.GetEntityCount(world, left), "バックパックに3個残る")
		assert.Equal(t, expected, query.GetCurrency(world, player))
	})

	t.Run("スタックは丸ごと売り代金は個数分になる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
		require.NoError(t, err)
		world.Components.Wallet.Get(player).Currency = 0

		merchant := world.ECS.NewEntity()
		rep, err := lifecycle.SpawnBackpackItem(world, "wooden_sword", 5)
		require.NoError(t, err)

		// 表示価格は個数込み。取引で得る額と同じ1関数から出る
		expected := query.SellPrice(world, player, rep, query.GetEntityCount(world, rep))
		require.NoError(t, SellStock(world, player, merchant, rep, query.GetEntityCount(world, rep)))

		// 5個とも商人の在庫へ移る
		assert.Equal(t, 5, query.GetEntityCount(world, rep), "在庫のスタックが5個になる")
		assert.True(t, world.Components.LocationInStorage.Has(rep))
		assert.Equal(t, expected, query.GetCurrency(world, player))
		// バックパックに同種は残らない
		_, found := query.FindStackInInventory(world, player, "wooden_sword")
		assert.False(t, found)
	})
}

func TestBuySellStock_個数が1未満なら何も動かさずエラーを返す(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		trade func(world w.World, player, merchant, item ecs.Entity) error
	}{
		{name: "買う", trade: func(world w.World, player, _, item ecs.Entity) error { return BuyStock(world, player, item, 0) }},
		{name: "売る", trade: func(world w.World, player, merchant, item ecs.Entity) error {
			return SellStock(world, player, merchant, item, 0)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
			require.NoError(t, err)
			world.Components.Wallet.Get(player).Currency = 1000
			merchant := world.ECS.NewEntity()
			item, err := lifecycle.SpawnStorageItem(world, "wooden_sword", 3, merchant)
			require.NoError(t, err)

			require.ErrorIs(t, tt.trade(world, player, merchant, item), errTradeCountInvalid)

			assert.Len(t, query.GetStorageItems(world, merchant), 3, "在庫は3個のまま")
			assert.Equal(t, consts.Currency(1000), query.GetCurrency(world, player))
		})
	}
}
