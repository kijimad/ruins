package systems

import (
	"cmp"
	"image"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// vehicleView は地上の乗り物を描くための状態。車体のマスごとの回し方と、乗り物ごとの見た目の角度を持つ
type vehicleView struct {
	// tiles は車体の各マスの回し方。フレームごとに作り直す
	tiles map[plane.Coord[consts.Tile]]bodyXform
	// deckOrder は甲板を描く順に並べたマス。フレームをまたいで確保を使い回す
	deckOrder []plane.Coord[consts.Tile]
	// angles は乗り物ごとの今の見た目の角度。判定の向きへ少しずつ寄せる
	angles map[ecs.Entity]float64
}

// bodyXform は車体のマスを描くための、その乗り物の回し方と、マスの性質
type bodyXform struct {
	// cx は回す中心のタイル座標の x。query.DrivePivot のマスの中心
	cx float64
	// cz は回す中心のタイル座標の y
	cz float64
	// sin は見た目の角度の正弦
	sin float64
	// cos は見た目の角度の余弦
	cos float64
	// facing は判定の前の向きの、北を0とする時計回りの角度。枠の絵は北を前に描くので、この角度だけ回して敷く
	facing float64
	// floor はそのマスに置いた枠の絵。甲板として敷く。部品が欠けていれば、そのマスに付く部品の絵
	floor gc.SpriteRender
	// missing はそのマスの部品が欠けているか。欠けた部品の絵を薄く敷き、見えない車体を残さない
	missing bool
	// facility は車体と一緒に回る設備が置かれたマスか
	facility bool
}

// apply は点 (px, pz) を車体の中心の周りに回す
func (x bodyXform) apply(px, pz float64) (rx, rz float64) {
	dx, dz := px-x.cx, pz-x.cz
	return x.cx + dx*x.cos - dz*x.sin, x.cz + dx*x.sin + dz*x.cos
}

// geoM はタイル座標の点を車体の中心の周りに回す変換を返す。apply と同じ回し方を絵に掛ける
func (x bodyXform) geoM() ebiten.GeoM {
	var g ebiten.GeoM
	g.Translate(-x.cx, -x.cz)
	g.Rotate(math.Atan2(x.sin, x.cos))
	g.Translate(x.cx, x.cz)
	return g
}

// floorGeoM は、マス c に src の枠の絵を敷く変換を返す。絵をマスの中心の周りに前の向きへ回してから、geoM と同じに車体ごと回す
func (x bodyXform) floorGeoM(src image.Rectangle, c plane.Coord[consts.Tile]) ebiten.GeoM {
	g := fitTile(src, c)
	mx, mz := float64(c.X)+0.5, float64(c.Y)+0.5
	g.Translate(-mx, -mz)
	g.Rotate(x.facing)
	g.Translate(mx, mz)
	g.Concat(x.geoM())
	return g
}

// vehicleTurnRate は1フレームで目標の角度へ寄せる割合
const vehicleTurnRate = 0.2

// facingAngle は前の向きを、北を0とする時計回りの角度にする
func facingAngle(f plane.Coord[consts.Tile]) float64 {
	return math.Atan2(float64(f.X), -float64(f.Y))
}

// update は車体の各マスの回し方を作り直す。回す中心は query.DrivePivot のマスの中心。1フレームに1回呼ぶ
func (v *vehicleView) update(world w.World) {
	if v.angles == nil {
		v.angles = map[ecs.Entity]float64{}
	}
	if v.tiles == nil {
		v.tiles = map[plane.Coord[consts.Tile]]bodyXform{}
	}
	clear(v.tiles)
	vehicles := query.VehiclesOnStage(world)
	if len(vehicles) == 0 {
		clear(v.angles)
		return
	}
	out := v.tiles
	bodies := query.BodySets(world, vehicles)
	for vehicle, body := range bodies {
		pivot := query.DrivePivot(world, vehicle)
		logical := facingAngle(query.VehicleFacing(world, vehicle))
		a, seen := v.angles[vehicle]
		if !seen {
			a = logical
		}
		// 一番近い回り方で論理の向きへ寄せる
		d := math.Remainder(logical-a, 2*math.Pi)
		a += d * vehicleTurnRate
		if math.Abs(d) < 0.01 {
			a = logical
		}
		v.angles[vehicle] = a
		// 描く位置は論理のマスなので、見た目と論理の向きの差だけ、向き直りと同じ軸の周りに回す
		off := math.Remainder(a-logical, 2*math.Pi)
		x := bodyXform{cx: float64(pivot.X) + 0.5, cz: float64(pivot.Y) + 0.5, sin: math.Sin(off), cos: math.Cos(off), facing: logical}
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
	fq := query.ActiveFilter3[gc.VehicleFrame, gc.SpriteRender, gc.GridElement](world).Query()
	for fq.Next() {
		_, sr, g := fq.Get()
		if xf, ok := out[g.Coord]; ok && query.IsPlacedFrame(world, fq.Entity()) {
			xf.floor = *sr
			out[g.Coord] = xf
		}
	}
	for vehicle := range bodies {
		for _, slot := range query.MissingSlots(world, vehicle) {
			item, err := raw.FindItem(world.Resources.RawMaster, slot.Frame)
			if err != nil {
				continue
			}
			xf := out[slot.Coord]
			xf.floor = gc.SpriteRender{SpriteSheetName: item.SpriteSheetName, SpriteKey: item.SpriteKey}
			xf.missing = true
			out[slot.Coord] = xf
		}
	}
	// 帯の南端で消えた乗り物の角度を残さない
	for vehicle := range v.angles {
		if _, ok := bodies[vehicle]; !ok {
			delete(v.angles, vehicle)
		}
	}
}

// carried は、マス c の物 e が車体と一緒に回る設備なら、その回し方を返す。車体の上にいる敵や落ちている物は
// 論理のマスごと回らないので回さない
func (v *vehicleView) carried(world w.World, e ecs.Entity, c plane.Coord[consts.Tile]) (bodyXform, bool) {
	xf, ok := v.tiles[c]
	if !ok || !movesWithBody(world, e) {
		return bodyXform{}, false
	}
	return xf, true
}

// markerAt は、マス c の上の印を設備と一緒に回すなら、その回し方を返す。印はマスに付くので、設備のマスの印は設備と回す
func (v *vehicleView) markerAt(c plane.Coord[consts.Tile]) (bodyXform, bool) {
	xf, ok := v.tiles[c]
	if !ok || !xf.facility {
		return bodyXform{}, false
	}
	return xf, true
}

// deckTiles は甲板を描くマスを、描く順に返す。甲板は段と depth が同じなので、奥行きが並ぶと足した順が残る。
// 描く順が回ごとに変わらないよう、マスの順に並べる。確保は使い回す
func (v *vehicleView) deckTiles() []plane.Coord[consts.Tile] {
	tiles := v.deckOrder[:0]
	for c := range v.tiles {
		tiles = append(tiles, c)
	}
	slices.SortFunc(tiles, func(a, b plane.Coord[consts.Tile]) int {
		if a.Y != b.Y {
			return cmp.Compare(a.Y, b.Y)
		}
		return cmp.Compare(a.X, b.X)
	})
	v.deckOrder = tiles
	return tiles
}

// at は車体のマス c の回し方を返す
func (v *vehicleView) at(c plane.Coord[consts.Tile]) bodyXform {
	return v.tiles[c]
}

// drawsAsDeck は e を甲板として描くかを返す。置いた枠は甲板で、床に落とした枠のアイテムは物として描く
func (v *vehicleView) drawsAsDeck(world w.World, e ecs.Entity) bool {
	return query.IsPlacedFrame(world, e)
}

// movesWithBody は e が車体の上に置いた設備で、向き直りで車体と一緒に回るかを返す。置いた設備は Prop と Deployable を
// 持つ。枠も同じ印を持つが、車体の床として甲板で描くので設備に数えない
func movesWithBody(world w.World, e ecs.Entity) bool {
	return world.Components.Prop.Has(e) && world.Components.Deployable.Has(e) && !world.Components.VehicleFrame.Has(e)
}
