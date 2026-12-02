package systems

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// CameraSystem はカメラをプレイヤーの位置へ合わせる
type CameraSystem struct{}

// String はシステム名を返す
// w.Updater interfaceを実装
func (sys CameraSystem) String() string {
	return "CameraSystem"
}

// Update はカメラをプレイヤーの位置へ合わせる
// w.Updater interfaceを実装
func (sys *CameraSystem) Update(world w.World) error {
	var playerGridElement *gc.GridElement

	// プレイヤー位置を取得
	playerQuery := ecs.NewFilter2[gc.Player, gc.GridElement](world.ECS).Query()
	for playerQuery.Next() {
		entity := playerQuery.Entity()
		playerGridElement = world.Components.GridElement.Get(entity)
	}

	camera := query.GetPlayerCamera(world)
	if camera == nil {
		return nil
	}

	// プレイヤー位置をピクセル座標に変換してカメラの目標位置に設定
	if playerGridElement != nil {
		camera.Target = consts.TileCenterToWorld(playerGridElement.Coord)
	}

	// カメラ位置を目標位置に即座にスナップする
	camera.Pos = camera.Target
	return nil
}
