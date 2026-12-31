package query

import (
	"cmp"
	"math"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// TileSet はマスの集まり
type TileSet map[plane.Coord[consts.Tile]]bool

const (
	// BodySpawnOffset は、プレイヤーの近くに車体を置くときに探し始める、プレイヤーから東への距離
	BodySpawnOffset consts.Tile = 4
	// BodySpawnReach は、プレイヤーの近くに車体を置くときに探す輪の数
	BodySpawnReach consts.Tile = 20
)

// IsPlacedPart は e が車体に付けた部品かを返す。付けた部品は Prop になり、床に落とした部品のアイテムは Item のままになる
func IsPlacedPart(world w.World, e ecs.Entity) bool {
	return world.Components.Deployable.Has(e) && world.Components.Prop.Has(e) && world.Components.LocationOnField.Has(e)
}

// BodySets は vehicles の車体のマスの集まりを、乗り物ごとに返す
func BodySets(world w.World, vehicles []ecs.Entity) map[ecs.Entity]TileSet {
	out := make(map[ecs.Entity]TileSet, len(vehicles))
	for _, vehicle := range vehicles {
		out[vehicle] = BodySet(world, vehicle)
	}
	return out
}

// BodySet は vehicle の車体のマスの集まりを、乗り物の行の形を前の向きへ回して位置へずらして返す。車体のマスにはいつも
// フレームがあり、部品はその上に付く。部品の有無によらないので、部品を外しても車体は変わらない。位置か行を持たなければ空を返す
func BodySet(world w.World, vehicle ecs.Entity) TileSet {
	out := TileSet{}
	if !world.Components.GridElement.Has(vehicle) || !world.Components.VehicleSource.Has(vehicle) {
		return out
	}
	row, err := raw.GetVehicle(world.Resources.RawMaster, world.Components.VehicleSource.Get(vehicle).ID)
	if err != nil {
		return out
	}
	at := world.Components.GridElement.Get(vehicle).Coord
	facing := VehicleFacing(world, vehicle)
	for _, t := range row.Body {
		c := at.Add(plane.Coord[consts.Tile]{X: consts.Tile(t.Dx), Y: consts.Tile(t.Dy)})
		out[RotateAround(c, at, north, facing)] = true
	}
	return out
}

// north は行の形が前にしている向き
var north = plane.Coord[consts.Tile]{Y: -1}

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

// BodyFacilities は vehicle の車体のマスに付いた部品を返す。車輪も座席も収納も部品で、どれも車体と一緒に動く。位置を持たなければ空を返す
func BodyFacilities(world w.World, vehicle ecs.Entity) []ecs.Entity {
	set := BodySet(world, vehicle)
	var out []ecs.Entity
	// 付けた部品は Prop になる。部品のアイテムを床に落としただけの物は Item のままで、車体と一緒に運ばない
	q := ActiveFilter4[gc.Deployable, gc.Prop, gc.LocationOnField, gc.GridElement](world).Query()
	for q.Next() {
		_, _, _, g := q.Get()
		if set[g.Coord] {
			out = append(out, q.Entity())
		}
	}
	return out
}

// SortParts は部品 es を、マスの上から下、左から右、付く場所の下から上の順に並べ替える。乱数を引く順を決めるのに使う
func SortParts(world w.World, es []ecs.Entity) {
	slices.SortFunc(es, func(a, b ecs.Entity) int {
		ca, cb := world.Components.GridElement.Get(a).Coord, world.Components.GridElement.Get(b).Coord
		return cmp.Or(cmp.Compare(ca.Y, cb.Y), cmp.Compare(ca.X, cb.X),
			cmp.Compare(locationRank(world.Components.Deployable.Get(a).Location), locationRank(world.Components.Deployable.Get(b).Location)))
	})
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

// PartsAt は vehicle の車体の coord のマスに付いた部品を、付く場所の順に返す
func PartsAt(world w.World, vehicle ecs.Entity, coord plane.Coord[consts.Tile]) []ecs.Entity {
	var out []ecs.Entity
	if !InVehicleBody(world, vehicle, coord) {
		return out
	}
	for _, e := range GetEntitiesAt(world, coord.X, coord.Y) {
		if IsPlacedPart(world, e) {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b ecs.Entity) int {
		return cmp.Compare(locationRank(world.Components.Deployable.Get(a).Location), locationRank(world.Components.Deployable.Get(b).Location))
	})
	return out
}

// locationRank は付く場所を下から上へ重ねる順。下の車輪の上に動力のペダル、その上に真ん中の座席や収納を描く。
// 上から見ると座席はクランクの上にある
func locationRank(l rawschema.PartLocation) int {
	switch l {
	case rawschema.PartLocationUnder:
		return 0
	case rawschema.PartLocationEngine:
		return 1
	case rawschema.PartLocationCenter:
		return 2
	}
	return 3
}

// LocationRank は付く場所 l を重ねる順を返す。小さいほど下に描く
func LocationRank(l rawschema.PartLocation) int {
	return locationRank(l)
}

// PartAtLocation は vehicle の車体の coord のマスで、付く場所 location に付いた部品を返す。無ければ ok は偽
func PartAtLocation(world w.World, vehicle ecs.Entity, coord plane.Coord[consts.Tile], location rawschema.PartLocation) (ecs.Entity, bool) {
	for _, e := range PartsAt(world, vehicle, coord) {
		if world.Components.Deployable.Get(e).Location == location {
			return e, true
		}
	}
	return gc.InvalidEntity, false
}

// Shortfall は運転に要る働き1つと、付いた部品が持つ数
type Shortfall struct {
	Role rawschema.PartRoleId
	Have int
	Need int
}

// DriveShortfall は vehicle の行の drive のうち、付いた部品の働きで足りないものを行の順に返す。空なら運転できる。
// 耐久の尽きた部品は消えるので、壊れた部品は働きの欠けとして表れる
func DriveShortfall(world w.World, vehicle ecs.Entity) []Shortfall {
	if !world.Components.VehicleSource.Has(vehicle) {
		return nil
	}
	row, err := raw.GetVehicle(world.Resources.RawMaster, world.Components.VehicleSource.Get(vehicle).ID)
	if err != nil {
		return nil
	}
	have := map[rawschema.PartRoleId]int{}
	for _, e := range BodyFacilities(world, vehicle) {
		for _, r := range world.Components.Deployable.Get(e).Provides {
			have[r]++
		}
	}
	var out []Shortfall
	for _, d := range raw.PtrSlice(row.Drive) {
		if have[d.Role] < d.Count {
			out = append(out, Shortfall{Role: d.Role, Have: have[d.Role], Need: d.Count})
		}
	}
	return out
}

// Drivable は vehicle の付いた部品が行の drive を満たし、運転できる乗り物かを返す。部品の欠けた乗り物は世界に置かれた残骸と
// 見分けられないので、地図の印と乗り物の欄と置き去りの知らせは、運転できる乗り物だけを扱う
func Drivable(world w.World, vehicle ecs.Entity) bool {
	return len(DriveShortfall(world, vehicle)) == 0
}

// otherBodies は self 以外の乗り物の車体のマスを合わせて返す
func otherBodies(world w.World, self ecs.Entity) TileSet {
	out := TileSet{}
	for _, v := range VehiclesOnStage(world) {
		if v == self {
			continue
		}
		for c := range BodySet(world, v) {
			out[c] = true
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
// 乗り物に置き換わる置物で、それ自身と、乗り物ならその部品を物として数えず、重なりの判定からも外す。新しく置くなら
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

// isFieldObject は e が置物か落ちている物かを返す。車体を新しく置くマスや部品を付けるマスに、これがあってはならない。
// 走るときと違い、新しく置くときに物と重ねると、部品と物が同じマスに重なる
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

// FacilityVehicle は部品 facility を付けた乗り物を返す。車体のマスに設備のマスが入る乗り物で、車体どうしは重ならない
// ので1台に決まる。無ければ ok=false
func FacilityVehicle(world w.World, facility ecs.Entity) (ecs.Entity, bool) {
	if !world.Components.GridElement.Has(facility) {
		return gc.InvalidEntity, false
	}
	coord := world.Components.GridElement.Get(facility).Coord
	for _, v := range VehiclesOnStage(world) {
		if InVehicleBody(world, v, coord) {
			return v, true
		}
	}
	return gc.InvalidEntity, false
}

// BodyView は1つの車体のまわりを1回の走査で集めた写し。設備画面のようにマスごとに何度も判定するときに、
// BodyView は1つの車体のまわりを1回の走査で集めた写し。設備画面のようにマスごとに何度も判定するときに、
// 判定ごとに全ての物を走査し直さない。世界を変えたら作り直す
type BodyView struct {
	vehicle ecs.Entity
	body    TileSet
	// parts は車体のマスに付いた部品を、マスと付く場所で引く
	parts map[plane.Coord[consts.Tile]]map[rawschema.PartLocation]ecs.Entity
	// objects は部品でない置物と落ちた物のマス
	objects TileSet
}

// NewBodyView は vehicle の車体のまわりの写しを作る
func NewBodyView(world w.World, vehicle ecs.Entity) BodyView {
	v := BodyView{vehicle: vehicle, body: BodySet(world, vehicle), objects: TileSet{}, parts: map[plane.Coord[consts.Tile]]map[rawschema.PartLocation]ecs.Entity{}}
	q := ActiveFilter2[gc.LocationOnField, gc.GridElement](world).Query()
	for q.Next() {
		e := q.Entity()
		_, g := q.Get()
		switch {
		case IsPlacedPart(world, e):
			if v.parts[g.Coord] == nil {
				v.parts[g.Coord] = map[rawschema.PartLocation]ecs.Entity{}
			}
			v.parts[g.Coord][world.Components.Deployable.Get(e).Location] = e
		case isFieldObject(world, e):
			v.objects[g.Coord] = true
		}
	}
	return v
}

// InBody は coord が車体のマスかを返す
func (v BodyView) InBody(coord plane.Coord[consts.Tile]) bool {
	return v.body[coord]
}

// HasParts は車体の coord のマスに部品が1つでも付いているかを返す
func (v BodyView) HasParts(coord plane.Coord[consts.Tile]) bool {
	return v.body[coord] && len(v.parts[coord]) > 0
}

// TopPart は車体の coord のマスに付いた部品のうち、一番上に重なる物を返す
func (v BodyView) TopPart(coord plane.Coord[consts.Tile]) (ecs.Entity, bool) {
	best, rank := gc.InvalidEntity, -1
	if !v.body[coord] {
		return best, false
	}
	for l, e := range v.parts[coord] {
		if r := locationRank(l); r > rank {
			best, rank = e, r
		}
	}
	return best, best != gc.InvalidEntity
}

// LocationFree は車体の coord のマスの付く場所 location に部品を付けられるかを返す。車体の外のマスと、その場所に部品の
// 付いたマスと、部品でない置物か落ちた物か壁かほかのキャラがいるマスは偽。メニューを開いたプレイヤーのマスは障害物として見ない
func (v BodyView) LocationFree(world w.World, coord plane.Coord[consts.Tile], location rawschema.PartLocation) bool {
	if !v.body[coord] || v.objects[coord] {
		return false
	}
	if _, taken := v.parts[coord][location]; taken {
		return false
	}
	// 空間索引が未構築なら nil。その間は空きなし扱いで付けるのを拒否し、安全側に倒す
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

// Obstructed は車体の coord のマスに、部品でない置物か落ちた物があるか、壁などで塞がっているかを返す
func (v BodyView) Obstructed(world w.World, coord plane.Coord[consts.Tile]) bool {
	if v.objects[coord] {
		return true
	}
	si := GetSpatialIndex(world)
	return si == nil || si.IsBlocked(coord)
}

// VehicleBodyOverlapsRect は、左上 (ox, oy)、幅 width、高さ height の矩形が、どれかの乗り物の車体と重なるかを返す
func VehicleBodyOverlapsRect(world w.World, ox, oy, width, height consts.Tile) bool {
	for _, v := range VehiclesOnStage(world) {
		for c := range BodySet(world, v) {
			if c.X >= ox && c.X < ox+width && c.Y >= oy && c.Y < oy+height {
				return true
			}
		}
	}
	return false
}
