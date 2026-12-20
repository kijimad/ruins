package query

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
)

func TestCalculateBuyPrice(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		baseValue int
		want      consts.Currency
	}{
		{"価値100", 100, 200},
		{"価値50", 50, 100},
		{"価値0", 0, 0},
		{"価値1", 1, 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, CalculateBuyPrice(tt.baseValue))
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
		{"価値100", 100, 50},
		{"価値50", 50, 25},
		{"価値0", 0, 0},
		{"価値1は切り捨てで0", 1, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, CalculateSellPrice(tt.baseValue))
		})
	}
}

// TestSellPrice は表示と取引で共有する売値を検証する。交渉倍率・個数連動・無価値な品の対価0を覆う
func TestSellPrice(t *testing.T) {
	t.Parallel()

	t.Run("価値0の売値は0", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()
		item := world.ECS.NewEntity()
		world.Components.Value.Add(item, &gc.Value{Value: 0})

		assert.Equal(t, consts.Currency(0), SellPrice(world, player, item, GetEntityCount(world, item)), "無価値な品の対価は0")
	})

	t.Run("倍率なしは価値の半分", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()
		item := world.ECS.NewEntity()
		world.Components.Value.Add(item, &gc.Value{Value: 100})

		assert.Equal(t, consts.Currency(50), SellPrice(world, player, item, GetEntityCount(world, item)), "CalculateSellPrice(100)=50")
	})

	t.Run("交渉スキルの売値倍率が乗る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()
		skills := gc.NewSkills()
		skills.Get("negotiation").Value = 50
		world.Components.Skills.Add(player, skills)
		item := world.ECS.NewEntity()
		world.Components.Value.Add(item, &gc.Value{Value: 100})

		// 交渉Lv50: 売値倍率 = 100 + 50*2 = 200
		assert.Equal(t, consts.Currency(100), SellPrice(world, player, item, GetEntityCount(world, item)), "売値倍率200%で50が倍額100")
	})

	t.Run("個数分だけ価値が乗る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()
		// 価値100の同種を3個バックパックへ。個数はスタックから導出される
		var item ecs.Entity
		for range 3 {
			e := world.ECS.NewEntity()
			world.Components.Value.Add(e, &gc.Value{Value: 100})
			world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "gem"})
			world.Components.LocationInBackpack.Add(e, &gc.LocationInBackpack{Owner: player})
			item = e
		}

		assert.Equal(t, consts.Currency(150), SellPrice(world, player, item, GetEntityCount(world, item)), "価値100×3個の半分")
	})
}

// TestBuyPrice は表示と取引で共有する買値を検証する。交渉倍率・個数連動を覆う
func TestBuyPrice(t *testing.T) {
	t.Parallel()

	t.Run("倍率なしは価値の2倍", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()
		item := world.ECS.NewEntity()
		world.Components.Value.Add(item, &gc.Value{Value: 100})

		assert.Equal(t, consts.Currency(200), BuyPrice(world, player, item, GetEntityCount(world, item)), "CalculateBuyPrice(100)=200")
	})

	t.Run("交渉スキルの買値倍率が乗る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()
		skills := gc.NewSkills()
		skills.Get("negotiation").Value = 25
		world.Components.Skills.Add(player, skills)
		item := world.ECS.NewEntity()
		world.Components.Value.Add(item, &gc.Value{Value: 100})

		// 交渉Lv25: 買値倍率 = 100 + 25*(-2) = 50
		assert.Equal(t, consts.Currency(100), BuyPrice(world, player, item, GetEntityCount(world, item)), "買値倍率50%で200が半額100")
	})

	t.Run("1個の値段を切り上げてから個数を掛ける", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()
		skills := gc.NewSkills()
		skills.Get("negotiation").Value = 5
		world.Components.Skills.Add(player, skills)
		item := world.ECS.NewEntity()
		world.Components.Value.Add(item, &gc.Value{Value: 1})

		// 交渉Lv5: 買値倍率 = 100 + 5*(-2) = 90。1個は 2*0.9=1.8 を切り上げて2
		assert.Equal(t, consts.Currency(2), BuyPrice(world, player, item, 1))
		assert.Equal(t, consts.Currency(2), BuyPrice(world, world.ECS.NewEntity(), item, 1), "倍率なしで割り切れる2は2のまま")
		assert.Equal(t, consts.Currency(20), BuyPrice(world, player, item, 10), "まとめ買いも1個ずつの買いと同じ額")
	})

	t.Run("負の倍率は0とみなす", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()
		skills := gc.NewSkills()
		skills.Get("negotiation").Value = 60
		world.Components.Skills.Add(player, skills)
		item := world.ECS.NewEntity()
		world.Components.Value.Add(item, &gc.Value{Value: 100})

		// 交渉Lv60: 買値倍率 = 100 + 60*(-2) = -20
		assert.Equal(t, consts.Currency(0), BuyPrice(world, player, item, 3))
	})
}

func TestGetItemValue(t *testing.T) {
	t.Parallel()

	t.Run("Valueコンポーネントがある場合", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()
		world.Components.Value.Add(entity, &gc.Value{Value: 80})

		assert.Equal(t, 80, GetItemValue(world, entity))
	})

	t.Run("Valueコンポーネントがない場合は0を返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		entity := world.ECS.NewEntity()

		assert.Equal(t, 0, GetItemValue(world, entity))
	})
}

func TestGetItemValue_ためるだけの入れ物は中身の割合を掛ける(t *testing.T) {
	t.Parallel()
	// 電池は価値 30、上限 1000
	tests := []struct {
		name   string
		rawID  string
		amount gc.EnergyAmount
		want   int
	}{
		{name: "満タンの電池", rawID: "battery", amount: 1000, want: 30},
		{name: "半分の電池", rawID: "battery", amount: 500, want: 15},
		{name: "空の電池は価値0", rawID: "battery", amount: 0, want: 0},
		{name: "自分で使う灯りはためた量で変わらない", rawID: "flashlight", amount: 0, want: 30},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			item := world.ECS.NewEntity()
			world.Components.Item.Add(item, &gc.Item{})
			world.Components.ItemSource.Add(item, &gc.ItemSource{ID: rawschema.ItemId(tt.rawID)})
			world.Components.Value.Add(item, &gc.Value{Value: 30})
			world.Components.EnergyStore.Add(item, &gc.EnergyStore{Kind: rawschema.EnergyKindElectric, Amount: tt.amount})
			if tt.rawID == "flashlight" {
				world.Components.EnergyConsumer.Add(item, &gc.EnergyConsumer{Kind: rawschema.EnergyKindElectric, PerMinute: 1})
			}

			assert.Equal(t, tt.want, GetItemValue(world, item))
		})
	}
}
