package overworld

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/maptemplate"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/world/query"
)

// errRoomSizeMismatch は部屋の絵の大きさがチャンクから帯を引いた大きさと一致しないときに返す
var errRoomSizeMismatch = errors.New("room template size does not match the chunk")

// errRoomFacilityNotNorthWater は回せない部屋の絵の施設が、北でない側の湖に接する区画に建つときに返す
var errRoomFacilityNotNorthWater = errors.New("room facility lot faces water on a side other than north")

// buildingLot は区域の中の建物の区画。区域の中の座標 anchor から w×h チャンク広がり、施設を1つ建てる
type buildingLot struct {
	facility string
	anchor   consts.Coord[consts.Chunk]
	w, h     consts.Chunk
	interior rawschema.FacilityInterior
	seed     uint64
	// facesWater なら1棟の絵を左回りに turns 回だけ回し、北の辺を接する湖へ向ける。部屋の絵は回さないので、turns が0でなければ生成で止める
	facesWater bool
	turns      int
}

// lotsOf は区域 r を建物の区画で埋める。左上のチャンクから順に、未割り当てのチャンクの地区で施設を引き、
// 施設の大きさの候補を重みで引く。区画は同じ地区で未割り当てのチャンクだけに収まるまで小さくする。入口のチャンクが湖に接する区画は、その向きを持つ。
// 施設の深さの足切りには、深さの起点の行 spawnRow から測った区域の北の端の危険度を使う。区域の中で足切りを揃えるため、チャンクごとには測らない
func lotsOf(raws rawschema.Raws, cat zoneCatalog, r districtSite, spawnRow consts.Chunk) []buildingLot {
	danger := query.DangerLevelForDepth(consts.NorthDepth(spawnRow, r.anchor.Y))
	// マクロ地図がチャンクごとに毎フレーム呼ぶので、施設の行は写さずに指す
	rows := raw.PtrSlice(raws.Facilities)
	facilities := make(map[string]*rawschema.Facility, len(rows))
	for i := range rows {
		facilities[rows[i].Id] = &rows[i]
	}
	taken := map[consts.Coord[consts.Chunk]]bool{}
	builds := r.buildSet()
	free := func(x, y consts.Chunk, z rawschema.ZoneId) bool {
		c := consts.Coord[consts.Chunk]{X: x, Y: y}
		return x < r.w && y < r.h && !taken[c] && builds[c] && r.zoneAt(c) == z
	}
	fits := func(x, y, w, h consts.Chunk, z rawschema.ZoneId) bool {
		for dy := range h {
			for dx := range w {
				if !free(x+dx, y+dy, z) {
					return false
				}
			}
		}
		return true
	}

	var lots []buildingLot
	place := func(f rawschema.Facility, anchor consts.Coord[consts.Chunk], w, h consts.Chunk) {
		interior := rawschema.FacilityInteriorRooms
		if f.Interior != nil {
			interior = *f.Interior
		}
		for dy := range h {
			for dx := range w {
				taken[anchor.Add(consts.Coord[consts.Chunk]{X: dx, Y: dy})] = true
			}
		}
		lot := buildingLot{facility: f.Id, anchor: anchor, w: w, h: h, interior: interior, seed: consts.Mix2D(r.seed, anchor.X, anchor.Y)}
		if d, ok := r.waterSide(raws, spawnRow, anchor.Add(lot.entrance())); ok {
			lot.facesWater, lot.turns = true, quarterTurnsToward(d)
		}
		lots = append(lots, lot)
	}
	if f, ok := facilities[r.landmark()]; ok {
		if anchor, w, h, ok := landmarkLot(r, *f, fits); ok {
			place(*f, anchor, w, h)
		}
	}
	for y := range r.h {
		for x := range r.w {
			l := consts.Coord[consts.Chunk]{X: x, Y: y}
			if taken[l] || !builds[l] {
				continue
			}
			z := r.zoneAt(l)
			// 施設抽選は建物幾何と別の乱数ストリームにして、片方を変えても他方が動かないようにする。
			// ストリーム識別子 0x1 は施設抽選、0x2 は建物幾何と敵配置。renderUrbanChunk と揃える
			frng := rand.New(rand.NewPCG(consts.Mix2D(r.seed, x, y), 0x1))
			id := rollFacilityInZone(frng, cat, z, r.span(), danger, r.landmark())
			row, ok := facilities[id]
			if !ok {
				// 地区の表は施設の行から作るので、引いた施設は必ず行を持つ
				panic("lotsOf: facility has no row: " + id)
			}
			f := *row
			fps := facilityFootprints(f)
			i, _ := consts.Pick(frng, fps, func(fp rawschema.FacilityFootprint) float64 { return float64(fp.Weight) })
			w, h := consts.Chunk(fps[i].W), consts.Chunk(fps[i].H)
			for !fits(x, y, w, h, z) {
				if w >= h && w > 1 {
					w--
				} else {
					h--
				}
			}
			place(f, l, w, h)
		}
	}
	return lots
}

