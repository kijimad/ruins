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

// territoryMaxVisit は縄張りへ戻る道を探すマスの数の上限。遠くまで追った敵でも1回の探索の重さを抑える
const territoryMaxVisit = 4096

// territoryStep は縄張りへ戻る一歩を探した結果
type territoryStep string

const (
	// territoryMove は返した一歩へ進む
	territoryMove territoryStep = "move"
	// territoryWait はその手番は待つ。最初の一歩をほかのキャラクターが塞いでいる
	territoryWait territoryStep = "wait"
	// territoryLost は壁か閉じた扉に閉ざされて縄張りへ戻る道が無い
	territoryLost territoryStep = "lost"
)

// stepIntoTerritory は from から、縄張りの中心 origin から consts.TerritorialRadius 以内のマスへ向かう最短の道の、最初の
// 一歩を探す。縄張りの外で相手を見失った敵だけが使うので、手番ごとの地図を作らず、幅優先で探す。
//
// 道は壁と閉じた扉を避けて探す。敵は扉を開けないので、閉じた扉は壁と同じく長く続く塞がりに数える。ほかのキャラクターに
// 塞がれるのは一時のことなので、最初の一歩が塞がれていれば待つ。道が無い時だけ territoryLost を返す。探すマスが
// territoryMaxVisit を超えたら、道の有無を決めずに、中心との距離が縮む一歩へ進む。縮む一歩も壁か閉じた扉に塞がれて
// いれば、道を失ったとみなす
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

// closerStep は from の隣のうち、中心 origin へ近づくマスへ進む。チェビシェフ距離が縮むマスを先に、縮まなくても中心との
// 縦か横の差の片方が縮み、もう片方が増えないマスを次に試す。斜めの位置で、真っすぐ近づく1マスが壁でも、縦か横へ滑って
// 回り込めるようにする。近づくマスがほかのキャラクターに塞がれているだけなら待つ。近づくマスが全て壁か閉じた扉か、
// 斜めの角を抜けられないマスなら、探すマスの上限の中で道を見つけられず、近づく一歩も無いので、道を失ったとみなす。
// 待ち続けると、手番ごとに上限までのマスを探し直すことになる。どちらの一歩も、チェビシェフ距離と縦横の差の和の組を前より
// 小さくするので、この一歩だけで歩き続ける間は同じマスを行き来しない。幅優先で道が見つかる手番と入れ替わる所では、この
// 保証は効かない。中心と縦か横に並んだ位置では滑る一歩が無いので、近づく3マスが壁なら道を失う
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
			// 地図の外は壁と同じに数える。塞がりに数えると、待ち続けて手番ごとに探し直す
			if !toward(next) || !inMap(si, next) || si.IsBlocked(next) {
				continue
			}
			// 斜めは、縦横の隣の2マスがどちらも塞がっていれば抜けない。壁と同じく長く続く塞がりに数える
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
