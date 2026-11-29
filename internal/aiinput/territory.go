package aiinput

import (
	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/geometry"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// territoryDirs は縄張りへ戻る道を広げる8方向
var territoryDirs = [...]consts.Coord[consts.Tile]{
	{X: 0, Y: -1}, {X: 0, Y: 1}, {X: -1, Y: 0}, {X: 1, Y: 0},
	{X: -1, Y: -1}, {X: 1, Y: -1}, {X: -1, Y: 1}, {X: 1, Y: 1},
}

// territoryReturnLimit は縄張りへ戻る道を探す四角の、縄張りの中心からの半径の上限
const territoryReturnLimit = 32

// stepIntoTerritory は from から、縄張りの中心 origin から consts.TerritorialRadius 以内のマスへ向かう最短の道の、最初の
// 一歩を返す。幅優先で探し、探す範囲は origin を中心に、from までの距離に縄張りの半径を足した四角に絞り、
// territoryReturnLimit を超えない。縄張りの外で相手を見失った敵だけが使うので、手番ごとの地図を作らない。道が無ければ
// false を返す
func stepIntoTerritory(world w.World, mover ecs.Entity, from, origin consts.Coord[consts.Tile]) (consts.Coord[consts.Tile], bool) {
	si := query.GetSpatialIndex(world)
	if si == nil {
		return consts.Coord[consts.Tile]{}, false
	}
	limit := min(geometry.ChebyshevDistance(from, origin)+int(consts.TerritorialRadius), territoryReturnLimit)
	open := func(c consts.Coord[consts.Tile]) bool {
		if c.X < 0 || c.Y < 0 || c.X >= si.MapWidth || c.Y >= si.MapHeight {
			return false
		}
		if geometry.ChebyshevDistance(c, origin) > limit {
			return false
		}
		key := gc.GridElement{Coord: c}
		if si.Blocked[key] {
			return false
		}
		_, occupied := si.Characters[key]
		return !occupied
	}
	first := map[consts.Coord[consts.Tile]]consts.Coord[consts.Tile]{from: from}
	queue := []consts.Coord[consts.Tile]{from}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, d := range territoryDirs {
			next := cur.Add(d)
			if _, seen := first[next]; seen || !open(next) {
				continue
			}
			// 斜めは、縦横の隣の2マスがどちらも塞がっていれば抜けない。移る時の判定 activity.CanMoveTo とそろえる
			if d.X != 0 && d.Y != 0 && si.IsBlocked(cur.Add(consts.Coord[consts.Tile]{X: d.X})) && si.IsBlocked(cur.Add(consts.Coord[consts.Tile]{Y: d.Y})) {
				continue
			}
			step := first[cur]
			if cur == from {
				step = next
			}
			first[next] = step
			if geometry.ChebyshevDistance(next, origin) <= int(consts.TerritorialRadius) {
				return step, activity.CanMoveTo(world, step, from, mover)
			}
			queue = append(queue, next)
		}
	}
	return consts.Coord[consts.Tile]{}, false
}