// landmarkLot は区域の主の施設 f を、施設が建つ地区の真ん中へ置く区画を返す。大きさは候補のうち一番大きい面積から順に、候補が無ければ 1×1 で、
// 地区に収まるものを選ぶ。真ん中に建てられなければ、同じ順の大きさで真ん中に一番近い建てられる区画に置き、同じ近さなら北の、次に西の区画を選ぶ。区域の作りがその地区を割り振らないか、どの大きさの候補も入らなければ置かない
func landmarkLot(r districtSite, f rawschema.Facility, fits func(x, y, w, h consts.Chunk, z rawschema.ZoneId) bool) (consts.Coord[consts.Chunk], consts.Chunk, consts.Chunk, bool) {
	for _, fz := range f.Zones {
		var cells []consts.Coord[consts.Chunk]
		for y := range r.h {
			for x := range r.w {
				if c := (consts.Coord[consts.Chunk]{X: x, Y: y}); r.zoneAt(c) == fz.Zone {
					cells = append(cells, c)
				}
			}
		}
		if len(cells) == 0 {
			continue
		}
		minC, maxC := cells[0], cells[0]
		for _, c := range cells {
			minC = consts.Coord[consts.Chunk]{X: min(minC.X, c.X), Y: min(minC.Y, c.Y)}
			maxC = consts.Coord[consts.Chunk]{X: max(maxC.X, c.X), Y: max(maxC.Y, c.Y)}
		}
		fps := slices.Clone(facilityFootprints(f))
		slices.SortStableFunc(fps, func(a, b rawschema.FacilityFootprint) int { return b.W*b.H - a.W*a.H })
		for _, fp := range fps {
			w, h := consts.Chunk(fp.W), consts.Chunk(fp.H)
			x := minC.X + (maxC.X-minC.X+1-w)/2
			y := minC.Y + (maxC.Y-minC.Y+1-h)/2
			if x >= 0 && y >= 0 && fits(x, y, w, h, fz.Zone) {
				return consts.Coord[consts.Chunk]{X: x, Y: y}, w, h, true
			}
		}
		for _, fp := range fps {
			w, h := consts.Chunk(fp.W), consts.Chunk(fp.H)
			best, bestDist := consts.Coord[consts.Chunk]{}, -1
			for _, c := range cells {
				dx, dy := int(2*c.X+w-1-minC.X-maxC.X), int(2*c.Y+h-1-minC.Y-maxC.Y)
				if d := dx*dx + dy*dy; fits(c.X, c.Y, w, h, fz.Zone) && (bestDist < 0 || d < bestDist) {
					best, bestDist = c, d
				}
			}
			if bestDist >= 0 {
				return best, w, h, true
			}
		}
	}
	return consts.Coord[consts.Chunk]{}, 0, 0, false
}

// builds は区域の中の座標 l に施設を建てるかを返す
func (r districtSite) builds(l consts.Coord[consts.Chunk]) bool {
	return r.buildSet()[l]
}

// buildSet は区域の中で施設を建てる座標の集合を返す。施設の数を絞った層で選ばれなかったチャンクは自然の地面にする。
func (r districtSite) buildSet() map[consts.Coord[consts.Chunk]]bool {
	set := map[consts.Coord[consts.Chunk]]bool{}
	chosen := map[int][]consts.Coord[consts.Chunk]{}
	for y := range r.h {
		for x := range r.w {
			l := consts.Coord[consts.Chunk]{X: x, Y: y}
			i := r.layerAt(l)
			lots := r.kind.Layers[i].Lots
			if lots == nil {
				set[l] = true
				continue
			}
			if _, ok := chosen[i]; !ok {
				chosen[i] = r.lotChunks(i, *lots)
			}
			if slices.Contains(chosen[i], l) {
				set[l] = true
			}
		}
	}
	return set
}

