package mapplanner

import (
	"errors"
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	w "github.com/kijimaD/ruins/internal/world"
)

// errNoPlacementPosition は全セレクタが配置位置を見つけられなかったときに返す
var errNoPlacementPosition = errors.New("no placement position found")

// positionSelector は配置位置を選択する関数型。
type positionSelector func(planData *MetaPlan, world w.World) (consts.Tile, consts.Tile, bool)

// findPosition はセレクタを順に試し、最初に成功した結果を返す。
// 全セレクタが失敗した場合はエラーを返す
func findPosition(planData *MetaPlan, world w.World, selectors ...positionSelector) (consts.Tile, consts.Tile, error) {
	for _, sel := range selectors {
		if x, y, ok := sel(planData, world); ok {
			return x, y, nil
		}
	}
	return 0, 0, fmt.Errorf("%w: all %d selectors failed", errNoPlacementPosition, len(selectors))
}

// inRoomSelector は指定された部屋内からランダムに配置位置を選択する
func inRoomSelector(room gc.Rect, maxAttempts int) positionSelector {
	return func(planData *MetaPlan, world w.World) (consts.Tile, consts.Tile, bool) {
		return planData.randomPositionInRoom(room, world, maxAttempts)
	}
}

// onMapSelector はマップ全体からランダムに配置位置を選択する
func onMapSelector(maxAttempts int) positionSelector {
	return func(planData *MetaPlan, world w.World) (consts.Tile, consts.Tile, bool) {
		for range maxAttempts {
			x := consts.Tile(planData.RNG.IntN(int(planData.Level.TileWidth)))
			y := consts.Tile(planData.RNG.IntN(int(planData.Level.TileHeight)))
			if planData.IsSpawnableTile(world, x, y) {
				return x, y, true
			}
		}
		return 0, 0, false
	}
}

// nearSelector は指定座標の周辺かつ部屋内から配置位置を選択する
func nearSelector(centerX, centerY consts.Tile, radius int, room gc.Rect, maxAttempts int) positionSelector {
	return func(planData *MetaPlan, world w.World) (consts.Tile, consts.Tile, bool) {
		return planData.randomPositionNear(centerX, centerY, radius, room, world, maxAttempts)
	}
}

// reachableSelector はマップ全体からランダムに選び、部屋内かつプレイヤーから到達可能な位置を返す
func reachableSelector(pf *PathFinder, playerPos plane.Coord[consts.Tile], maxAttempts int) positionSelector {
	return func(planData *MetaPlan, world w.World) (consts.Tile, consts.Tile, bool) {
		for range maxAttempts {
			x := consts.Tile(planData.RNG.IntN(int(planData.Level.TileWidth)))
			y := consts.Tile(planData.RNG.IntN(int(planData.Level.TileHeight)))
			if planData.IsSpawnableTile(world, x, y) &&
				planData.isInAnyRoom(x, y) &&
				pf.IsReachable(playerPos, plane.Coord[consts.Tile]{X: x, Y: y}) {
				return x, y, true
			}
		}
		return 0, 0, false
	}
}

// minDistanceReachableSelector はマップ全体からランダムに選び、
// 部屋内かつ全基準点から到達可能かつ最低歩数以上離れた位置を返す
func minDistanceReachableSelector(pf *PathFinder, referencePoints []plane.Coord[consts.Tile], minDist int, maxAttempts int) positionSelector {
	return func(planData *MetaPlan, world w.World) (consts.Tile, consts.Tile, bool) {
		for range maxAttempts {
			x := consts.Tile(planData.RNG.IntN(int(planData.Level.TileWidth)))
			y := consts.Tile(planData.RNG.IntN(int(planData.Level.TileHeight)))
			if !planData.IsSpawnableTile(world, x, y) || !planData.isInAnyRoom(x, y) {
				continue
			}
			farEnough := true
			for _, ref := range referencePoints {
				path := pf.FindPath(ref, plane.Coord[consts.Tile]{X: x, Y: y})
				if len(path) == 0 || len(path) < minDist {
					farEnough = false
					break
				}
			}
			if farEnough {
				return x, y, true
			}
		}
		return 0, 0, false
	}
}
