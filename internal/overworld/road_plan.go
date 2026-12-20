package overworld

import (
	"cmp"
	"container/heap"
	"slices"
	"sync"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// 地上を南北に計画区間へ分け、計画区間ごとに道と集落を一度に計画する。帯を貫く幹線を先に敷いて網の始まりにし、区域の門と
// 墜落現場を行き先として、網に近い行き先から順にチャンク単位の経路でつなぐ。区域・墜落現場・集落へは、それぞれの行が指す道の種類で向かう。
// 集落は道に接する空いたチャンクに置く。計画は計画区間の番号と seed の純関数なので、どのチャンクから引いても同じ道と集落になる。

// settlementSiteSalt は集落の置き場所の抽選に混ぜる値
const settlementSiteSalt uint64 = 0xc2b2ae3d27d4eb4f

// 経路探索の費用。曲がるごとに費用を足し、まっすぐな道を好む
const (
	roadStepCost = 1
	roadTurnCost = 2
	// roadForestCost は森のチャンクへ進むときに足す費用。森を回り込む道が2チャンク以上遠回りなら森を突っ切る
	roadForestCost = 2
	// roadLakeCost は湖のチャンクへ進むときに足す費用。湖と区域に囲まれて回り込めない行き先へだけ、湖に堤を通す
	roadLakeCost = 100
)

// portLane は出入り口が縁に沿って通る位置の決め方
type portLane string

const (
	laneCenter   portLane = ""         // 縁の中央。ゼロ値
	laneGate     portLane = "gate"     // 区域の門の通り
	laneEntrance portLane = "entrance" // 隣の集落の施設の玄関
)

// roadPort は道のチャンクの縁を道が越える所。road はそこを通る道の種類の id
type roadPort struct {
	dir  RoadDir
	lane portLane
	road rawschema.EntityID
}

// roadPlan は計画区間1つの計画
type roadPlan struct {
	roads       map[plane.Coord[consts.Chunk]][]roadPort
	settlements map[plane.Coord[consts.Chunk]]RoadDir // 集落と、道のある側
	// reserved は行き先が網につながる所。道が通らなかった所も、門や墜落現場の前を塞がないよう集落と点在ランドマークを置かない
	reserved map[plane.Coord[consts.Chunk]]bool
}

// planKey は計画を覚えておく鍵。raws は表の中身へのポインタで見分けるので、同じ raws の表をその場で書き換えると古い計画を引く。
// raws を変えるときはコピーしてから変える
type planKey struct {
	network    *rawschema.RoadNetwork
	features   *[]rawschema.PointFeature
	districts  *[]rawschema.District
	facilities *[]rawschema.Facility
	regions    *[]rawschema.Region
	runSeed    uint64
	cols       consts.Chunk
	spawnRow   consts.Chunk
	span       consts.Chunk
	wa         gc.WideAreaParams
}

// planCacheLimit を超えて覚えたら全て忘れる。北へ進む1回の遊びで引く計画区間は少ないので、テストで多くの seed を引くときだけ効く
const planCacheLimit = 512

var (
	planMu    sync.Mutex
	planCache = map[planKey]*roadPlan{}
)

// planAt は行 y を持つ計画区間の計画を返す。計画区間ごとに一度だけ計画し、覚えておく
func planAt(raws rawschema.Raws, runSeed uint64, y, cols, spawnRow consts.Chunk, wa gc.WideAreaParams) *roadPlan {
	network, ok := roadNetworkOf(raws)
	if !ok {
		return &roadPlan{}
	}
	key := planKey{network: raws.RoadNetwork, features: raws.PointFeatures, districts: raws.Districts, facilities: raws.Facilities, regions: raws.Regions, runSeed: runSeed, cols: cols, spawnRow: spawnRow, span: plane.FloorDiv(y, consts.Chunk(network.SpanRows)), wa: wa}
	planMu.Lock()
	p, found := planCache[key]
	planMu.Unlock()
	if found {
		return p
	}
	p = planSpan(raws, runSeed, network, key.span, cols, spawnRow, nil, wa)
	planMu.Lock()
	if len(planCache) >= planCacheLimit {
		clear(planCache)
	}
	planCache[key] = p
	planMu.Unlock()
	return p
}

// roadNetworkOf は raw の道の網の表を返す。表が無ければ ok=false
func roadNetworkOf(raws rawschema.Raws) (rawschema.RoadNetwork, bool) {
	if raws.RoadNetwork == nil {
		return rawschema.RoadNetwork{}, false
	}
	return *raws.RoadNetwork, true
}

// roadOr は行き先の行が指す道の種類 road を返す。省いていれば網の幹線の道にする
func roadOr(road *rawschema.EntityID, network rawschema.RoadNetwork) rawschema.EntityID {
	if road == nil {
		return network.Trunk
	}
	return *road
}

// blockedChunk は c が道の通れないチャンクかを返す。区域と墜落現場は持ち主が決まっているので道を通さない。墜落現場は開始チャンクにある
func blockedChunk(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, wa gc.WideAreaParams) bool {
	if c == spawnChunkOf(cols, spawnRow) {
		return true
	}
	_, ok := districtAt(raws, runSeed, c, cols, spawnRow, wa)
	return ok
}

// districtsBetween は絶対チャンク行 top から bottom に掛かる区域を北から順に返す
func districtsBetween(raws rawschema.Raws, runSeed uint64, top, bottom, cols, spawnRow consts.Chunk, wa gc.WideAreaParams) []districtSite {
	var out []districtSite
	q := newSiteFinder(raws, runSeed, cols, spawnRow, wa)
	for i, d := range q.ds {
		spacing := d.spacing
		for ry := plane.FloorDiv(top, spacing) - 1; ry <= plane.FloorDiv(bottom, spacing); ry++ {
			r := q.site(i, ry)
			if r.anchor.Y > bottom || r.anchor.Y+r.h-1 < top {
				continue
			}
			if q.shows(r, i) {
				out = append(out, r)
			}
		}
	}
	slices.SortFunc(out, func(a, b districtSite) int {
		return cmp.Or(cmp.Compare(a.anchor.Y, b.anchor.Y), cmp.Compare(a.anchor.X, b.anchor.X))
	})
	return out
}

// planTerminal は行き先が網につながる所。c は道のチャンクになり、port は行き先の側の出入り口
type planTerminal struct {
	c    plane.Coord[consts.Chunk]
	port roadPort
}

// planNode は道の行き先。terms のどれかが網につながれば、行き先の他の terms も網につながる。road は行き先へ向かう道の種類で、width はその幅
type planNode struct {
	terms []planTerminal
	road  rawschema.EntityID
	width int
}

// roadWidth は道の種類 id の幅を返す。行が無ければ0
func roadWidth(raws rawschema.Raws, id rawschema.EntityID) int {
	if i, ok := roadIndex(raws, id); ok {
		return (*raws.Roads)[i].Width
	}
	return 0
}

// spanGrid は計画する計画区間の範囲と、道の通れないチャンクと、下地の地形
type spanGrid struct {
	top, bottom, cols consts.Chunk
	blocked           map[plane.Coord[consts.Chunk]]bool
	terrain           map[plane.Coord[consts.Chunk]]terrainKind
}

// newSpanGrid は rows 行の計画区間 k の範囲を作り、区域と墜落現場のチャンクと、下地の地形を集める
func newSpanGrid(raws rawschema.Raws, runSeed uint64, k, rows, cols, spawnRow consts.Chunk, wa gc.WideAreaParams) spanGrid {
	g := spanGrid{top: k * rows, bottom: (k+1)*rows - 1, cols: cols, blocked: map[plane.Coord[consts.Chunk]]bool{}, terrain: map[plane.Coord[consts.Chunk]]terrainKind{}}
	for y := g.top; y <= g.bottom; y++ {
		for x := range cols {
			c := plane.Coord[consts.Chunk]{X: x, Y: y}
			g.blocked[c] = blockedChunk(raws, runSeed, c, cols, spawnRow, wa)
			g.terrain[c], _ = terrainAt(raws, runSeed, c, cols, spawnRow, wa)
		}
	}
	return g
}

// stepCost は経路が隣のチャンク c へ進む費用を返す
func (g spanGrid) stepCost(c plane.Coord[consts.Chunk]) int {
	switch g.terrain[c] {
	case terrainForest:
		return roadStepCost + roadForestCost
	case terrainLake:
		return roadStepCost + roadLakeCost
	case terrainOpen:
	}
	return roadStepCost
}

// passable は c が計画区間の中で道の通れるチャンクかを返す
func (g spanGrid) passable(c plane.Coord[consts.Chunk]) bool {
	return c.X >= 0 && c.X < g.cols && c.Y >= g.top && c.Y <= g.bottom && !g.blocked[c]
}

// nodeOf は terms のうち計画区間の中で道の通れるものだけを持つ行き先を返す。1つも無ければ ok=false
func (g spanGrid) nodeOf(terms ...planTerminal) (planNode, bool) {
	var n planNode
	for _, t := range terms {
		if g.passable(t.c) {
			n.terms = append(n.terms, t)
		}
	}
	return n, len(n.terms) > 0
}

// addPort は道のチャンク c に出入り口 p を足す。同じ出入り口は重ねない
func (plan *roadPlan) addPort(c plane.Coord[consts.Chunk], p roadPort) {
	if !slices.Contains(plan.roads[c], p) {
		plan.roads[c] = append(plan.roads[c], p)
	}
}

// planSpan は道の網の表 network の行数で区切った計画区間 k の道と集落を計画する。幹線を敷く、行き先を予約する、経路を1本ずつ足す、
// 集落を置く、の順に計画を書き換える。記録係 rec が nil でなければ段階ごとの写しを残す。墜落現場と区域は計画を書き換えず、
// 写しに見せる種類を足す段階にする
func planSpan(raws rawschema.Raws, runSeed uint64, network rawschema.RoadNetwork, k, cols, spawnRow consts.Chunk, rec *mapRecorder, wa gc.WideAreaParams) *roadPlan {
	plan := &roadPlan{roads: map[plane.Coord[consts.Chunk]][]roadPort{}, settlements: map[plane.Coord[consts.Chunk]]RoadDir{}, reserved: map[plane.Coord[consts.Chunk]]bool{}}
	g := newSpanGrid(raws, runSeed, k, consts.Chunk(network.SpanRows), cols, spawnRow, wa)
	rec.place("crash site", plan, chunkCrashSite)
	rec.place("districts", plan, chunkUrban)
	// 幹線を先に敷き、網の始まりにする。幹線は計画区間の境目をまたいで続くので、計画区間どうしは幹線でつながる
	var start, nodes []planNode
	var trunk planNode
	for y := g.top; y <= g.bottom; y++ {
		for x := range cols {
			c := plane.Coord[consts.Chunk]{X: x, Y: y}
			ports, ok := trunkPorts(raws, runSeed, c, cols, spawnRow, network.Trunk, wa)
			if !ok {
				continue
			}
			for _, p := range ports {
				plan.addPort(c, p)
			}
			trunk.terms = append(trunk.terms, planTerminal{c: c})
		}
	}
	if len(trunk.terms) > 0 {
		start = append(start, trunk)
	}
	rec.snapshot("trunk", plan)
	nodes = append(nodes, districtNodes(raws, runSeed, network, g, spawnRow, wa)...)
	if s := spawnChunkOf(cols, spawnRow); s.Y >= g.top && s.Y <= g.bottom {
		road := roadOr(crashSiteAt(raws, runSeed, s).Road, network)
		if n, ok := g.nodeOf(
			planTerminal{c: plane.Coord[consts.Chunk]{X: s.X, Y: s.Y - 1}, port: roadPort{dir: RoadS, road: road}},
			planTerminal{c: plane.Coord[consts.Chunk]{X: s.X, Y: s.Y + 1}, port: roadPort{dir: RoadN, road: road}},
		); ok {
			n.road, n.width = road, roadWidth(raws, road)
			nodes = append(nodes, n)
		}
	}
	// 幹線を引けない狭い帯では、最初の行き先から網を始める
	if len(start) == 0 && len(nodes) > 0 {
		start, nodes = nodes[:1], nodes[1:]
		for _, t := range start[0].terms {
			plan.addPort(t.c, t.port)
		}
	}
	for _, n := range append(slices.Clone(start), nodes...) {
		for _, t := range n.terms {
			plan.reserved[t.c] = true
		}
	}
	rec.snapshot("destinations", plan)
	connectNodes(plan, g, start, nodes, rec)
	placeSettlements(raws, runSeed, network, plan, g, wa)
	rec.place("settlements", plan, chunkSettlement)
	return plan
}

// districtNodes は門の外のチャンクが計画区間の中にある区域の北と南の門を、それぞれ区域の行が指す道で向かう行き先にする。
// 門ごとに行き先を分けるので、両方の門へ道が届き、区域を抜けて道が続く。計画区間の境目をまたぐ区域は、両方の計画区間から門へ道がつながる
func districtNodes(raws rawschema.Raws, runSeed uint64, network rawschema.RoadNetwork, g spanGrid, spawnRow consts.Chunk, wa gc.WideAreaParams) []planNode {
	cat := zoneCatalogFrom(raws)
	var nodes []planNode
	for _, r := range districtsBetween(raws, runSeed, g.top-1, g.bottom+1, g.cols, spawnRow, wa) {
		north, south := gateColumns(r, lotsOf(raws, cat, r, spawnRow, wa))
		road := roadOr(r.kind.Road, network)
		gates := []planTerminal{{c: plane.Coord[consts.Chunk]{X: south, Y: r.anchor.Y + r.h}, port: roadPort{dir: RoadN, lane: laneGate, road: road}}}
		// 湖に接する区域の北は湖なので、北の門を持たない
		if r.kind.Shore == nil || !*r.kind.Shore {
			gates = append(gates, planTerminal{c: plane.Coord[consts.Chunk]{X: north, Y: r.anchor.Y - 1}, port: roadPort{dir: RoadS, lane: laneGate, road: road}})
		}
		for _, t := range gates {
			if n, ok := g.nodeOf(t); ok {
				n.road, n.width = road, roadWidth(raws, road)
				nodes = append(nodes, n)
			}
		}
	}
	return nodes
}

// connectNodes は網 start に、行き先 nodes を経路でつなぐ。向かう道の幅が広い行き先から順に、同じ幅なら網に近い順につなぐ。
// 広い道を先に敷き終えるので、広い道が狭い道の途中から分かれない。区域の間に隙間を空けるので区域の外はひと続きになり、
// どの行き先にも経路がある前提にする。道の網のつながりのテストが確かめる。前提が崩れて経路の無い行き先は、その幅の行き先だけを
// 諦めて、残りの行き先をつなぎ続ける。記録係 rec には経路を1本足すたびに写しを残す
func connectNodes(plan *roadPlan, g spanGrid, start, nodes []planNode, rec *mapRecorder) {
	// attach は網につながった所。値は、そこを道のチャンクにするときに足す行き先の出入り口
	attach := map[plane.Coord[consts.Chunk]][]roadPort{}
	join := func(n planNode) {
		for _, t := range n.terms {
			attach[t.c] = append(attach[t.c], t.port)
		}
	}
	for _, n := range start {
		join(n)
	}
	step := 0
	for len(nodes) > 0 {
		widest := 0
		for _, n := range nodes {
			widest = max(widest, n.width)
		}
		targets := map[plane.Coord[consts.Chunk]]int{}
		for i, n := range nodes {
			if n.width != widest {
				continue
			}
			for _, t := range n.terms {
				if _, ok := targets[t.c]; !ok {
					targets[t.c] = i
				}
			}
		}
		path := shortestRoad(attach, targets, g)
		if path == nil {
			nodes = slices.DeleteFunc(nodes, func(n planNode) bool { return n.width == widest })
			continue
		}
		end := path[len(path)-1]
		i := targets[end]
		road := nodes[i].road
		// 幹線の行き先は出入り口を持たない。幹線の出入り口は幹線を敷くときに足し終えている
		for _, p := range attach[path[0]] {
			if p.dir != 0 {
				plan.addPort(path[0], p)
			}
		}
		for j := 0; j+1 < len(path); j++ {
			plan.addPort(path[j], roadPort{dir: roadDirToward(path[j], path[j+1]), road: road})
			plan.addPort(path[j+1], roadPort{dir: roadDirToward(path[j+1], path[j]), road: road})
		}
		for _, t := range nodes[i].terms {
			if t.c == end {
				plan.addPort(end, t.port)
			}
		}
		join(nodes[i])
		step++
		rec.road(step, plan)
		for _, c := range path {
			if _, ok := attach[c]; !ok {
				attach[c] = nil
			}
		}
		nodes = slices.Delete(nodes, i, i+1)
	}
}

// placeSettlements は集落の枠ごとに、道のチャンクに接する空いたチャンクから集落を1つ引き、道から集落の側へ、集落の行が指す道の出入り口を足す
func placeSettlements(raws rawschema.Raws, runSeed uint64, network rawschema.RoadNetwork, plan *roadPlan, g spanGrid, wa gc.WideAreaParams) {
	p := placementOf(raws, rawschema.PointFeatureKindSettlement, wa)
	for ry := plane.FloorDiv(g.top, p.Spacing); ry <= plane.FloorDiv(g.bottom, p.Spacing); ry++ {
		type site struct {
			c, road plane.Coord[consts.Chunk]
		}
		// 1つのチャンクは、接する道が何本でも候補に1回だけ入れる。道は roadDirs の順で最初に接するものにする
		var sites []site
		for y := max(ry*p.Spacing, g.top); y <= min((ry+1)*p.Spacing-1, g.bottom); y++ {
			for x := range g.cols {
				c := plane.Coord[consts.Chunk]{X: x, Y: y}
				if _, road := plan.roads[c]; road || g.blocked[c] || plan.reserved[c] || g.terrain[c] == terrainLake {
					continue
				}
				for _, d := range roadDirs {
					n := c.Add(stepOf(d))
					if _, road := plan.roads[n]; road {
						sites = append(sites, site{c: c, road: n})
						break
					}
				}
			}
		}
		if len(sites) == 0 {
			continue
		}
		s := sites[random.Mix2D(runSeed^settlementSiteSalt, ry, 0)%uint64(len(sites))]
		plan.settlements[s.c] = roadDirToward(s.c, s.road)
		road := roadOr(settlementAt(raws, runSeed, s.c, wa).Road, network)
		plan.addPort(s.road, roadPort{dir: roadDirToward(s.road, s.c), lane: laneEntrance, road: road})
	}
}

// roadState は経路探索の状態。曲がる費用を数えるため、来た向きを持つ
type roadState struct {
	c   plane.Coord[consts.Chunk]
	dir RoadDir // 来た向き。0 は出発点
}

type roadItem struct {
	s    roadState
	cost int
	seq  int
}

type roadQueue []roadItem

func (q roadQueue) Len() int { return len(q) }
func (q roadQueue) Less(i, j int) bool {
	return cmp.Or(cmp.Compare(q[i].cost, q[j].cost), cmp.Compare(q[i].seq, q[j].seq)) < 0
}
func (q roadQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *roadQueue) Push(x any) {
	it, ok := x.(roadItem)
	if !ok {
		panic("roadQueue: not a roadItem")
	}
	*q = append(*q, it)
}

func (q *roadQueue) Pop() any {
	old := *q
	it := old[len(old)-1]
	*q = old[:len(old)-1]
	return it
}

// roadDirs は経路が隣へ進む方角を、探索で試す順に並べる
var roadDirs = [4]RoadDir{RoadN, RoadE, RoadS, RoadW}

// stepOf は方角 d の隣への差を返す
func stepOf(d RoadDir) plane.Coord[consts.Chunk] {
	switch d {
	case RoadN:
		return plane.Coord[consts.Chunk]{X: 0, Y: -1}
	case RoadE:
		return plane.Coord[consts.Chunk]{X: 1, Y: 0}
	case RoadS:
		return plane.Coord[consts.Chunk]{X: 0, Y: 1}
	case RoadW:
		return plane.Coord[consts.Chunk]{X: -1, Y: 0}
	}
	panic("stepOf: not a single direction")
}

// shortestRoad は網 from のどれかから行き先 targets のどれかまでの、費用の最も小さい経路を出発点から順に返す。
// g の通れるチャンクだけを通り、森と湖へ進むのは高くつく。経路が無ければ nil
func shortestRoad(from map[plane.Coord[consts.Chunk]][]roadPort, targets map[plane.Coord[consts.Chunk]]int, g spanGrid) []plane.Coord[consts.Chunk] {
	starts := make([]plane.Coord[consts.Chunk], 0, len(from))
	for c := range from {
		starts = append(starts, c)
	}
	slices.SortFunc(starts, func(a, b plane.Coord[consts.Chunk]) int { return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X)) })
	dist := map[roadState]int{}
	prev := map[roadState]roadState{}
	q := &roadQueue{}
	seq := 0
	for _, c := range starts {
		s := roadState{c: c}
		dist[s] = 0
		heap.Push(q, roadItem{s: s, seq: seq})
		seq++
	}
	for q.Len() > 0 {
		it, ok := heap.Pop(q).(roadItem)
		if !ok {
			panic("roadQueue: not a roadItem")
		}
		if it.cost > dist[it.s] {
			continue
		}
		if _, ok := targets[it.s.c]; ok {
			var path []plane.Coord[consts.Chunk]
			for s := it.s; ; s = prev[s] {
				path = append(path, s.c)
				if s.dir == 0 {
					break
				}
			}
			slices.Reverse(path)
			return path
		}
		for _, d := range roadDirs {
			n := it.s.c.Add(stepOf(d))
			if !g.passable(n) {
				continue
			}
			cost := it.cost + g.stepCost(n)
			if it.s.dir != 0 && it.s.dir != d {
				cost += roadTurnCost
			}
			ns := roadState{c: n, dir: d}
			if old, ok := dist[ns]; ok && old <= cost {
				continue
			}
			dist[ns] = cost
			prev[ns] = it.s
			heap.Push(q, roadItem{s: ns, cost: cost, seq: seq})
			seq++
		}
	}
	return nil
}

// roadAt は c が道のチャンクなら出入り口を返す
func roadAt(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, wa gc.WideAreaParams) ([]roadPort, bool) {
	if _, ok := roadNetworkOf(raws); !ok {
		return nil, false
	}
	ports, ok := planAt(raws, runSeed, c.Y, cols, spawnRow, wa).roads[c]
	return ports, ok
}

// settlementFacing は集落 c から見て道のある側を返す。集落でなければ0
func settlementFacing(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, wa gc.WideAreaParams) RoadDir {
	return planAt(raws, runSeed, c.Y, cols, spawnRow, wa).settlements[c]
}