// lotChunks は層 i のチャンクのうち、施設を建てる n チャンクを返す。道の来る南の辺の中央に近い順に選び、同じ近さなら区域の seed で並べる
func (r districtSite) lotChunks(i, n int) []consts.Coord[consts.Chunk] {
	var cs []consts.Coord[consts.Chunk]
	for y := range r.h {
		for x := range r.w {
			if l := (consts.Coord[consts.Chunk]{X: x, Y: y}); r.layerAt(l) == i {
				cs = append(cs, l)
			}
		}
	}
	gate := consts.Coord[consts.Chunk]{X: r.w / 2, Y: r.h - 1}
	dist := func(l consts.Coord[consts.Chunk]) consts.Chunk {
		return max(l.X-gate.X, gate.X-l.X) + gate.Y - l.Y
	}
	slices.SortFunc(cs, func(a, b consts.Coord[consts.Chunk]) int {
		if d := dist(a) - dist(b); d != 0 {
			return int(d)
		}
		return cmp.Compare(consts.Mix2D(r.seed, a.X, a.Y), consts.Mix2D(r.seed, b.X, b.Y))
	})
	return cs[:min(n, len(cs))]
}

// lotAt は builds が真の座標 l を含む区画を返す
func lotAt(lots []buildingLot, l consts.Coord[consts.Chunk]) buildingLot {
	for _, b := range lots {
		if l.X >= b.anchor.X && l.X < b.anchor.X+b.w && l.Y >= b.anchor.Y && l.Y < b.anchor.Y+b.h {
			return b
		}
	}
	panic(fmt.Sprintf("no lot covers %v", l))
}

// entrance は区画の中で入口の扉を開けるチャンクを返す。北の辺の真ん中の列
func (b buildingLot) entrance() consts.Coord[consts.Chunk] {
	return consts.Coord[consts.Chunk]{X: b.w / 2}
}

// roomEdges は区画の中の座標 l のチャンクの、北・東・南・西の辺の種類を返す。区画の外へ向く辺は壁で、
// 北の辺の真ん中の列にだけ入口の扉を開ける。区画の内側の辺は、hall なら吹き抜け、rooms なら迷路の扉か壁
func (b buildingLot) roomEdges(l consts.Coord[consts.Chunk]) [4]maptemplate.EdgeKind {
	var doors map[[2]consts.Coord[consts.Chunk]]bool
	if b.interior == rawschema.FacilityInteriorRooms {
		doors = b.mazeDoors()
	}
	edge := func(d consts.Coord[consts.Chunk]) maptemplate.EdgeKind {
		n := l.Add(d)
		if n.X < 0 || n.Y < 0 || n.X >= b.w || n.Y >= b.h {
			return maptemplate.EdgeWall
		}
		if b.interior == rawschema.FacilityInteriorHall {
			return maptemplate.EdgeOpen
		}
		if doors[edgeKey(l, n)] {
			return maptemplate.EdgeDoor
		}
		return maptemplate.EdgeWall
	}
	edges := [4]maptemplate.EdgeKind{
		edge(consts.Coord[consts.Chunk]{Y: -1}),
		edge(consts.Coord[consts.Chunk]{X: 1}),
		edge(consts.Coord[consts.Chunk]{Y: 1}),
		edge(consts.Coord[consts.Chunk]{X: -1}),
	}
	if l == b.entrance() {
		edges[0] = maptemplate.EdgeDoor
	}
	return edges
}

// mazeDoors は区画の中のチャンクを節にした全域木の辺を返す。入口のチャンクから、区画の seed で順を混ぜた
// 深さ優先でたどる。どの部屋にも入口から扉を通って入れる
func (b buildingLot) mazeDoors() map[[2]consts.Coord[consts.Chunk]]bool {
	rng := rand.New(rand.NewPCG(b.seed, 0x6))
	doors := map[[2]consts.Coord[consts.Chunk]]bool{}
	seen := map[consts.Coord[consts.Chunk]]bool{}
	var visit func(c consts.Coord[consts.Chunk])
	visit = func(c consts.Coord[consts.Chunk]) {
		seen[c] = true
		dirs := []consts.Coord[consts.Chunk]{{Y: -1}, {X: 1}, {Y: 1}, {X: -1}}
		rng.Shuffle(len(dirs), func(i, j int) { dirs[i], dirs[j] = dirs[j], dirs[i] })
		for _, d := range dirs {
			n := c.Add(d)
			if n.X < 0 || n.Y < 0 || n.X >= b.w || n.Y >= b.h || seen[n] {
				continue
			}
			doors[edgeKey(c, n)] = true
			visit(n)
		}
	}
	visit(consts.Coord[consts.Chunk]{X: b.w / 2})
	return doors
}

