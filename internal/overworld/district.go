package overworld

import (
	"hash/fnv"
	"math/rand/v2"
	"slices"
	"sync"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// district は区域の1種類。raw の districts の行から作る
type district struct {
	row  *rawschema.District
	salt uint64
	// trunk は幹線があるか。道の表の無い raws には幹線が無く、区域を幹線の脇へずらさない
	trunk bool
}

// districtSite は区域の1つの当選。左上 anchor から東と南へ w×h チャンク広がる
type districtSite struct {
	// kind は区域の種類の行。raw の表の要素を指すので、同じ raw から引いた当選どうしを == で比べられる
	kind   *rawschema.District
	anchor consts.Coord[consts.Chunk]
	w, h   consts.Chunk
	// seed は区域の中の地区と施設を引く種
	seed uint64
	// salt は区域の種類の抽選のずらし。一度だけ出る区域の当選を引き直すのに使う
	salt uint64
	// cramped は幹線の東にも西にも入らず、脇に置けなかったか。そうした当選は出さない
	cramped bool
	// trunk は幹線のある raws から引いた当選か。一度だけ出る区域の当選を引き直すのに使う
	trunk bool
}

// spawnRowOf は world の帯の深さの起点の行を返す。帯が無ければ0
func spawnRowOf(world w.World) consts.Chunk {
	sb := query.GetSeamlessBand(world)
	if sb == nil {
		return 0
	}
	return sb.SpawnChunkY()
}

// districtsCacheLimit を超えて覚えたら全て忘れる。遊びの raw は1つなので、テストで多くの raw を作るときだけ効く
const districtsCacheLimit = 512

var (
	districtsMu    sync.Mutex
	districtsCache = map[*[]rawschema.District][]district{}
)

// districtsFrom は raw の districts の行を、行の順に区域の種類にする。区域の行のスライスごとに一度だけ作って覚えるので、
// 返した列は書き換えない。引いた枠の区域も覚えるので、行の欄をその場で書き換えても、大きさと位置は書き換えを見ない。
// raws の区域の行を変えるときは、区域の行を写してから変える
func districtsFrom(raws rawschema.Raws) []district {
	if raws.Districts == nil {
		return nil
	}
	districtsMu.Lock()
	defer districtsMu.Unlock()
	// 行の数か配列が変わったスライスは作り直す
	if out, ok := districtsCache[raws.Districts]; ok && len(out) == len(*raws.Districts) && (len(out) == 0 || out[0].row == &(*raws.Districts)[0]) {
		return out
	}
	rows := raw.PtrSlice(raws.Districts)
	out := make([]district, len(rows))
	for i := range rows {
		h := fnv.New64a()
		_, _ = h.Write([]byte(rows[i].Id))
		out[i] = district{row: &rows[i], salt: districtSalt ^ h.Sum64(), trunk: raws.Road != nil}
	}
	if len(districtsCache) >= districtsCacheLimit {
		clear(districtsCache)
	}
	districtsCache[raws.Districts] = out
	return out
}

// slotsCacheLimit を超えて覚えたら全て忘れる。地上で見る範囲の枠は数百ほどなので、テストで多くの種を引くときだけ効く。
// 鍵は区域の行を指すので、忘れるまでは作り直した raw の行も残る
const slotsCacheLimit = 1 << 12

type slotKey struct {
	row     *rawschema.District
	salt    uint64
	trunk   bool
	runSeed uint64
	ry      consts.Chunk
	cols    consts.Chunk
}

var (
	slotsMu    sync.Mutex
	slotsCache = map[slotKey]districtSite{}
)

// slotIn は枠 ry の区域を返す。マクロ地図がチャンクごと・区域の種類ごとに毎フレーム引くので、引いた区域を覚える。
// 区域は種類の行と種と枠と列の数だけで決まる
func (d district) slotIn(runSeed uint64, ry, cols consts.Chunk) districtSite {
	key := slotKey{row: d.row, salt: d.salt, trunk: d.trunk, runSeed: runSeed, ry: ry, cols: cols}
	slotsMu.Lock()
	defer slotsMu.Unlock()
	if r, ok := slotsCache[key]; ok {
		return r
	}
	r := d.drawSlot(runSeed, ry, cols)
	if len(slotsCache) >= slotsCacheLimit {
		clear(slotsCache)
	}
	slotsCache[key] = r
	return r
}

// drawSlot は枠 ry の区域を引く。大きさを重みで引き、区域が枠の縦の範囲
// [ry*spacing, (ry+1)*spacing - separation) に収まるよう行を引く。区域が自分の枠から
// はみ出さないので、チャンクを含む区域はそのチャンクの行が属する枠だけを見れば決まる。
// 列は乱数で引き、幹線とその隙間に重なれば一番近い空いた列へずらす。幹線が無いか帯を貫かない狭い帯では、乱数の列のまま置く
func (d district) drawSlot(runSeed uint64, ry, cols consts.Chunk) districtSite {
	rng := rand.New(rand.NewPCG(consts.Mix2D(runSeed^d.salt, ry, 0), 0))
	i, ok := consts.Pick(rng, d.row.Sizes, func(s rawschema.DistrictSize) float64 { return float64(s.Weight) })
	if !ok {
		// 大きさの候補が1つ以上あり重みが1以上であることを raw のスキーマが保証する
		panic("district has no size: " + d.row.Id)
	}
	size := d.row.Sizes[i]
	// 全幅に詰めた区域は帯を東西に塞ぎ、道の網が切れる。区域の幅が地上の列数より狭いことはテストで確かめている
	w := min(consts.Chunk(size.W), cols)
	h := consts.Chunk(size.H)
	anchor := consts.Coord[consts.Chunk]{
		X: consts.Chunk(rng.IntN(int(cols-w) + 1)),
		Y: ry*consts.Chunk(d.row.Spacing) + consts.Chunk(rng.IntN(d.row.Spacing-d.row.Separation-size.H+1)),
	}
	// 区域の中の施設を引く種は、幹線の脇へずらす前の列から作る。ずらしても区域の中の並びは変わらない
	seed := consts.Mix2D(runSeed^d.salt, anchor.X, anchor.Y)
	cramped := false
	if xs, trunk := besideTrunk(runSeed, anchor.Y, w, h, cols); trunk && d.trunk {
		if len(xs) == 0 {
			cramped = true
		} else {
			anchor.X = nearestColumn(xs, anchor.X)
		}
	}
	return districtSite{
		kind:    d.row,
		anchor:  anchor,
		w:       w,
		h:       h,
		seed:    seed,
		salt:    d.salt,
		cramped: cramped,
		trunk:   d.trunk,
	}
}

// nearestColumn は列の候補 xs のうち x に一番近い列を返す。同じ近さなら西の列にする。xs は西から順に並び、1つ以上ある
func nearestColumn(xs []consts.Chunk, x consts.Chunk) consts.Chunk {
	best := xs[0]
	for _, c := range xs[1:] {
		if abs(c-x) < abs(best-x) {
			best = c
		}
	}
	return best
}

// abs はチャンク数の絶対値を返す
func abs(v consts.Chunk) consts.Chunk {
	if v < 0 {
		return -v
	}
	return v
}

// besideTrunk は行 top から h 行、幅 w の区域を幹線の脇に置ける列を、西から順に返す。区域の上下1行まで含めて幹線の通る列を調べ、
// 幹線との間に1チャンク以上の隙間を空けた東か西の列にする。隙間には区域の門へ向かう道が通る。
// 幹線を引けない狭い帯では trunk=false
func besideTrunk(runSeed uint64, top, w, h, cols consts.Chunk) (xs []consts.Chunk, trunk bool) {
	lo, hi := cols, consts.Chunk(-1)
	for y := top - 1; y <= top+h; y++ {
		l, r, ok := trunkSpan(runSeed, y, cols)
		if !ok {
			return nil, false
		}
		lo, hi = min(lo, l), max(hi, r)
	}
	for x := consts.Chunk(0); x+w <= cols; x++ {
		if x+w <= lo-1 || x >= hi+2 {
			xs = append(xs, x)
		}
	}
	return xs, true
}

// slotAt は c の行が属する枠の区域を返す。区域が c を含まなければ ok=false
func (d district) slotAt(runSeed uint64, c consts.Coord[consts.Chunk], cols consts.Chunk) (districtSite, bool) {
	r := d.slotIn(runSeed, consts.FloorDiv(c.Y, consts.Chunk(d.row.Spacing)), cols)
	return r, r.contains(c)
}

// districtAt は c を含む区域を返す。北の端の行が属するリージョンが出さない区域は出さない。
// 種類の違う区域が重なるか隙間なく接すれば、raw の行の順で先の種類を残し、後の種類の区域は
// 丸ごと出さない。街路の途中に塀が刺さった半端な区域を作らず、区域の間に道が通る隙間を残すため。同じ理由で、開始の行
// spawnRow から決まる開始チャンクに重なるか接する区域も丸ごと出さない
func districtAt(raws rawschema.Raws, runSeed uint64, c consts.Coord[consts.Chunk], cols, spawnRow consts.Chunk) (districtSite, bool) {
	ds := districtsFrom(raws)
	plan := query.RegionsOf(raws, runSeed)
	for i, d := range ds {
		r, ok := d.slotAt(runSeed, c, cols)
		if ok && r.shows(ds[:i], plan, runSeed, cols, spawnRow) {
			return r, true
		}
	}
	return districtSite{}, false
}

// shows は当選 r が区域として出るかを返す。higher は raw の行の順で r の種類より先にある種類。
// リージョンが出す区域で、開始チャンクに重ならず接せず、先の種類の区域と重ならず接しないときに出る
func (r districtSite) shows(higher []district, plan query.RegionPlan, runSeed uint64, cols, spawnRow consts.Chunk) bool {
	return r.appears(plan, runSeed, cols, spawnRow) && r.distance(spawnChunkOf(cols, spawnRow)) > 1 && !nearAny(r, higher, plan, runSeed, cols, spawnRow)
}

// nearAny は区域 r が、種類 higher のどれかの区域と重なるか隙間なく接するかを返す。r と上下1行の行が属する枠だけを見る。
// リージョンが出さない区域は無いのと同じなので数えない。他の理由で出ない区域は数える。districtAt を呼び直すと判定が再帰になるため
func nearAny(r districtSite, higher []district, plan query.RegionPlan, runSeed uint64, cols, spawnRow consts.Chunk) bool {
	for _, d := range higher {
		spacing := consts.Chunk(d.row.Spacing)
		for ry := consts.FloorDiv(r.anchor.Y-1, spacing); ry <= consts.FloorDiv(r.anchor.Y+r.h, spacing); ry++ {
			if o := d.slotIn(runSeed, ry, cols); o.appears(plan, runSeed, cols, spawnRow) && o.near(r) {
				return true
			}
		}
	}
	return false
}

// appears は当選が、北の端の行が属するリージョンの出す区域かを返す。深さは起点の行 spawnRow から測る。
// リージョンの表が無い raws ではリージョンで絞らない。一度だけ出る区域は、onceSite が選んだ当選だけが出る
func (r districtSite) appears(plan query.RegionPlan, runSeed uint64, cols, spawnRow consts.Chunk) bool {
	if r.cramped {
		return false
	}
	if !plan.Empty() {
		reg := plan.At(query.DangerLevelForDepth(consts.NorthDepth(spawnRow, r.anchor.Y)))
		if reg == nil || !slices.Contains(reg.Districts, r.kind.Id) {
			return false
		}
	}
	if r.kind.Once != nil && *r.kind.Once {
		o, ok := district{row: r.kind, salt: r.salt, trunk: r.trunk}.onceSite(plan, runSeed, cols, spawnRow)
		return ok && o.anchor == r.anchor
	}
	return true
}

// onceSite は一度だけ出る区域を置く当選を返す。区域を出すリージョンを引いた一番南の段の始まりの行 y0 を含む枠で、
// 北の端が y0 より南なら1つ北の枠の当選を選ぶ。北の端は枠の中にしか置かれないので、1つ北の枠の当選は必ず y0 から北にあり、
// 枠を2つ見れば決まる。一度だけ出る区域は区域の行の先頭にあり、ほかの区域に消されないことを raw の検証が保証する
// リージョンの表が無い raws では、危険度1の段の始まり、つまり起点の行から探す。1つ北の枠の当選は段の上端を越えうるので、
// 一度だけ出る区域を上限の無い一番北の段にだけ置く raw の検証が、ここで選ぶ当選が出ることの前提になる
func (d district) onceSite(plan query.RegionPlan, runSeed uint64, cols, spawnRow consts.Chunk) (districtSite, bool) {
	lo := consts.MinDanger
	if !plan.Empty() {
		var ok bool
		if lo, ok = plan.FirstDangerWith(d.row.Id); !ok {
			return districtSite{}, false
		}
	}
	y0 := spawnRow - query.MinDepthForDanger(lo)
	ry := consts.FloorDiv(y0, consts.Chunk(d.row.Spacing))
	if r := d.slotIn(runSeed, ry, cols); r.anchor.Y <= y0 {
		return r, true
	}
	return d.slotIn(runSeed, ry-1, cols), true
}

// near は2つの区域が重なるか、斜めも含めて隣り合うかを返す。間に1チャンクの隙間があれば false
func (r districtSite) near(o districtSite) bool {
	return r.anchor.X <= o.anchor.X+o.w && o.anchor.X <= r.anchor.X+r.w && r.anchor.Y <= o.anchor.Y+o.h && o.anchor.Y <= r.anchor.Y+r.h
}

// contains は c が区域の中かを返す
func (r districtSite) contains(c consts.Coord[consts.Chunk]) bool {
	return c.X >= r.anchor.X && c.X < r.anchor.X+r.w && c.Y >= r.anchor.Y && c.Y < r.anchor.Y+r.h
}

// local は c の区域の中の座標を返す
func (r districtSite) local(c consts.Coord[consts.Chunk]) consts.Coord[consts.Chunk] {
	return c.Sub(r.anchor)
}

// landmark は区域に1つだけ建てる主の施設を返す。無ければ空
func (r districtSite) landmark() string {
	if r.kind.Landmark == nil {
		return ""
	}
	return *r.kind.Landmark
}

// span は区域の長い方の辺のチャンク数。施設の規模の足切りと敵の数に使う
func (r districtSite) span() consts.Chunk {
	return max(r.w, r.h)
}

// distance は c から区域までのチェビシェフ距離。区域の中なら0
func (r districtSite) distance(c consts.Coord[consts.Chunk]) consts.Chunk {
	dx := max(r.anchor.X-c.X, 0, c.X-(r.anchor.X+r.w-1))
	dy := max(r.anchor.Y-c.Y, 0, c.Y-(r.anchor.Y+r.h-1))
	return max(dx, dy)
}
