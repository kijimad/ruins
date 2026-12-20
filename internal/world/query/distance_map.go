package query

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// GetRaidDistanceMap はシングルトンから、RaidTargets の的からの距離の地図を取得する。未構築なら作る。手番の外で引くと
// 前の手番の地図が返る
func GetRaidDistanceMap(world w.World) *plane.DistanceMap[consts.Tile] {
	m := GetSingleton[gc.RaidDistanceMap](world, world.Components.RaidDistanceMap)
	if m == nil {
		return nil
	}
	if !m.Built {
		buildDistanceMap(world, &m.DistanceMap, RaidTargets(world))
		m.Built = true
	}
	return &m.DistanceMap
}

// InvalidateRaidDistanceMap は襲撃の的からの距離の地図を無効化する。空間の索引と違い、物が動くたびには呼ばず、敵の
// 手番の初めにだけ呼ぶ。手番の間は古い地図を全員で下る
func InvalidateRaidDistanceMap(world w.World) {
	if m := GetSingleton[gc.RaidDistanceMap](world, world.Components.RaidDistanceMap); m != nil {
		m.Built = false
	}
}

// buildDistanceMap は各マスの重みを書き出し、的 targets から距離を広げる。重みは Spread の前提の 1 か
// gc.DistanceMapObstacleCost か通れないかに閉じる。空いたマスとプレイヤー側のマスは重み1にし、殴る相手を避けない。
// プレイヤー側でないキャラクターのマスと、道具が要らず硬さも無い HP を持つ置物のマスは重み gc.DistanceMapObstacleCost にし、
// 壊して進ませる。壁や地形、スポナー、道具が無いと削れない置物、硬さを持つ置物は通れない
func buildDistanceMap(world w.World, m *plane.DistanceMap[consts.Tile], targets []plane.Coord[consts.Tile]) {
	si := GetSpatialIndex(world)
	if si == nil {
		m.Reset(0, 0)
		return
	}
	m.Reset(si.MapWidth, si.MapHeight)
	for g, blocked := range si.Blocked {
		if blocked {
			m.Block(g.Coord)
		}
	}
	// 道具が無いと削れない置物と硬い置物は、殴っても進めないことがあるので塞いだままにし、門や扉へ回らせる。
	// 硬さを超えられるかは敵ごとに違うが、地図は敵みんなで1枚なので硬さがあれば塞ぐ。raw の行は id ごとに1度だけ引く
	tough := map[rawschema.PropId]bool{}
	q := ActiveFilter3[gc.Prop, gc.HP, gc.GridElement](world).Without(ecs.C[gc.EnemySpawner]()).Query()
	for q.Next() {
		_, _, g := q.Get()
		if !m.Blocked(g.Coord) {
			continue
		}
		// 据え付けた設備のように置物の行から生まれていない置物は、分解の定義も硬さも持たない
		id, ok := PropIDOf(world, q.Entity())
		blocked := false
		if ok {
			var seen bool
			blocked, seen = tough[id]
			if !seen {
				def, found := raw.FindDisassembly(world.Resources.RawMaster, id)
				blocked = (found && raw.ToolRequired(def)) || PropHardness(world, q.Entity()) > 0
				tough[id] = blocked
			}
		}
		if !blocked {
			m.SetCost(g.Coord, gc.DistanceMapObstacleCost)
		}
	}
	for g, e := range si.Characters {
		if m.Blocked(g.Coord) {
			continue
		}
		if IsAlly(world, e) {
			continue
		}
		m.SetCost(g.Coord, gc.DistanceMapObstacleCost)
	}
	m.Spread(targets)
}
