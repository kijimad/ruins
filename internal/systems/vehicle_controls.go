package systems

import (
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
)

// VehicleControlsSystem は、運転している乗り物の操縦盤からプレイヤーが外れていたら、その乗り物を停める。
// 運転の決まりは操縦盤に立っていることで、ポータルや押し出しのように移動の入力を通らずプレイヤーだけが動いても、
// 運転したまま帯をずらし続けないようにする
type VehicleControlsSystem struct{}

// String はシステム名を返す
func (sys *VehicleControlsSystem) String() string {
	return "VehicleControlsSystem"
}

// Update は操縦盤から外れた運転を停める
func (sys *VehicleControlsSystem) Update(world w.World) error {
	if vehicle, ok := query.DrivenVehicle(world); ok && !query.PlayerOnVehicleControls(world, vehicle) {
		lifecycle.StopDriving(world, vehicle)
	}
	return nil
}
