package query

import (
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// CanMoveTo は mover が from から to へ1歩動けるかを返す。from は斜めに動くときの壁のすり抜けを止めるのに使う。
// to にいるキャラクターは塞ぐが、mover 本人は塞がない。キューブの車体は運転しているプレイヤーを乗せたまま動くので、
// 行き先に本人がいることがある
func CanMoveTo(world w.World, to, from plane.Coord[consts.Tile], mover ecs.Entity) bool {
	si := GetSpatialIndex(world)
	if si == nil {
		return false
	}

	if to.X < 0 || to.Y < 0 || to.X >= si.MapWidth || to.Y >= si.MapHeight {
		return false
	}

	// 斜め移動の場合、隣接する直交2方向が両方ブロックされていれば通行不可
	d := to.Sub(from)
	if d.X != 0 && d.Y != 0 {
		if si.IsBlocked(from.Add(plane.Coord[consts.Tile]{X: d.X})) && si.IsBlocked(from.Add(plane.Coord[consts.Tile]{Y: d.Y})) {
			return false
		}
	}

	if si.IsBlocked(to) {
		return false
	}

	if e, ok := si.CharacterAt(to); ok && e != mover {
		return false
	}

	return true
}
