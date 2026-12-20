package overworld

import (
	"container/heap"
	"fmt"
	"sync"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// 幹線は帯を南から北まで途切れずに貫く道。区域や集落より先に、seed と下地の地形から決まる。区域は幹線の脇に置き、
// 集落と墜落現場は、行が指す道で網につなぐ。
// 幹線は計画区間ごとに、南の境目から北の境目まで、曲がるのと森を通るのを嫌う経路で引く。平地ではまっすぐ北へ進み、
// 湖と森の手前でだけ一度に折れる。境目の列は両側の計画区間が同じに決めるので、幹線は境目で途切れない

// trunkSalt は幹線の基準の列を引く種に混ぜる値
const trunkSalt uint64 = 0x5bd1e9955bd1e995

// 幹線の経路の費用。曲がるのは森を1チャンク通るより重く、湖は他に道が無いときだけ渡る
const (
	trunkStepCost   = 10
	trunkTurnCost   = 60
	trunkForestCost = 40
	trunkLakeCost   = 10000
)

// trunkColumns は幹線が通ってよい列の範囲を返す。墜落現場の置かれる真ん中の列 cols/2 より西に寄せ、
// 幹線が墜落現場を通らないようにする。区域は幹線の東に置くので、東に広い場所を残す。列が足りなければ ok=false
func trunkColumns(cols consts.Chunk) (lo, hi consts.Chunk, ok bool) {
	hi = cols/2 - 1
	if hi < 0 {
		return 0, 0, false
	}
	return min(1, hi), hi, true
}

// trunkBase は挑戦を通した幹線の基準の列を返す。境目の列は地形が許す限りこの列に置く
func trunkBase(runSeed uint64, cols consts.Chunk) consts.Chunk {
	lo, hi, _ := trunkColumns(cols)
	return lo + consts.Chunk(random.Mix2D(runSeed^trunkSalt, 0, 0)%uint64(hi-lo+1))
}

// trunkAnchor は行 b の北の縁で幹線が越える列を返す。b は計画区間の境目の行。基準の列から近い順に、境目の南北のチャンクが
// どちらも平地の列を選び、無ければどちらも湖でない列を選ぶ。同じ近さなら西を選ぶ。どれも無ければ基準の列にする
func trunkAnchor(raws rawschema.Raws, runSeed uint64, b, cols, spawnRow consts.Chunk, wa gc.WideAreaParams) consts.Chunk {
	lo, hi, _ := trunkColumns(cols)
	base := trunkBase(runSeed, cols)
	fits := func(x consts.Chunk, ok func(terrainKind) bool) bool {
		for _, y := range []consts.Chunk{b - 1, b} {
			if t, _ := rawTerrainAt(raws, runSeed, plane.Coord[consts.Chunk]{X: x, Y: y}, cols, spawnRow, wa); !ok(t) {
				return false
			}
		}
		return true
	}
	for _, ok := range []func(terrainKind) bool{
		func(t terrainKind) bool { return t == terrainOpen },
		func(t terrainKind) bool { return t != terrainLake },
	} {
		for d := consts.Chunk(0); d <= hi-lo; d++ {
			for _, x := range []consts.Chunk{base - d, base + d} {
				if x >= lo && x <= hi && fits(x, ok) {
					return x
				}
			}
		}
	}
	return base
}

// trunkRoute は計画区間の幹線の経路。north は区間の各行で、幹線がその行の北の縁を越える列
type trunkRoute struct {
	top   consts.Chunk
	north []consts.Chunk
}

type trunkKey struct {
	regions  *[]rawschema.Region
	network  *rawschema.RoadNetwork
	runSeed  uint64
	k        consts.Chunk
	cols     consts.Chunk
	spawnRow consts.Chunk
	wa       gc.WideAreaParams
}

var (
	trunkMu    sync.Mutex
	trunkCache = map[trunkKey]trunkRoute{}
)

// trunkRouteAt は行 y を持つ計画区間の幹線の経路を返す。計画区間ごとに一度だけ引き、覚えておく
func trunkRouteAt(raws rawschema.Raws, runSeed uint64, y, cols, spawnRow consts.Chunk, wa gc.WideAreaParams) trunkRoute {
	rows := consts.Chunk(raws.RoadNetwork.SpanRows)
	key := trunkKey{regions: raws.Regions, network: raws.RoadNetwork, runSeed: runSeed, k: plane.FloorDiv(y, rows), cols: cols, spawnRow: spawnRow, wa: wa}
	trunkMu.Lock()
	r, ok := trunkCache[key]
	trunkMu.Unlock()
	if ok {
		return r
	}
	r = routeTrunk(raws, runSeed, key.k*rows, (key.k+1)*rows-1, cols, spawnRow, wa)
	trunkMu.Lock()
	if len(trunkCache) >= planCacheLimit {
		clear(trunkCache)
	}
	trunkCache[key] = r
	trunkMu.Unlock()
	return r
}

// routeTrunk は行 top から bottom の計画区間の幹線を、南の境目の列から北の境目の列まで引く。幹線は北と東西へだけ進むので、
// 各行は南の縁を越える列から東西へ進み、北の縁を越える列で北へ抜ける
func routeTrunk(raws rawschema.Raws, runSeed uint64, top, bottom, cols, spawnRow consts.Chunk, wa gc.WideAreaParams) trunkRoute {
	lo, hi, _ := trunkColumns(cols)
	from := plane.Coord[consts.Chunk]{X: trunkAnchor(raws, runSeed, bottom+1, cols, spawnRow, wa), Y: bottom}
	to := plane.Coord[consts.Chunk]{X: trunkAnchor(raws, runSeed, top, cols, spawnRow, wa), Y: top}
	enter := func(c plane.Coord[consts.Chunk]) int {
		switch t, _ := rawTerrainAt(raws, runSeed, c, cols, spawnRow, wa); t {
		case terrainForest:
			return trunkStepCost + trunkForestCost
		case terrainLake:
			return trunkStepCost + trunkLakeCost
		case terrainOpen:
		}
		return trunkStepCost
	}
	start := roadState{c: from, dir: RoadN}
	dist := map[roadState]int{start: enter(from)}
	prev := map[roadState]roadState{}
	q := &roadQueue{}
	seq := 0
	heap.Push(q, roadItem{s: start, cost: dist[start], seq: seq})
	var goal roadState
	best := -1
	for q.Len() > 0 {
		it, ok := heap.Pop(q).(roadItem)
		if !ok {
			panic("roadQueue: not a roadItem")
		}
		s := it.s
		if it.cost > dist[s] || best >= 0 && it.cost >= best {
			continue
		}
		if s.c == to {
			// 北の境目へ抜けるので、東西から来たなら北へ曲がる
			cost := it.cost
			if s.dir != RoadN {
				cost += trunkTurnCost
			}
			if best < 0 || cost < best {
				best, goal = cost, s
			}
		}
		for _, d := range []RoadDir{RoadN, RoadE, RoadW} {
			// 東西を引き返すと同じ行を往復するだけなので進まない
			if d == RoadE && s.dir == RoadW || d == RoadW && s.dir == RoadE {
				continue
			}
			n := s.c.Add(stepOf(d))
			if n.Y < top || n.X < lo || n.X > hi {
				continue
			}
			cost := it.cost + enter(n)
			if d != s.dir {
				cost += trunkTurnCost
			}
			ns := roadState{c: n, dir: d}
			if old, ok := dist[ns]; ok && old <= cost {
				continue
			}
			dist[ns] = cost
			prev[ns] = s
			seq++
			heap.Push(q, roadItem{s: ns, cost: cost, seq: seq})
		}
	}
	if best < 0 {
		panic(fmt.Sprintf("trunk route from span %d..%d cannot reach the north boundary %v", top, bottom, to))
	}
	r := trunkRoute{top: top, north: make([]consts.Chunk, bottom-top+1)}
	r.north[0] = to.X
	for s := goal; s != start; s = prev[s] {
		if s.dir == RoadN {
			p := prev[s]
			r.north[p.c.Y-top] = p.c.X
		}
	}
	return r
}

// trunkX は行 y で幹線が北の縁を越える列を返す。道の網の表が無いか、列が足りず幹線を引けなければ ok=false
func trunkX(raws rawschema.Raws, runSeed uint64, y, cols, spawnRow consts.Chunk, wa gc.WideAreaParams) (consts.Chunk, bool) {
	if raws.RoadNetwork == nil {
		return 0, false
	}
	if _, _, ok := trunkColumns(cols); !ok {
		return 0, false
	}
	r := trunkRouteAt(raws, runSeed, y, cols, spawnRow, wa)
	return r.north[y-r.top], true
}

// trunkSpan は行 y で幹線が通る列の範囲を返す。幹線は南の縁を行 y+1 の北の列で越え、行の中で東西へ進み、北の縁を行 y の列で越える
func trunkSpan(raws rawschema.Raws, runSeed uint64, y, cols, spawnRow consts.Chunk, wa gc.WideAreaParams) (lo, hi consts.Chunk, ok bool) {
	north, ok := trunkX(raws, runSeed, y, cols, spawnRow, wa)
	if !ok {
		return 0, 0, false
	}
	south, _ := trunkX(raws, runSeed, y+1, cols, spawnRow, wa)
	return min(north, south), max(north, south), true
}

// onTrunk は幹線がチャンク c を通るかを返す
func onTrunk(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, wa gc.WideAreaParams) bool {
	lo, hi, ok := trunkSpan(raws, runSeed, c.Y, cols, spawnRow, wa)
	return ok && c.X >= lo && c.X <= hi
}

// trunkPorts は幹線がチャンク c を通るなら、道の種類 road の c の出入り口を返す。南の縁から入り、東西に曲がって、北の縁から出る
func trunkPorts(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, road rawschema.EntityID, wa gc.WideAreaParams) ([]roadPort, bool) {
	north, ok := trunkX(raws, runSeed, c.Y, cols, spawnRow, wa)
	if !ok {
		return nil, false
	}
	south, _ := trunkX(raws, runSeed, c.Y+1, cols, spawnRow, wa)
	if c.X < min(north, south) || c.X > max(north, south) {
		return nil, false
	}
	var ports []roadPort
	if c.X == north {
		ports = append(ports, roadPort{dir: RoadN, road: road})
	}
	if c.X == south {
		ports = append(ports, roadPort{dir: RoadS, road: road})
	}
	if c.X > min(north, south) {
		ports = append(ports, roadPort{dir: RoadW, road: road})
	}
	if c.X < max(north, south) {
		ports = append(ports, roadPort{dir: RoadE, road: road})
	}
	return ports, true
}
