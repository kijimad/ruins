package overworld

import (
	"hash/fnv"
	"math/rand/v2"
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
}

// districtRegion は区域の1つの当選。左上 anchor から東と南へ w×h チャンク広がる
type districtRegion struct {
	// kind は区域の種類の行。raw の表の要素を指すので、同じ raw から引いた当選どうしを == で比べられる
	kind   *rawschema.District
	anchor consts.Coord[consts.Chunk]
	w, h   consts.Chunk
	// seed は区域の中の地区と施設を引く種
	seed uint64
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
// 返した列は書き換えない。種類は区域の行を指すので行の欄の書き換えは見えるが、id を変えると古い salt の列を引く。
// raws の区域の id を変えるときは、区域の行を写してから変える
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
		out[i] = district{row: &rows[i], salt: districtSalt ^ h.Sum64()}
	}
	if len(districtsCache) >= districtsCacheLimit {
		clear(districtsCache)
	}
	districtsCache[raws.Districts] = out
	return out
}

// regionIn はリージョン ry の区域を返す。大きさを重みで引き、区域がリージョンの縦の範囲
// [ry*spacing, (ry+1)*spacing - separation) に収まるよう位置を引く。区域が自分のリージョンから
// はみ出さないので、チャンクを含む区域はそのチャンクの行が属するリージョンだけを見れば決まる
func (d district) regionIn(runSeed uint64, ry, cols consts.Chunk) districtRegion {
	rng := rand.New(rand.NewPCG(consts.Mix2D(runSeed^d.salt, ry, 0), 0))
	i, ok := consts.Pick(rng, d.row.Sizes, func(s rawschema.DistrictSize) float64 { return float64(s.Weight) })
	if !ok {
		// 大きさの候補が1つ以上あり重みが1以上であることを raw のスキーマが保証する
		panic("district has no size: " + d.row.Id)
	}
	size := d.row.Sizes[i]
	// 全幅に詰めた区域は帯を東西に塞ぎ、道の網が切れる。区域の幅が地上の列数より狭いことはテストで確かめている
	w := min(consts.Chunk(size.W), cols)
	anchor := consts.Coord[consts.Chunk]{
		X: consts.Chunk(rng.IntN(int(cols-w) + 1)),
		Y: ry*consts.Chunk(d.row.Spacing) + consts.Chunk(rng.IntN(d.row.Spacing-d.row.Separation-size.H+1)),
	}
	return districtRegion{
		kind:   d.row,
		anchor: anchor,
		w:      w,
		h:      consts.Chunk(size.H),
		seed:   consts.Mix2D(runSeed^d.salt, anchor.X, anchor.Y),
	}
}

// regionAt は c の行が属するリージョンの区域を返す。区域が c を含まなければ ok=false
func (d district) regionAt(runSeed uint64, c consts.Coord[consts.Chunk], cols consts.Chunk) (districtRegion, bool) {
	r := d.regionIn(runSeed, consts.FloorDiv(c.Y, consts.Chunk(d.row.Spacing)), cols)
	return r, r.contains(c)
}

// districtAt は c を含む区域を返す。北の端の危険度が区域の種類の出る範囲の外にある区域は出さない。
// 種類の違う区域が重なるか隙間なく接すれば、raw の行の順で先の種類を残し、後の種類の区域は
// 丸ごと出さない。街路の途中に塀が刺さった半端な区域を作らず、区域の間に道が通る隙間を残すため。同じ理由で、開始の行
// spawnRow から決まる開始チャンクに重なるか接する区域も丸ごと出さない
func districtAt(raws rawschema.Raws, runSeed uint64, c consts.Coord[consts.Chunk], cols, spawnRow consts.Chunk) (districtRegion, bool) {
	ds := districtsFrom(raws)
	for i, d := range ds {
		r, ok := d.regionAt(runSeed, c, cols)
		if ok && r.shows(ds[:i], runSeed, cols, spawnRow) {
			return r, true
		}
	}
	return districtRegion{}, false
}

// shows は当選 r が区域として出るかを返す。higher は raw の行の順で r の種類より先にある種類。
// 北の端の危険度が出る範囲に入り、開始チャンクに重ならず接せず、先の種類の区域と重ならず接しないときに出る
func (r districtRegion) shows(higher []district, runSeed uint64, cols, spawnRow consts.Chunk) bool {
	return r.appears(spawnRow) && r.distance(spawnChunkOf(cols, spawnRow)) > 1 && !nearAny(r, higher, runSeed, cols, spawnRow)
}

// nearAny は区域 r が、種類 higher のどれかの区域と重なるか隙間なく接するかを返す。r と上下1行の行が属するリージョンだけを見る。
// 出る範囲の外の区域は無いのと同じなので数えない。他の理由で出ない区域は数える。districtAt を呼び直すと判定が再帰になるため
func nearAny(r districtRegion, higher []district, runSeed uint64, cols, spawnRow consts.Chunk) bool {
	for _, d := range higher {
		spacing := consts.Chunk(d.row.Spacing)
		for ry := consts.FloorDiv(r.anchor.Y-1, spacing); ry <= consts.FloorDiv(r.anchor.Y+r.h, spacing); ry++ {
			if o := d.regionIn(runSeed, ry, cols); o.appears(spawnRow) && o.near(r) {
				return true
			}
		}
	}
	return false
}

// appears は区域が、北の端の危険度で区域の種類の出る範囲に入るかを返す。深さは起点の行 spawnRow から測る。
// minDanger と maxDanger を省いた側は限りが無い
func (r districtRegion) appears(spawnRow consts.Chunk) bool {
	d := query.DangerLevelForDepth(consts.NorthDepth(spawnRow, r.anchor.Y))
	if r.kind.MinDanger != nil && d < consts.Danger(*r.kind.MinDanger) {
		return false
	}
	return r.kind.MaxDanger == nil || d <= consts.Danger(*r.kind.MaxDanger)
}

// near は2つの区域が重なるか、斜めも含めて隣り合うかを返す。間に1チャンクの隙間があれば false
func (r districtRegion) near(o districtRegion) bool {
	return r.anchor.X <= o.anchor.X+o.w && o.anchor.X <= r.anchor.X+r.w && r.anchor.Y <= o.anchor.Y+o.h && o.anchor.Y <= r.anchor.Y+r.h
}

// contains は c が区域の中かを返す
func (r districtRegion) contains(c consts.Coord[consts.Chunk]) bool {
	return c.X >= r.anchor.X && c.X < r.anchor.X+r.w && c.Y >= r.anchor.Y && c.Y < r.anchor.Y+r.h
}

// local は c の区域の中の座標を返す
func (r districtRegion) local(c consts.Coord[consts.Chunk]) consts.Coord[consts.Chunk] {
	return c.Sub(r.anchor)
}

// landmark は区域に1つだけ建てる主の施設を返す。無ければ空
func (r districtRegion) landmark() string {
	if r.kind.Landmark == nil {
		return ""
	}
	return *r.kind.Landmark
}

// span は区域の長い方の辺のチャンク数。施設の規模の足切りと敵の数に使う
func (r districtRegion) span() consts.Chunk {
	return max(r.w, r.h)
}

// distance は c から区域までのチェビシェフ距離。区域の中なら0
func (r districtRegion) distance(c consts.Coord[consts.Chunk]) consts.Chunk {
	dx := max(r.anchor.X-c.X, 0, c.X-(r.anchor.X+r.w-1))
	dy := max(r.anchor.Y-c.Y, 0, c.Y-(r.anchor.Y+r.h-1))
	return max(dx, dy)
}
