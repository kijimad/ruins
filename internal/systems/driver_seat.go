package systems

import (
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
)

// DriverSeatSystem は、運転しているキューブの運転席からプレイヤーが外れていたら、そのキューブを停める。
// 運転の決まりは運転席に立っていることで、ポータルや押し出しのように移動の入力を通らずプレイヤーだけが動いても、
// 運転したまま帯をずらし続けないようにする
type DriverSeatSystem struct{}

// String はシステム名を返す
func (sys *DriverSeatSystem) String() string {
	return "DriverSeatSystem"
}

// Update は運転席から外れた運転を停める
func (sys *DriverSeatSystem) Update(world w.World) error {
	if cube, ok := query.DrivenCube(world); ok && !query.PlayerOnDriverSeat(world, cube) {
		lifecycle.StopDriving(world, cube)
	}
	return nil
}