// roomSteps は区画の中の各チャンクへ、入口のチャンクから建物の中を通ってたどる歩数を返す。rooms は扉の辺だけを、
// hall は内側の全ての辺を通る。入口は0
func (b buildingLot) roomSteps() map[consts.Coord[consts.Chunk]]int {
	var doors map[[2]consts.Coord[consts.Chunk]]bool
	if b.interior == rawschema.FacilityInteriorRooms {
		doors = b.mazeDoors()
	}
	steps := map[consts.Coord[consts.Chunk]]int{b.entrance(): 0}
	queue := []consts.Coord[consts.Chunk]{b.entrance()}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, d := range []consts.Coord[consts.Chunk]{{Y: -1}, {X: 1}, {Y: 1}, {X: -1}} {
			n := c.Add(d)
			if n.X < 0 || n.Y < 0 || n.X >= b.w || n.Y >= b.h {
				continue
			}
			if _, ok := steps[n]; ok {
				continue
			}
			if b.interior == rawschema.FacilityInteriorRooms && !doors[edgeKey(c, n)] {
				continue
			}
			steps[n] = steps[c] + 1
			queue = append(queue, n)
		}
	}
	return steps
}

// lootedChanceAt は区画の中の座標 l のチャンクの収納家具が荒らされている確率を百分率で返す。入口からの歩数を
// 区画の中で一番遠い歩数で割った割合で、施設の lootedChance から innerLootedChance へ線形に近づける。
// innerLootedChance を省いた施設と1チャンクの区画は lootedChance のまま
func (b buildingLot) lootedChanceAt(raws rawschema.Raws, l consts.Coord[consts.Chunk]) (int, error) {
	base, err := raw.FacilityLootedChance(raws, b.facility)
	if err != nil {
		return 0, err
	}
	f, _ := raw.GetFacility(raws, b.facility)
	if f.InnerLootedChance == nil {
		return base, nil
	}
	steps := b.roomSteps()
	farthest := slices.Max(slices.Collect(maps.Values(steps)))
	if farthest == 0 {
		return base, nil
	}
	return base + (int(*f.InnerLootedChance)-base)*steps[l]/farthest, nil
}

// edgeKey は隣り合う2チャンクの辺を、向きに依らない鍵にする
func edgeKey(a, b consts.Coord[consts.Chunk]) [2]consts.Coord[consts.Chunk] {
	if a.Y < b.Y || a.Y == b.Y && a.X < b.X {
		return [2]consts.Coord[consts.Chunk]{a, b}
	}
	return [2]consts.Coord[consts.Chunk]{b, a}
}

// roomChunkCells は区画 b の中の座標 l のチャンクの部屋の絵を引き、北と西の帯と合わせてチャンク全体のマスを組む。
// 帯は区画の外周なら街路、内側なら隣の部屋との繋ぎにする。isTall は高さのある地形かを返す
func roomChunkCells(loader *maptemplate.TemplateLoader, b buildingLot, l consts.Coord[consts.Chunk], chunkW, chunkH consts.Tile, streets streetTiles, bands chunkStreetBands, isTall func(terrain string) bool) ([][]maptemplate.MapCell, error) {
	edges := b.roomEdges(l)
	_, room, err := loader.FacilityRoom(b.facility, edges, consts.Mix2D(b.seed, l.X, l.Y))
	if err != nil {
		return nil, err
	}
	s := int(urbanStreetW)
	w, h := int(chunkW), int(chunkH)
	if len(room) != h-s || len(room[0]) != w-s {
		return nil, fmt.Errorf("facility %q room %dx%d, chunk %dx%d: %w", b.facility, len(room[0]), len(room), w, h, errRoomSizeMismatch)
	}

	// 区画の内側の帯は街路でなく中庭なので、区画の外周の帯だけを街路として塗る
	inner := l.X > 0 && l.Y > 0
	outer := chunkStreetBands{
		north:     bands.north && l.Y == 0,
		west:      bands.west && l.X == 0,
		westNorth: bands.westNorth && !inner,
		northWest: bands.northWest && !inner,
	}
	// court は帯のマスが区画の内側の中庭かを返す。北西の隅は、北と西の両方が同じ区画のチャンクのときだけ中庭になる
	court := func(x, y int) bool {
		return y < s && x >= s && l.Y > 0 || x < s && y >= s && l.X > 0 || x < s && y < s && inner
	}
	cells := make([][]maptemplate.MapCell, h)
	for y := range cells {
		cells[y] = make([]maptemplate.MapCell, w)
		for x := range cells[y] {
			t := streetTerrain(consts.Tile(x), consts.Tile(y), streets, outer)
			// 中庭は歩道も中央線も持たない車道のタイルで塗る
			if court(x, y) && streets.street != "" {
				t = streets.street
			}
			cells[y][x] = maptemplate.MapCell{Terrain: t}
		}
	}
	for y, row := range room {
		copy(cells[y+s][s:], row)
	}
	drawRoomStrips(cells, room, b, l, edges, roomWall(room, isTall))
	return cells, nil
}

