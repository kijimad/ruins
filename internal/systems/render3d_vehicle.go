package systems

import (
	"cmp"
	"math"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/render3d"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// cubeView は地上のキューブを描くための状態。車体のマスごとの回し方と、キューブごとの見た目の角度を持つ
type cubeView struct {
	// tiles は車体の各マスの回し方。フレームごとに作り直す
	tiles map[consts.Coord[consts.Tile]]bodyXform
	// deckOrder は甲板を描く順に並べたマス。フレームをまたいで確保を使い回す
	deckOrder []consts.Coord[consts.Tile]
	// angles はキューブごとの今の見た目の角度。判定の向きへ少しずつ寄せる
	angles map[ecs.Entity]float64
}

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

// update は車体の各マスの回し方を作り直す。回す中心は操縦盤のマスの中心。1フレームに1回呼ぶ
func (v *cubeView) update(world w.World) {
	if v.angles == nil {
		v.angles = map[ecs.Entity]float64{}
	}
	if v.tiles == nil {
		v.tiles = map[consts.Coord[consts.Tile]]bodyXform{}
	}
	clear(v.tiles)
	cubes := activeCubeEntities(world)
	if len(cubes) == 0 {
		clear(v.angles)
		return
	}
	out := v.tiles
	bodies := query.BodySets(world, cubes)
	for cube, body := range bodies {
		if !world.Components.GridElement.Has(cube) {
			continue
		}
		g := world.Components.GridElement.Get(cube)
		logical := facingAngle(query.CubeFacing(world, cube))
		a, seen := v.angles[cube]
		if !seen {
			a = logical
		}
		// 一番近い回り方で論理の向きへ寄せる
		d := math.Remainder(logical-a, 2*math.Pi)
		a += d * cubeTurnRate
		if math.Abs(d) < 0.01 {
			a = logical
		}
		v.angles[cube] = a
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
	for cube := range v.angles {
		if _, ok := bodies[cube]; !ok {
			delete(v.angles, cube)
		}
	}
}

// carried は、マス c の物 e が車体と一緒に回る設備なら、その回し方を返す。車体の上にいる敵や落ちている物は
// 論理のマスごと回らないので回さない
func (v *cubeView) carried(world w.World, e ecs.Entity, c consts.Coord[consts.Tile]) (bodyXform, bool) {
	xf, ok := v.tiles[c]
	if !ok || !movesWithBody(world, e) {
		return bodyXform{}, false
	}
	return xf, true
}

// markerAt は、マス c の上の印を設備と一緒に回すなら、その回し方を返す。印はマスに付くので、設備のマスの印は設備と回す
func (v *cubeView) markerAt(c consts.Coord[consts.Tile]) (bodyXform, bool) {
	xf, ok := v.tiles[c]
	if !ok || !xf.facility {
		return bodyXform{}, false
	}
	return xf, true
}

// deckTiles は甲板を描くマスを、描く順に返す。甲板は段と depth が同じなので、奥行きが並ぶと足した順が残る。
// 描く順が回ごとに変わらないよう、マスの順に並べる。確保は使い回す
func (v *cubeView) deckTiles() []consts.Coord[consts.Tile] {
	tiles := v.deckOrder[:0]
	for c := range v.tiles {
		tiles = append(tiles, c)
	}
	slices.SortFunc(tiles, func(a, b consts.Coord[consts.Tile]) int {
		if a.Y != b.Y {
			return cmp.Compare(a.Y, b.Y)
		}
		return cmp.Compare(a.X, b.X)
	})
	v.deckOrder = tiles
	return tiles
}

// at は車体のマス c の回し方を返す
func (v *cubeView) at(c consts.Coord[consts.Tile]) bodyXform {
	return v.tiles[c]
}

// drawsAsDeck は e を立て板でなく甲板として描くかを返す。置いた枠は甲板で、床に落とした枠のアイテムは立て板で描く
func (v *cubeView) drawsAsDeck(world w.World, e ecs.Entity) bool {
	return query.IsPlacedFrame(world, e)
}

// collectCubeDecks は各キューブの車体のマスに、そこに置いた枠の絵を床として敷く。上に設備と人が乗るよう敷物の段で描く
func (sys *Render3DSystem) collectCubeDecks(world w.World, quads []r3quad, projector render3d.Projector, visTint tintFunc) []r3quad {
	var ge gc.GridElement
	for _, c := range sys.cube.deckTiles() {
		xf := sys.cube.at(c)
		if !projector.TileOnScreen(c, 0) {
			continue
		}
		ge.Coord = c
		tint, ok, vis := visTint(&ge)
		if !ok {
			continue
		}
		atlas, ux, uy, uw, uh, found := sys.spriteRect(world, &xf.floor)
		if !found {
			continue
		}
		fx, fz := float64(c.X), float64(c.Y)
		corner := func(px, pz float64) render3d.Vec {
			x, z := xf.apply(px, pz)
			return render3d.At(x, 0, z)
		}
		start := len(quads)
		sys.addQuad(&quads, corner(fx, fz), corner(fx+1, fz), corner(fx+1, fz+1), corner(fx, fz+1), atlas, ux, uy, uw, uh, tint)
		quads[len(quads)-1].depth = rawschema.SpriteDepthRug.Rank()
		quads[len(quads)-1].layer = quadLayerVehicle
		if !vis {
			markRemembered(quads[start:])
		}
	}
	return quads
}

// activeCubeEntities は現ステージのキューブを集めて返す
func activeCubeEntities(world w.World) []ecs.Entity {
	var out []ecs.Entity
	q := query.ActiveFilter1[gc.Cube](world).Query()
	for q.Next() {
		out = append(out, q.Entity())
	}
	return out
}

// movesWithBody は e が車体の上に置いた設備で、向き直りで車体と一緒に回るかを返す。置いた設備は Prop と Deployable を
// 持つ。枠も同じ印を持つが、車体の床として甲板で描くので設備に数えない
func movesWithBody(world w.World, e ecs.Entity) bool {
	return world.Components.Prop.Has(e) && world.Components.Deployable.Has(e) && !world.Components.CubeFrame.Has(e)
}
