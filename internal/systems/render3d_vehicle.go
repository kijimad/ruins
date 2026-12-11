package systems

import (
	"math"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// bodyXform は車体のマスを描くための、そのキューブの回す中心と角度と、マスの性質
type bodyXform struct {
	cx, cz, sin, cos float64
	// floor はそのマスに置いた枠の絵。甲板として敷く
	floor gc.SpriteRender
	// facility は車体と一緒に回る設備が置かれたマスか
	facility bool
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

// cubeBodyXforms は車体の各マスから、そのキューブの回し方を引く表を返す。回す中心は操縦盤のマスの中心。甲板と上の物と
// 印は、1フレームに1回作るこの表だけを引く
func (sys *Render3DSystem) cubeBodyXforms(world w.World) map[consts.Coord[consts.Tile]]bodyXform {
	if sys.cubeAngles == nil {
		sys.cubeAngles = map[ecs.Entity]float64{}
	}
	out := map[consts.Coord[consts.Tile]]bodyXform{}
	bodies := query.BodySets(world, activeCubeEntities(world))
	for cube, body := range bodies {
		if !world.Components.GridElement.Has(cube) {
			continue
		}
		g := world.Components.GridElement.Get(cube)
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
		// 描く位置は論理のマスなので、見た目と論理の向きの差だけ回す
		off := math.Remainder(a-logical, 2*math.Pi)
		x := bodyXform{cx: float64(g.X) + 0.5, cz: float64(g.Y) + 0.5, sin: math.Sin(off), cos: math.Cos(off)}
		for t := range body {
			out[t] = x
		}
	}
	q := query.ActiveFilter3[gc.Deployable, gc.Prop, gc.GridElement](world).Query()
	for q.Next() {
		_, _, g := q.Get()
		if xf, ok := out[g.Coord]; ok && movesWithBody(world, q.Entity()) {
			xf.facility = true
			out[g.Coord] = xf
		}
	}
	fq := query.ActiveFilter3[gc.CubeFrame, gc.SpriteRender, gc.GridElement](world).Query()
	for fq.Next() {
		_, sr, g := fq.Get()
		if xf, ok := out[g.Coord]; ok && query.IsPlacedFrame(world, fq.Entity()) {
			xf.floor = *sr
			out[g.Coord] = xf
		}
	}
	// 帯の南端で消えたキューブの角度を残さない
	for cube := range sys.cubeAngles {
		if _, ok := bodies[cube]; !ok {
			delete(sys.cubeAngles, cube)
		}
	}
	return out
}

// movesWithBody は e が車体の上に置いた設備で、向き直りで車体と一緒に回るかを返す。置いた設備は Prop と Deployable を
// 持つ。枠も同じ印を持つが、車体の床として甲板で描くので設備に数えない
func movesWithBody(world w.World, e ecs.Entity) bool {
	return world.Components.Prop.Has(e) && world.Components.Deployable.Has(e) && !world.Components.CubeFrame.Has(e)
}
