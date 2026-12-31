package query

import (
	"cmp"
	"math"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// TileSet はマスの集まり
type TileSet map[plane.Coord[consts.Tile]]bool

// fourNeighbors は上下左右の隣への差
var fourNeighbors = []plane.Coord[consts.Tile]{{Y: -1}, {X: 1}, {Y: 1}, {X: -1}}

const (
	// BodySpawnOffset は、プレイヤーの近くに車体を置くときに探し始める、プレイヤーから東への距離
	BodySpawnOffset consts.Tile = 4
	// BodySpawnReach は、プレイヤーの近くに車体を置くときに探す輪の数
	BodySpawnReach consts.Tile = 20
)

// IsPlacedFrame は e が車体に置いた枠かを返す。置いた枠は Prop になり、床に落とした枠のアイテムは Item のままになる
func IsPlacedFrame(world w.World, e ecs.Entity) bool {
	return world.Components.VehicleFrame.Has(e) && world.Components.Prop.Has(e) && world.Components.LocationOnField.Has(e)
}

// BodySets は vehicles の車体のマスの集まりを、乗り物ごとに返す。枠を集めるのは1回で済ませる
func BodySets(world w.World, vehicles []ecs.Entity) map[ecs.Entity]TileSet {
	frames := frameTiles(world)
	out := make(map[ecs.Entity]TileSet, len(vehicles))
	for _, vehicle := range vehicles {
		if !world.Components.GridElement.Has(vehicle) {
			out[vehicle] = TileSet{}
			continue
		}
		out[vehicle] = connectedFrom(frames, world.Components.GridElement.Get(vehicle).Coord)
	}
	return out
}

// frameTiles は現ステージの置いた枠のマスを集めて返す。置いた枠は Prop になる。枠のアイテムを床に落としただけの物は
// Item のままで、車体にしない。置いた枠はどれかの乗り物につながる。行の body の検査、生成、南端の行で車体ごと消すことで
// これを守る。つながらない枠が残ると、隣へ来た車体に取り込まれる
func frameTiles(world w.World) TileSet {
	out := TileSet{}
	q := ActiveFilter4[gc.VehicleFrame, gc.Prop, gc.LocationOnField, gc.GridElement](world).Query()
	for q.Next() {
		_, _, _, g := q.Get()
		out[g.Coord] = true
	}
	return out
}

// connectedFrom は frames のうち、start から上下左右でつながるマスを返す
func connectedFrom(frames TileSet, start plane.Coord[consts.Tile]) TileSet {
	out := TileSet{}
	if !frames[start] {
		return out
	}
	stack := []plane.Coord[consts.Tile]{start}
	out[start] = true
	for len(stack) > 0 {
		c := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, d := range fourNeighbors {
			n := c.Add(d)
			if !frames[n] || out[n] {
				continue
			}
			out[n] = true
			stack = append(stack, n)
		}
	}
	return out
}

// BodySet は vehicle の車体のマスの集まりを返す。乗り物の位置のマスから上下左右でつながる枠のマスが車体になる
func BodySet(world w.World, vehicle ecs.Entity) TileSet {
	if !world.Components.GridElement.Has(vehicle) {
		return TileSet{}
	}
	return connectedFrom(frameTiles(world), world.Components.GridElement.Get(vehicle).Coord)
}

// BodyTiles は vehicle の車体のマスを返す
func BodyTiles(world w.World, vehicle ecs.Entity) []plane.Coord[consts.Tile] {
	set := BodySet(world, vehicle)
	out := make([]plane.Coord[consts.Tile], 0, len(set))
	for c := range set {
		out = append(out, c)
	}
	return out
}

// BodyShape は vehicle の車体の形を、乗り物の位置からの相対位置で返す
func BodyShape(world w.World, vehicle ecs.Entity) []plane.Coord[consts.Tile] {
	tiles := BodyTiles(world, vehicle)
	at := world.Components.GridElement.Get(vehicle).Coord
	for i := range tiles {
		tiles[i] = tiles[i].Sub(at)
	}
	return tiles
}

// BodyBounds は vehicle の車体を囲む長方形の左上と右下のマスを返す
func BodyBounds(world w.World, vehicle ecs.Entity) (lo, hi plane.Coord[consts.Tile]) {
	tiles := BodyTiles(world, vehicle)
	if len(tiles) == 0 {
		at := world.Components.GridElement.Get(vehicle).Coord
		return at, at
	}
	lo, hi = tiles[0], tiles[0]
	for _, t := range tiles[1:] {
		lo.X, lo.Y = min(lo.X, t.X), min(lo.Y, t.Y)
		hi.X, hi.Y = max(hi.X, t.X), max(hi.Y, t.Y)
	}
	return lo, hi
}

// InVehicleBody は coord が vehicle の車体のマスかを返す
func InVehicleBody(world w.World, vehicle ecs.Entity, coord plane.Coord[consts.Tile]) bool {
	return BodySet(world, vehicle)[coord]
}

// BodyFacilities は vehicle の車体のマスにある設備と枠を返す。位置を持たなければ空を返す
func BodyFacilities(world w.World, vehicle ecs.Entity) []ecs.Entity {
	set := BodySet(world, vehicle)
	var out []ecs.Entity
	// 置いた設備は Prop になる。設備のアイテムを床に落としただけの物は Item のままで、車体と一緒に運ばない
	q := ActiveFilter4[gc.Deployable, gc.Prop, gc.LocationOnField, gc.GridElement](world).Query()
	for q.Next() {
		_, _, _, g := q.Get()
		if set[g.Coord] {
			out = append(out, q.Entity())
		}
	}
	return out
}

// BodyFrames は vehicle の車体の枠を、マスの上から下、左から右の順で返す
func BodyFrames(world w.World, vehicle ecs.Entity) []ecs.Entity {
	var out []ecs.Entity
	for _, e := range BodyFacilities(world, vehicle) {
		if world.Components.VehicleFrame.Has(e) {
			out = append(out, e)
		}
	}
	SortByCoord(world, out)
	return out
}

// SortByCoord は位置を持つ実体 es を、マスの上から下、左から右の順に並べ替える。乱数を引く順を決めるのに使う
func SortByCoord(world w.World, es []ecs.Entity) {
	slices.SortFunc(es, func(a, b ecs.Entity) int {
		ca, cb := world.Components.GridElement.Get(a).Coord, world.Components.GridElement.Get(b).Coord
		if ca.Y != cb.Y {
			return cmp.Compare(ca.Y, cb.Y)
		}
		return cmp.Compare(ca.X, cb.X)
	})
}

// FrameAt は vehicle の車体の coord のマスの枠を返す。無ければ ok は偽
func FrameAt(world w.World, vehicle ecs.Entity, coord plane.Coord[consts.Tile]) (ecs.Entity, bool) {
	for _, f := range BodyFrames(world, vehicle) {
		if world.Components.GridElement.Get(f).Coord == coord {
			return f, true
		}
	}
	return gc.InvalidEntity, false
}

// FrameBroken は枠 frame の耐久が尽きているかを返す。耐久を持たない枠は壊れない。
// 枠は耐久が0でも残るので、部品の耐久を減らすときは0で物を消す gameaction.ConsumeCharge を通さない
func FrameBroken(world w.World, frame ecs.Entity) bool {
	return world.Components.Charge.Has(frame) && world.Components.Charge.Get(frame).Current <= 0
}

// Drivable は vehicle が壊れた部品を持たず、運転できる乗り物かを返す。壊れた部品を持つ乗り物は世界に置かれた残骸と
// 見分けられないので、地図の印と乗り物の欄と置き去りの知らせは、運転できる乗り物だけを扱う
func Drivable(world w.World, vehicle ecs.Entity) bool {
	return len(BrokenFrames(world, vehicle)) == 0
}

// BrokenFrames は vehicle の車体の枠のうち、耐久の尽きたものを BodyFrames の順で返す。1つでもあれば運転できない
func BrokenFrames(world w.World, vehicle ecs.Entity) []ecs.Entity {
	var out []ecs.Entity
	for _, f := range BodyFrames(world, vehicle) {
		if FrameBroken(world, f) {
			out = append(out, f)
		}
	}
	return out
}

// otherBodies は self 以外の乗り物の車体のマスと、その上下左右の隣のマスを合わせて返す。車体は位置から導くので、
// 2つの車体が隣り合うと枠がつながって1つの車体になってしまう。隣も含めて避ければ、車体どうしは上下左右では必ず1マス離れる
func otherBodies(world w.World, self ecs.Entity) TileSet {
	return otherBodiesIn(world, frameTiles(world), self)
}

// otherBodiesIn は otherBodies を、先に集めた枠のマス frames から求める
func otherBodiesIn(world w.World, frames TileSet, self ecs.Entity) TileSet {
	out := TileSet{}
	q := ActiveFilter2[gc.Vehicle, gc.GridElement](world).Query()
	for q.Next() {
		if q.Entity() == self {
			continue
		}
		_, g := q.Get()
		for c := range connectedFrom(frames, g.Coord) {
			out[c] = true
			for _, d := range fourNeighbors {
				out[c.Add(d)] = true
			}
		}
	}
	return out
}

// BodySpaceFree は、マス tiles の車体を dir へ1歩動かせるかを返す。dir がゼロなら tiles に置けるかになる。
// 車体の各マスに、キャラクターの1歩と同じ判定 CanMoveTo を当てる。プレイヤーは車体の上に立てて、運転すれば車体と一緒に
// 動くので、塞ぐ物として見ない。self 以外の乗り物の車体に入るなら偽にする。車体の設備は通れる置物なので、移動の法則
// だけでは車体どうしが重なり、走り出した乗り物が他の乗り物の設備を持っていってしまう
func BodySpaceFree(world w.World, self ecs.Entity, tiles []plane.Coord[consts.Tile], dir plane.Coord[consts.Tile]) bool {
	return bodySpaceFreeWith(world, otherBodies(world, self), tiles, dir)
}

// bodySpaceFreeWith は BodySpaceFree の判定を、先に集めた他の車体 others で行う。候補を何度も試すときに、他の車体を
// 候補ごとに集め直さない
func bodySpaceFreeWith(world w.World, others TileSet, tiles []plane.Coord[consts.Tile], dir plane.Coord[consts.Tile]) bool {
	player, _ := GetPlayerEntity(world)
	for _, from := range tiles {
		to := from.Add(dir)
		if !CanMoveTo(world, to, from, player) || others[to] {
			return false
		}
	}
	return true
}

// FindBodySpace は near から外側の輪へ順に、形 shape の車体を置ける乗り物の位置を探す。shape は乗り物の位置からの
// 相対位置。置ける場所は BodySpaceFree が通り、車体のマスに置物も落ちている物も無い場所とする。self は置き直す乗り物か、
// 乗り物に置き換わる置物で、それ自身と、乗り物ならその設備と枠を物として数えず、重なりの判定からも外す。新しく置くなら
// gc.InvalidEntity を渡す。maxDist の輪まで探して無ければ ok=false
func FindBodySpace(world w.World, self ecs.Entity, near plane.Coord[consts.Tile], shape []plane.Coord[consts.Tile], maxDist consts.Tile) (plane.Coord[consts.Tile], bool) {
	return FindBodySpaceWithin(world, self, near, shape, maxDist, nil)
}

// FindBodySpaceWithin は FindBodySpace と同じく探し、車体のマスがすべて within に入る位置だけを返す。within が nil なら絞らない。
// 生成の途中で置く車体を、あとから別の物が置かれない区画の中に収めるのに使う
func FindBodySpaceWithin(world w.World, self ecs.Entity, near plane.Coord[consts.Tile], shape []plane.Coord[consts.Tile], maxDist consts.Tile, within TileSet) (plane.Coord[consts.Tile], bool) {
	own := map[ecs.Entity]bool{self: true}
	if world.ECS.Alive(self) {
		for _, f := range BodyFacilities(world, self) {
			own[f] = true
		}
	}
	occupied := TileSet{}
	q := ActiveFilter2[gc.LocationOnField, gc.GridElement](world).Query()
	for q.Next() {
		e := q.Entity()
		if own[e] || !isFieldObject(world, e) {
			continue
		}
		occupied[world.Components.GridElement.Get(e).Coord] = true
	}
	others := otherBodies(world, self)
	tiles := make([]plane.Coord[consts.Tile], len(shape))
	for d := consts.Tile(0); d <= maxDist; d++ {
		for dy := -d; dy <= d; dy++ {
			for dx := -d; dx <= d; dx++ {
				if d > 0 && dx > -d && dx < d && dy > -d && dy < d {
					continue
				}
				at := near.Add(plane.Coord[consts.Tile]{X: dx, Y: dy})
				empty := true
				for i, o := range shape {
					tiles[i] = at.Add(o)
					if occupied[tiles[i]] || (within != nil && !within[tiles[i]]) {
						empty = false
					}
				}
				if empty && bodySpaceFreeWith(world, others, tiles, plane.Coord[consts.Tile]{}) {
					return at, true
				}
			}
		}
	}
	return plane.Coord[consts.Tile]{}, false
}

// isFieldObject は e が置物か落ちている物かを返す。車体を新しく置くマスや枠を足すマスに、これがあってはならない。
// 走るときと違い、新しく置くときに物と重ねると、設備や枠と物が同じマスに重なる
func isFieldObject(world w.World, e ecs.Entity) bool {
	return world.Components.Prop.Has(e) || world.Components.Item.Has(e)
}

// turnSweepMinSteps は向き直りで回る途中のマスを集める刻みの最小の数
const turnSweepMinSteps = 6

// TurnSweep は vehicle を DrivePivot の周りに向き to へ回すときに、車体が通るマスを返す。回り終えたマスと、途中の刻みごとに
// 車体の各マスの中心が入るマスを集める。中心だけを見る近似で、絵の角は少しはみ出しうる。刻みは、一番遠いマスの中心が
// 1刻みで1マスを越えて動かない数にし、長い車体でも通るマスを飛ばさない
func TurnSweep(world w.World, vehicle ecs.Entity, to plane.Coord[consts.Tile]) []plane.Coord[consts.Tile] {
	pivot := DrivePivot(world, vehicle)
	from := VehicleFacing(world, vehicle)
	tiles := BodyTiles(world, vehicle)
	turn := math.Remainder(math.Atan2(float64(to.X), -float64(to.Y))-math.Atan2(float64(from.X), -float64(from.Y)), 2*math.Pi)
	var reach float64
	for _, t := range tiles {
		reach = max(reach, math.Hypot(float64(t.X-pivot.X), float64(t.Y-pivot.Y)))
	}
	steps := max(turnSweepMinSteps, int(math.Ceil(math.Abs(turn)*reach)))
	seen := TileSet{}
	var out []plane.Coord[consts.Tile]
	add := func(c plane.Coord[consts.Tile]) {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	for _, t := range tiles {
		dx, dy := float64(t.X-pivot.X), float64(t.Y-pivot.Y)
		for i := 1; i < steps; i++ {
			a := turn * float64(i) / float64(steps)
			sin, cos := math.Sin(a), math.Cos(a)
			add(plane.Coord[consts.Tile]{
				X: pivot.X + consts.Tile(math.Floor(dx*cos-dy*sin+0.5)),
				Y: pivot.Y + consts.Tile(math.Floor(dx*sin+dy*cos+0.5)),
			})
		}
		add(RotateAround(t, pivot, from, to))
	}
	return out
}

// IsInstalledFacility は facility が車体に装着した設備かを返す
func IsInstalledFacility(world w.World, facility ecs.Entity) bool {
	if !world.Components.Prop.Has(facility) {
		return false
	}
	_, ok := FacilityVehicle(world, facility)
	return ok
}

// FacilityVehicle は設備や枠 facility を載せた乗り物を返す。車体のマスに設備のマスが入る乗り物で、車体どうしは重ならない
// ので1台に決まる。無ければ ok=false
func FacilityVehicle(world w.World, facility ecs.Entity) (ecs.Entity, bool) {
	if !world.Components.GridElement.Has(facility) {
		return gc.InvalidEntity, false
	}
	coord := world.Components.GridElement.Get(facility).Coord
	frames := frameTiles(world)
	q := ActiveFilter2[gc.Vehicle, gc.GridElement](world).Query()
	defer q.Close()
	for q.Next() {
		_, g := q.Get()
		if connectedFrom(frames, g.Coord)[coord] {
			return q.Entity(), true
		}
	}
	return gc.InvalidEntity, false
}

// BodyView は1つの車体のまわりを1回の走査で集めた写し。設備画面のようにマスごとに何度も判定するときに、
// 判定ごとに全ての物を走査し直さない。世界を変えたら作り直す
type BodyView struct {
	vehicle ecs.Entity
	body    TileSet
	others  TileSet
	frames  TileSet
	objects TileSet
	// facilities は車体と一緒に動く設備のマス。枠は含めない
	facilities map[plane.Coord[consts.Tile]]ecs.Entity
}

// NewBodyView は vehicle の車体のまわりの写しを作る
func NewBodyView(world w.World, vehicle ecs.Entity) BodyView {
	v := BodyView{vehicle: vehicle, frames: TileSet{}, objects: TileSet{}, facilities: map[plane.Coord[consts.Tile]]ecs.Entity{}}
	q := ActiveFilter2[gc.LocationOnField, gc.GridElement](world).Query()
	for q.Next() {
		e := q.Entity()
		_, g := q.Get()
		switch {
		case IsPlacedFrame(world, e):
			v.frames[g.Coord] = true
		case isFieldObject(world, e):
			v.objects[g.Coord] = true
			if world.Components.Deployable.Has(e) && world.Components.Prop.Has(e) {
				v.facilities[g.Coord] = e
			}
		}
	}
	if world.Components.GridElement.Has(vehicle) {
		v.body = connectedFrom(v.frames, world.Components.GridElement.Get(vehicle).Coord)
	} else {
		v.body = TileSet{}
	}
	v.others = otherBodiesIn(world, v.frames, vehicle)
	return v
}

// InBody は coord が車体のマスかを返す
func (v BodyView) InBody(coord plane.Coord[consts.Tile]) bool {
	return v.body[coord]
}

// FacilityAt は車体の coord に置いた設備を返す。枠は設備として返さない
func (v BodyView) FacilityAt(coord plane.Coord[consts.Tile]) (ecs.Entity, bool) {
	if !v.body[coord] {
		return gc.InvalidEntity, false
	}
	e, ok := v.facilities[coord]
	return e, ok
}

// CellFree は車体の coord が設備を置ける空きかを返す。車体の外のマスと、壁、キャラ、置物、アイテムが1つでもあるマスは
// 偽。置いた枠は車体の床なので物として見ない。メニューを開いたプレイヤーのマスは障害物として見ない
func (v BodyView) CellFree(world w.World, coord plane.Coord[consts.Tile]) bool {
	if !v.body[coord] || v.objects[coord] {
		return false
	}
	// 空間索引が未構築なら nil。その間は空きなし扱いで装着を拒否し、安全側に倒す
	si := GetSpatialIndex(world)
	if si == nil || si.IsBlocked(coord) {
		return false
	}
	// 取得失敗時は InvalidEntity になるが実キャラと一致しないので、誰も除外しないだけで安全側に倒れる
	player, _ := GetPlayerEntity(world)
	if e, ok := si.CharacterAt(coord); ok && e != player {
		return false
	}
	return true
}

// VehicleBodyOverlapsRect は、左上 (ox, oy)、幅 width、高さ height の矩形が、どれかの乗り物の車体と重なるかを返す
func VehicleBodyOverlapsRect(world w.World, ox, oy, width, height consts.Tile) bool {
	frames := frameTiles(world)
	bodies := TileSet{}
	q := ActiveFilter2[gc.Vehicle, gc.GridElement](world).Query()
	for q.Next() {
		_, g := q.Get()
		for c := range connectedFrom(frames, g.Coord) {
			bodies[c] = true
		}
	}
	for c := range bodies {
		if c.X >= ox && c.X < ox+width && c.Y >= oy && c.Y < oy+height {
			return true
		}
	}
	return false
}
