package systems

import (
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
)

// VehicleDriverSystem は、運転している乗り物の車体からプレイヤーが外れていたら、その乗り物を停める。
// 運転の決まりは車体の上に立っていることで、ポータルや押し出しのように移動の入力を通らずプレイヤーだけが動いても、
// 運転したまま帯をずらし続けないようにする
type VehicleDriverSystem struct{}

// String はシステム名を返す
func (sys *VehicleDriverSystem) String() string {
	return "VehicleDriverSystem"
}

// Update は車体から外れた運転を停める
func (sys *VehicleDriverSystem) Update(world w.World) error {
	if vehicle, ok := query.DrivenVehicle(world); ok && !query.PlayerOnVehicleBody(world, vehicle) {
		lifecycle.StopDriving(world, vehicle)
	}
	return nil
}