// roomWall は部屋の絵の壁の地形を返す。部屋は1種類の壁で組むので、高さのある地形を見つけた最初のものを使う。
// 高さのある地形が無い部屋は wall を返す
func roomWall(room [][]maptemplate.MapCell, isTall func(terrain string) bool) string {
	for _, row := range room {
		for _, c := range row {
			if isTall(c.Terrain) {
				return c.Terrain
			}
		}
	}
	return consts.TileNameWall
}

// drawRoomStrips は区画の内側に面するチャンクの北と西の帯を、隣の部屋との繋ぎとして描く。区画の外周の帯は街路のまま残す。
// 部屋で組む建物の帯は屋根の無い中庭にし、扉の辺だけ床の通路を渡す。中庭は先に敷いた車道のタイルのまま残し、
// 帯の交わる角でつながって扉の通路から入れる。
// 吹き抜けの広間の帯は床にする。
// 帯の壁は部屋の壁の地形 wallTerrain で描く
func drawRoomStrips(cells, room [][]maptemplate.MapCell, b buildingLot, l consts.Coord[consts.Chunk], edges [4]maptemplate.EdgeKind, wallTerrain string) {
	s := int(urbanStreetW)
	h, w := len(cells), len(cells[0])
	wall := maptemplate.MapCell{Terrain: wallTerrain}
	floor := func(x, y int) maptemplate.MapCell { return maptemplate.MapCell{Terrain: room[y][x].Terrain} }
	mid := (w - s) / 2

	// 帯の端が区画の外に面していれば壁にして、中庭や吹き抜けの帯から建物の外へ抜けないようにする
	northEnd := func(x int) bool { return l.X == 0 && x == s || l.X == b.w-1 && x == w-1 }
	westEnd := func(y int) bool { return l.Y == 0 && y == s || l.Y == b.h-1 && y == h-1 }
	// 中庭のマスは先に敷いた車道のタイルのまま触らない
	put := func(x, y int, k stripKind, at maptemplate.MapCell) {
		switch k {
		case stripFloor:
			cells[y][x] = at
		case stripWall:
			cells[y][x] = wall
		case stripCourt:
		}
	}
	if l.Y > 0 {
		for y := range s {
			for x := s; x < w; x++ {
				put(x, y, stripCellKind(edges[0], x-s, mid, northEnd(x)), floor(x-s, 0))
			}
		}
	}
	if l.X > 0 {
		for y := s; y < h; y++ {
			for x := range s {
				put(x, y, stripCellKind(edges[3], y-s, mid, westEnd(y)), floor(0, y-s))
			}
		}
	}
	if l.X > 0 && l.Y > 0 && b.interior == rawschema.FacilityInteriorHall {
		for y := range s {
			for x := range s {
				cells[y][x] = floor(0, 0)
			}
		}
	}
}

// stripKind は部屋の間の帯の1マスの描き方
type stripKind int

const (
	// stripFloor は部屋の床でつなぐ
	stripFloor stripKind = iota
	// stripWall は壁で塞ぐ
	stripWall
	// stripCourt は屋根の無い中庭として車道のタイルのまま残す
	stripCourt
)

// stripCellKind は辺の種類 kind の帯で、辺に沿った位置 i のマスの描き方を返す。
// 区画の外に面する端 end は壁にする。扉は真ん中の2マスを床の通路にし、残りは中庭にする。
// 吹き抜けは端を除く全てを床にし、壁の辺は全てを中庭にする
func stripCellKind(kind maptemplate.EdgeKind, i, mid int, end bool) stripKind {
	if end {
		return stripWall
	}
	switch kind {
	case maptemplate.EdgeOpen:
		return stripFloor
	case maptemplate.EdgeDoor:
		if i == mid-1 || i == mid {
			return stripFloor
		}
		return stripCourt
	case maptemplate.EdgeWall:
		return stripCourt
	}
	return stripCourt
}

// facilityFootprints は施設 f の大きさの候補を返す。行が候補を省けば1チャンクの1つだけにする
func facilityFootprints(f rawschema.Facility) []rawschema.FacilityFootprint {
	if fps := raw.PtrSlice(f.Footprints); len(fps) > 0 {
		return fps
	}
	return []rawschema.FacilityFootprint{{W: 1, H: 1, Weight: 1}}
}
