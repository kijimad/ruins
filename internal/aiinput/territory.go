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

// territoryMaxVisit は縄張りへ戻る道を探すマスの数の上限
const territoryMaxVisit = 4096

// territoryStep は縄張りへ戻る一歩を探した結果
type territoryStep string

const (
	// territoryMove は返した一歩へ進む
	territoryMove territoryStep = "move"
	// territoryWait はその手番は待つ
	territoryWait territoryStep = "wait"
	// territoryLost は縄張りへ戻る道が無い
	territoryLost territoryStep = "lost"
)

// stepIntoTerritory は from から縄張りへ向かう最短の道の最初の一歩を、幅優先で探す。壁と閉じた扉は避け、最初の一歩が
// ほかのキャラクターに塞がれていれば待つ。探すマスが territoryMaxVisit を超えたら closerStep に任せる
func stepIntoTerritory(world w.World, mover ecs.Entity, from, origin consts.Coord[consts.Tile]) (consts.Coord[consts.Tile], territoryStep) {
	si := query.GetSpatialIndex(world)
	if si == nil {
		return consts.Coord[consts.Tile]{}, territoryWait
	}
	open := func(c consts.Coord[consts.Tile]) bool {
		return inMap(si, c) && !si.IsBlocked(c)
	}
	first := map[consts.Coord[consts.Tile]]consts.Coord[consts.Tile]{from: from}
	queue := []consts.Coord[consts.Tile]{from}
	for len(queue) > 0 {
		if len(first) > territoryMaxVisit {
			return closerStep(world, si, mover, from, origin)
		}
		cur := queue[0]
		queue = queue[1:]
		for _, d := range territoryDirs {
			next := cur.Add(d)
			if _, seen := first[next]; seen || !open(next) {
				continue
			}
			// 斜めは activity.CanMoveTo と同じく、縦横の隣がどちらも塞がっていれば抜けない
			if d.X != 0 && d.Y != 0 && si.IsBlocked(cur.Add(consts.Coord[consts.Tile]{X: d.X})) && si.IsBlocked(cur.Add(consts.Coord[consts.Tile]{Y: d.Y})) {
				continue
			}
			step := first[cur]
			if cur == from {
				step = next
			}
			first[next] = step
			if geometry.ChebyshevDistance(next, origin) <= int(consts.TerritorialRadius) {
				if activity.CanMoveTo(world, step, from, mover) {
					return step, territoryMove
				}
				return consts.Coord[consts.Tile]{}, territoryWait
			}
			queue = append(queue, next)
		}
	}
	return consts.Coord[consts.Tile]{}, territoryLost
}

// closerStep は from の隣のうち、中心 origin へ近づくマスへ進む。チェビシェフ距離が縮むマスを先に、縦か横の差の片方だけが
// 縮むマスを次に試す。近づくマスがほかのキャラクターに塞がれているだけなら待ち、全て壁か閉じた扉なら道を失ったとする
func closerStep(world w.World, si *gc.SpatialIndex, mover ecs.Entity, from, origin consts.Coord[consts.Tile]) (consts.Coord[consts.Tile], territoryStep) {
	d := geometry.ChebyshevDistance(from, origin)
	dx, dy := geometry.Abs(origin.X-from.X), geometry.Abs(origin.Y-from.Y)
	closer := func(next consts.Coord[consts.Tile]) bool {
		return geometry.ChebyshevDistance(next, origin) < d
	}
	slides := func(next consts.Coord[consts.Tile]) bool {
		nx, ny := geometry.Abs(origin.X-next.X), geometry.Abs(origin.Y-next.Y)
		return (nx < dx && ny <= dy) || (ny < dy && nx <= dx)
	}
	result := territoryLost
	for _, toward := range []func(consts.Coord[consts.Tile]) bool{closer, slides} {
		for _, dir := range territoryDirs {
			next := from.Add(dir)
			if !toward(next) || !inMap(si, next) || si.IsBlocked(next) {
				continue
			}
			if dir.X != 0 && dir.Y != 0 && si.IsBlocked(from.Add(consts.Coord[consts.Tile]{X: dir.X})) && si.IsBlocked(from.Add(consts.Coord[consts.Tile]{Y: dir.Y})) {
				continue
			}
			if activity.CanMoveTo(world, next, from, mover) {
				return next, territoryMove
			}
			result = territoryWait
		}
	}
	return consts.Coord[consts.Tile]{}, result
}

// inMap は c が空間の索引の地図の中かを返す
func inMap(si *gc.SpatialIndex, c consts.Coord[consts.Tile]) bool {
	return c.X >= 0 && c.Y >= 0 && c.X < si.MapWidth && c.Y < si.MapHeight
}
