package components

import "github.com/kijimaD/ruins/internal/rawschema"

// EnergyAmount はためる量。単位は種別ごとに、熱は熱量、油と電気は灯りが1分に使う量
type EnergyAmount int

// EnergyStore はためる物。1つの実体は1つの種別だけをためる。上限は持ち主から query で導く
type EnergyStore struct {
	Kind   rawschema.EnergyKind
	Amount EnergyAmount
}

// EnergyConsumer は使い方の決まり。働いている間、同じ種別の引き先から毎分 PerMinute を引く。
// 引き先は自分の EnergyStore か、無ければ載せたキューブ。Ignite が真の物は、点けるのに火種が要る
type EnergyConsumer struct {
	Kind      rawschema.EnergyKind
	PerMinute EnergyAmount
	Ignite    bool
}

// Switch は点け消しの状態。持たない物は常に働く。生成時はオフ
type Switch struct {
	On bool
}
