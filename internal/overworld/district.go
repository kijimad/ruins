package overworld

import (
	"cmp"
	"hash/fnv"
	"math/rand/v2"
	"slices"
	"sync"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// district は区域の1種類。raw の districts の行から作る
type district struct {
	row  *rawschema.District
	salt uint64
	// spacing は枠の高さ。行の高さに地上の生成の調整値の倍率を掛けたもの
	spacing consts.Chunk
}

// districtSite は区域の1つの当選。左上 anchor から東と南へ w×h チャンク広がる
type districtSite struct {
	// kind は区域の種類の行。raw の表の要素を指すので、同じ raw から引いた当選どうしを == で比べられる
	kind   *rawschema.District
	anchor plane.Coord[consts.Chunk]
	w, h   consts.Chunk
	// seed は区域の中の地区と施設を引く種
	seed uint64
	// salt は区域の種類の抽選のずらし。一度だけ出る区域の当選を引き直すのに使う
	salt uint64
	// spacing は区域の種類の枠の高さ。一度だけ出る区域の当選を引き直すのに使う
	spacing consts.Chunk
	// cramped は幹線の脇のどの列にも置けなかったか。そうした当選は出さない
	cramped bool
	// runSeed と cols は当選を引いた挑戦の種と帯の列数。区域の周りの下地の地形を引くのに使う
	runSeed uint64
	cols    consts.Chunk
}

// spawnRowOf は world の帯の深さの起点の行を返す。帯が無ければ0
func spawnRowOf(world w.World) consts.Chunk {
	sb := query.GetSeamlessBand(world)
	if sb == nil {
		return 0
	}
	return sb.SpawnChunkY()
}

// districtsKey は区域の列を覚える鍵。枠の高さは倍率で変わるので、行の表と倍率の組で覚える
type districtsKey struct {
	rows              *[]rawschema.District
	spacingMultiplier float64
}

// districtsCacheLimit を超えて覚えたら全て忘れる。遊びの raw は1つなので、テストで多くの raw を作るときだけ効く
const districtsCacheLimit = 512

var (
	districtsMu    sync.Mutex
	districtsCache = map[districtsKey][]district{}
)

// districtsFrom は raw の districts の行を、行の順に区域の種類にする。区域の行のスライスごとに一度だけ作って覚えるので、
// 返した列は書き換えない。引いた枠の区域も覚えるので、行の欄をその場で書き換えても、大きさと位置は書き換えを見ない。
// raws の区域の行を変えるときは、区域の行を写してから変える
func districtsFrom(raws rawschema.Raws, wa gc.WideAreaParams) []district {
	if raws.Districts == nil {
		return nil
	}
	districtsMu.Lock()
	defer districtsMu.Unlock()
	// 行の数か配列が変わったスライスは作り直す
	key := districtsKey{rows: raws.Districts, spacingMultiplier: wa.SpacingMultiplier}
	if out, ok := districtsCache[key]; ok && len(out) == len(*raws.Districts) && (len(out) == 0 || out[0].row == &(*raws.Districts)[0]) {
		return out
	}
	rows := raw.PtrSlice(raws.Districts)
	out := make([]district, len(rows))
	for i := range rows {
		h := fnv.New64a()
		_, _ = h.Write([]byte(rows[i].Id))
		tallest := 0
		for _, s := range rows[i].Sizes {
			tallest = max(tallest, s.H)
		}
		out[i] = district{row: &rows[i], salt: districtSalt ^ h.Sum64(), spacing: scaledSpacing(rows[i].Spacing, wa.SpacingMultiplier, rows[i].Separation+tallest)}
	}
	if len(districtsCache) >= districtsCacheLimit {
		clear(districtsCache)
	}
	districtsCache[key] = out
	return out
}

// slotsCacheLimit を超えて覚えたら全て忘れる。地上で見る範囲の枠は数百ほどなので、テストで多くの種を引くときだけ効く。
// 鍵は区域の行を指すので、忘れるまでは作り直した raw の行も残る
const slotsCacheLimit = 1 << 12

type slotKey struct {
	row     *rawschema.District
	salt    uint64
	runSeed uint64
	ry      consts.Chunk
	cols    consts.Chunk
	spacing consts.Chunk
}

var (
	slotsMu    sync.Mutex
	slotsCache = map[slotKey]districtSite{}
)

// slotIn は枠 ry の区域を返す。マクロ地図がチャンクごと・区域の種類ごとに毎フレーム引くので、引いた区域を覚える。
// 区域は種類の行と種と枠と列の数だけで決まる
func (d district) slotIn(runSeed uint64, ry, cols consts.Chunk) districtSite {
	key := slotKey{row: d.row, salt: d.salt, runSeed: runSeed, ry: ry, cols: cols, spacing: d.spacing}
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
// 列は乱数で引く。幹線の脇へ寄せるのは siteFinder が行う
func (d district) drawSlot(runSeed uint64, ry, cols consts.Chunk) districtSite {
	rng := rand.New(rand.NewPCG(random.Mix2D(runSeed^d.salt, ry, 0), 0))
	i, ok := random.Pick(rng, d.row.Sizes, func(s rawschema.DistrictSize) float64 { return float64(s.Weight) })
	if !ok {
		// 大きさの候補が1つ以上あり重みが1以上であることを raw のスキーマが保証する
		panic("district has no size: " + d.row.Id)
	}
	size := d.row.Sizes[i]
	// 全幅に詰めた区域は帯を東西に塞ぎ、道の網が切れる。区域の幅が地上の列数より狭いことはテストで確かめている
	w := min(consts.Chunk(size.W), cols)
	h := consts.Chunk(size.H)
	anchor := plane.Coord[consts.Chunk]{
		X: consts.Chunk(rng.IntN(int(cols-w) + 1)),
		Y: ry*d.spacing + consts.Chunk(rng.IntN(int(d.spacing)-d.row.Separation-size.H+1)),
	}
	return districtSite{
		kind:   d.row,
		anchor: anchor,
		w:      w,
		h:      h,
		// 区域の中の施設を引く種は、幹線の脇へ寄せる前の列から作る。寄せても区域の中の並びは変わらない
		seed:    random.Mix2D(runSeed^d.salt, anchor.X, anchor.Y),
		salt:    d.salt,
		spacing: d.spacing,
		runSeed: runSeed,
		cols:    cols,
	}
}

// siteFinder は区域の当選を幹線の脇へ寄せて置く。区域の列は raw の行の順で先の種類の区域の列に依るので、
// 種類の並びと、当選が出るかを決めるリージョンの表と起点の行をまとめて持つ
type siteFinder struct {
	raws     rawschema.Raws
	ds       []district
	plan     query.RegionPlan
	regions  *[]rawschema.Region
	runSeed  uint64
	cols     consts.Chunk
	spawnRow consts.Chunk
	wa       gc.WideAreaParams
	// trunk は幹線があるか。道の網の表の無い raws には幹線が無く、区域を幹線の脇へ寄せない
	trunk bool
}

// newSiteFinder は raws の区域を引く siteFinder を作る
func newSiteFinder(raws rawschema.Raws, runSeed uint64, cols, spawnRow consts.Chunk, wa gc.WideAreaParams) siteFinder {
	return siteFinder{
		raws: raws, ds: districtsFrom(raws, wa), plan: query.RegionsOf(raws, runSeed), regions: raws.Regions,
		runSeed: runSeed, cols: cols, spawnRow: spawnRow, wa: wa, trunk: raws.RoadNetwork != nil,
	}
}

// siteKey は寄せた区域を覚える鍵。寄せ方は先の種類の区域が出るかに依るので、出るかを決めるリージョンの表も鍵に入れる
type siteKey struct {
	slotKey

	regions  *[]rawschema.Region
	spawnRow consts.Chunk
	wa       gc.WideAreaParams
}

var (
	sitesMu    sync.Mutex
	sitesCache = map[siteKey]districtSite{}
)

// site は種類 i の枠 ry の区域を返す。幹線のある帯では、幹線とその隙間に重ならない列を幹線に近い順に試し、
// 先の種類の区域と開始チャンクに重ならず接せず、湖に重ならない最初の列に置く。湖に接する区域は湖に接する列だけを試す。同じ近さなら引いた列に近い方を選ぶ。
// どの列にも置けなければ cramped にする。先の種類の区域を引き直すので、引いた区域を覚える
func (q siteFinder) site(i int, ry consts.Chunk) districtSite {
	d := q.ds[i]
	base := d.slotIn(q.runSeed, ry, q.cols)
	if !q.trunk {
		return base
	}
	key := siteKey{slotKey: slotKey{row: d.row, salt: d.salt, runSeed: q.runSeed, ry: ry, cols: q.cols, spacing: d.spacing}, regions: q.regions, spawnRow: q.spawnRow, wa: q.wa}
	sitesMu.Lock()
	r, ok := sitesCache[key]
	sitesMu.Unlock()
	if ok {
		return r
	}
	// 先の種類の区域を引くので、ロックを持たずに置く
	r = q.place(i, base)
	sitesMu.Lock()
	if len(sitesCache) >= slotsCacheLimit {
		clear(sitesCache)
	}
	sitesCache[key] = r
	sitesMu.Unlock()
	return r
}

// place は種類 i の当選 base を幹線の脇の列へ置く。湖に接する区域は、枠の中で引いた行に近い順に行もずらして探す。
// 幹線を引けない狭い帯では base のまま返す
func (q siteFinder) place(i int, base districtSite) districtSite {
	rows := []consts.Chunk{base.anchor.Y}
	if base.kind.Shore != nil && *base.kind.Shore {
		spacing := q.ds[i].spacing
		top := plane.FloorDiv(base.anchor.Y, spacing) * spacing
		rows = rows[:0]
		for y := top; y+base.h <= top+spacing-consts.Chunk(base.kind.Separation); y++ {
			rows = append(rows, y)
		}
		slices.SortStableFunc(rows, func(a, b consts.Chunk) int { return cmp.Compare(abs(a-base.anchor.Y), abs(b-base.anchor.Y)) })
	}
	spawn := spawnChunkOf(q.cols, q.spawnRow)
	for _, y := range rows {
		r := base
		r.anchor.Y = y
		columns, ok := q.columnsBeside(r)
		if !ok {
			return base
		}
		for _, x := range columns {
			r.anchor.X = x
			if r.distance(spawn) > 1 && q.fitsTerrain(r) && !q.nearAny(r, i) {
				return r
			}
		}
	}
	base.cramped = true
	return base
}

// columnsBeside は区域 r を置ける、幹線とその隙間に重ならない列を、幹線に近い順に返す。同じ近さなら r の列に近い順、西の順にする。
// 幹線を引けなければ ok=false
func (q siteFinder) columnsBeside(r districtSite) ([]consts.Chunk, bool) {
	lo, hi := q.cols, consts.Chunk(-1)
	// 区域の上下1行まで幹線の通る列を調べ、門へ向かう道が通る1チャンクの隙間を空ける
	for y := r.anchor.Y - 1; y <= r.anchor.Y+r.h; y++ {
		l, h, ok := trunkSpan(q.raws, q.runSeed, y, q.cols, q.spawnRow, q.wa)
		if !ok {
			return nil, false
		}
		lo, hi = min(lo, l), max(hi, h)
	}
	type column struct{ x, gap consts.Chunk }
	var columns []column
	for x := consts.Chunk(0); x+r.w <= q.cols; x++ {
		switch {
		case x+r.w <= lo-1:
			columns = append(columns, column{x: x, gap: lo - 1 - (x + r.w)})
		case x >= hi+2:
			columns = append(columns, column{x: x, gap: x - (hi + 2)})
		}
	}
	slices.SortFunc(columns, func(a, b column) int {
		return cmp.Or(cmp.Compare(a.gap, b.gap), cmp.Compare(abs(a.x-r.anchor.X), abs(b.x-r.anchor.X)), cmp.Compare(a.x, b.x))
	})
	out := make([]consts.Chunk, len(columns))
	for j, c := range columns {
		out[j] = c.x
	}
	return out, true
}

// fitsTerrain は区域 r が湖のチャンクに重ならず、門のすぐ外のチャンクも湖でないかを返す。湖に接する区域は、北の辺のすぐ外が
// 全て湖のチャンクであることを求め、北の門を持たない
func (q siteFinder) fitsTerrain(r districtSite) bool {
	lake := func(x, y consts.Chunk) bool {
		return isLake(q.raws, q.runSeed, plane.Coord[consts.Chunk]{X: x, Y: y}, q.cols, q.spawnRow, q.wa)
	}
	shore := r.kind.Shore != nil && *r.kind.Shore
	for x := r.anchor.X; x < r.anchor.X+r.w; x++ {
		if shore && !lake(x, r.anchor.Y-1) {
			return false
		}
		for y := r.anchor.Y; y < r.anchor.Y+r.h; y++ {
			if lake(x, y) {
				return false
			}
		}
	}
	north, south := gateColumns(r, lotsOf(q.raws, zoneCatalogFrom(q.raws), r, q.spawnRow, q.wa))
	return !lake(south, r.anchor.Y+r.h) && (shore || !lake(north, r.anchor.Y-1))
}

// abs はチャンク数の絶対値を返す
func abs(v consts.Chunk) consts.Chunk {
	if v < 0 {
		return -v
	}
	return v
}

// siteAt は種類 i の、c の行が属する枠の区域を返す。区域が c を含まなければ ok=false
func (q siteFinder) siteAt(i int, c plane.Coord[consts.Chunk]) (districtSite, bool) {
	r := q.site(i, plane.FloorDiv(c.Y, q.ds[i].spacing))
	return r, r.contains(c)
}

// districtAt は c を含む区域を返す。北の端の行が属するリージョンが出さない区域は出さない。
// 種類の違う区域が重なるか隙間なく接すれば、raw の行の順で先の種類を残し、後の種類の区域は
// 丸ごと出さない。街路の途中に塀が刺さった半端な区域を作らず、区域の間に道が通る隙間を残すため。同じ理由で、開始の行
// spawnRow から決まる開始チャンクに重なるか接する区域も丸ごと出さない
func districtAt(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, wa gc.WideAreaParams) (districtSite, bool) {
	q := newSiteFinder(raws, runSeed, cols, spawnRow, wa)
	for i := range q.ds {
		r, ok := q.siteAt(i, c)
		if ok && q.shows(r, i) {
			return r, true
		}
	}
	return districtSite{}, false
}

// shows は種類 i の当選 r が区域として出るかを返す。
// リージョンが出す区域で、開始チャンクに重ならず接せず、先の種類の区域と重ならず接しないときに出る
func (q siteFinder) shows(r districtSite, i int) bool {
	return r.appears(q.plan, q.runSeed, q.cols, q.spawnRow) && r.distance(spawnChunkOf(q.cols, q.spawnRow)) > 1 && !q.nearAny(r, i)
}

// nearAny は区域 r が、raw の行の順で種類 i より先の種類のどれかの区域と重なるか隙間なく接するかを返す。r と上下1行の行が属する枠だけを見る。
// リージョンが出さない区域は無いのと同じなので数えない。他の理由で出ない区域は数える。districtAt を呼び直すと判定が再帰になるため
func (q siteFinder) nearAny(r districtSite, i int) bool {
	for j := range i {
		spacing := q.ds[j].spacing
		for ry := plane.FloorDiv(r.anchor.Y-1, spacing); ry <= plane.FloorDiv(r.anchor.Y+r.h, spacing); ry++ {
			if o := q.site(j, ry); o.appears(q.plan, q.runSeed, q.cols, q.spawnRow) && o.near(r) {
				return true
			}
		}
	}
	return false
}

// appears は当選が、北の端の行が属するリージョンの出す区域かを返す。深さは起点の行 spawnRow から測る。
// リージョンの表が無い raws ではリージョンで絞らない。一度だけ出る区域は、onceSite が選んだ枠の当選だけが出る。
// 幹線の脇へ寄せても行は変わらないので、枠は北の端の行で見分ける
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
		o, ok := district{row: r.kind, salt: r.salt, spacing: r.spacing}.onceSite(plan, runSeed, cols, spawnRow)
		return ok && o.anchor.Y == r.anchor.Y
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
	ry := plane.FloorDiv(y0, d.spacing)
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
func (r districtSite) contains(c plane.Coord[consts.Chunk]) bool {
	return c.X >= r.anchor.X && c.X < r.anchor.X+r.w && c.Y >= r.anchor.Y && c.Y < r.anchor.Y+r.h
}

// local は c の区域の中の座標を返す
func (r districtSite) local(c plane.Coord[consts.Chunk]) plane.Coord[consts.Chunk] {
	return c.Sub(r.anchor)
}

// landmark は区域に1つだけ建てる主の施設を返す。無ければ空
func (r districtSite) landmark() rawschema.FacilityId {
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
func (r districtSite) distance(c plane.Coord[consts.Chunk]) consts.Chunk {
	dx := max(r.anchor.X-c.X, 0, c.X-(r.anchor.X+r.w-1))
	dy := max(r.anchor.Y-c.Y, 0, c.Y-(r.anchor.Y+r.h-1))
	return max(dx, dy)
}
