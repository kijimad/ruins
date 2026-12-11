package systems

import (
	"math"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// bodyXform は車体の上の物を、乗り物と一緒に回して描くための中心と角度
type bodyXform struct {
	cx, cz, sin, cos float64
}

// apply は点 (px, pz) を車体の中心の周りに回す
func (x bodyXform) apply(px, pz float64) (float64, float64) {
	dx, dz := px-x.cx, pz-x.cz
	return x.cx + dx*x.cos - dz*x.sin, x.cz + dx*x.sin + dz*x.cos
}

// cubeTurnRate は1フレームで目標の角度へ寄せる割合
const cubeTurnRate = 0.2

// facingAngle は前の向きを、北を0とする時計回りの角度にする
func facingAngle(f consts.Coord[consts.Tile]) float64 {
	return math.Atan2(float64(f.X), -float64(f.Y))
}

// cubeBodyXforms は車体の各マスから、そのキューブの回し方を引く表を返す。回す中心は操縦盤のマスの中心
func (sys *Render3DSystem) cubeBodyXforms(world w.World) map[consts.Coord[consts.Tile]]bodyXform {
	if sys.cubeAngles == nil {
		sys.cubeAngles = map[ecs.Entity]float64{}
	}
	out := map[consts.Coord[consts.Tile]]bodyXform{}
	alive := map[ecs.Entity]bool{}
	q := query.ActiveFilter2[gc.Cube, gc.GridElement](world).Query()
	for q.Next() {
		cube := q.Entity()
		_, g := q.Get()
		logical := facingAngle(query.CubeFacing(world, cube))
		a, seen := sys.cubeAngles[cube]
		if !seen {
			a = logical
		}
		// 一番近い回り方で論理の向きへ寄せる
		d := math.Remainder(logical-a, 2*math.Pi)
		a += d * cubeTurnRate
		if math.Abs(d) < 0.01 {
			a = logical
		}
		sys.cubeAngles[cube] = a
		alive[cube] = true
		// 描く位置は論理のマスなので、見た目と論理の向きの差だけ回す
		off := math.Remainder(a-logical, 2*math.Pi)
		x := bodyXform{cx: float64(g.X) + 0.5, cz: float64(g.Y) + 0.5, sin: math.Sin(off), cos: math.Cos(off)}
		for t := range query.BodySet(world, cube) {
			out[t] = x
		}
	}
	// 帯の南端で消えたキューブの角度を残さない
	for cube := range sys.cubeAngles {
		if !alive[cube] {
			delete(sys.cubeAngles, cube)
		}
	}
	return out
}

// movesWithBody は e が向き直りで車体と一緒に回るかを返す。置いた設備は Prop と Deployable を持つ
func movesWithBody(world w.World, e ecs.Entity) bool {
	return world.Components.Prop.Has(e) && world.Components.Deployable.Has(e)
}
