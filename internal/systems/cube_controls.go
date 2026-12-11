package systems

import (
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
)

// CubeControlsSystem は、運転しているキューブの操縦盤からプレイヤーが外れていたら、そのキューブを停める。
// 運転の決まりは操縦盤に立っていることで、ポータルや押し出しのように移動の入力を通らずプレイヤーだけが動いても、
// 運転したまま帯をずらし続けないようにする
type CubeControlsSystem struct{}

// String はシステム名を返す
func (sys *CubeControlsSystem) String() string {
	return "CubeControlsSystem"
}

// Update は操縦盤から外れた運転を停める
func (sys *CubeControlsSystem) Update(world w.World) error {
	if cube, ok := query.DrivenCube(world); ok && !query.PlayerOnCubeControls(world, cube) {
		lifecycle.StopDriving(world, cube)
	}
	return nil
}
