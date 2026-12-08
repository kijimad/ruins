package overworld

import (
	"fmt"
	"math/rand/v2"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/maptemplate"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// 区域の各チャンクは、自分の建物を区域の seed と区域の中の座標から独立に決める。
// 街路は各チャンクの北辺・西辺に敷き、隣接チャンクと連続して格子状の街並みになる。
const urbanStreetW consts.Tile = 10 // チャンクの北辺・西辺の街路の幅。車道 6 と両側の歩道 2

// urbanFeature は市街地の feature 実装。
type urbanFeature struct{}

// urbanEnemyTableFor は施設行の enemyTable が指す敵テーブルを返す。
func urbanEnemyTableFor(raws rawschema.Raws, fac string) (rawschema.EnemyTable, error) {
	f, ok := raw.GetFacility(raws, fac)
	if !ok {
		return rawschema.EnemyTable{}, fmt.Errorf("urban enemy table: facility %q not found", fac)
	}
	et, err := raw.GetEnemyTable(raws, f.EnemyTable)
	if err != nil {
		return rawschema.EnemyTable{}, fmt.Errorf("urban enemy table for facility %q: %w", fac, err)
	}
	return et, nil
}

// facilityWeight は施設の抽選重みと、規模と深さの足切り
type facilityWeight struct {
	kind      string
	weight    int
	minSpan   consts.Chunk
	minDanger consts.Danger
}

// zoneCatalog は地区ごとの施設抽選重み。
type zoneCatalog map[rawschema.ZoneId][]facilityWeight

// zoneCatalogFrom は facilities 行から地区ごとの施設抽選重みを導出する。
func zoneCatalogFrom(raws rawschema.Raws) zoneCatalog {
	cat := make(zoneCatalog)
	for _, f := range raw.PtrSlice(raws.Facilities) {
		for _, z := range f.Zones {
			minDanger := consts.MinDanger
			if z.MinDanger != nil {
				minDanger = consts.Danger(*z.MinDanger)
			}
			cat[z.Zone] = append(cat[z.Zone], facilityWeight{kind: f.Id, weight: int(z.Weight), minSpan: consts.Chunk(z.MinSpan), minDanger: minDanger})
		}
	}
	return cat
}

// zoneChoiceShift は層の候補から地区を選ぶ、区域の seed のビットの位置
const zoneChoiceShift = 32

// zoneAt は区域の中の座標 l の地区を返す。並べ方で層を決め、層の候補から区域の seed で1つ選ぶ
func (r districtSite) zoneAt(l consts.Coord[consts.Chunk]) rawschema.ZoneId {
	zones := r.kind.Layers[r.layerAt(l)].Zones
	return zones[(r.seed>>zoneChoiceShift)%uint64(len(zones))]
}

// scatterAt は区域の中の座標 l の層が撒く散布の種類を返す。区域の中の座標だけで呼ぶ
func (r districtSite) scatterAt(l consts.Coord[consts.Chunk]) *rawschema.EntityID {
	return r.kind.Layers[r.layerAt(l)].Scatter
}

// layerAt は区域の中の座標 l が属する層の添字を、区域の並べ方に従って返す
func (r districtSite) layerAt(l consts.Coord[consts.Chunk]) int {
	switch r.kind.Pattern {
	case rawschema.DistrictPatternRings:
		if inCore(l.X, l.Y, r.w, r.h) {
			return raw.RingsCoreLayer
		}
		return 0
	case rawschema.DistrictPatternRows:
		return rowsLayer(r.kind.Layers, l.Y, r.h)
	}
	return 0
}

// inCore は区域の中の座標が中心の層に入るかを返す。中心からの2倍座標のチェビシェフ距離が、短い辺から3を引いた値以下なら中心
func inCore(lx, ly, cw, ch consts.Chunk) bool {
	dx := int(lx)*2 - int(cw-1)
	dy := int(ly)*2 - int(ch-1)
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	return max(dx, dy) <= int(min(cw, ch))-3
}

// rowsLayer は高さ ch の区域の行 ly が属する層の添字を返す。行の数を省いた層より前の層は南の端から、
// 後ろの層は北の端から順に行を占め、残りの行を行の数を省いた層が占める
func rowsLayer(layers []rawschema.DistrictLayer, ly, ch consts.Chunk) int {
	rest := slices.IndexFunc(layers, func(l rawschema.DistrictLayer) bool { return l.Rows == nil })
	fromSouth := int(ch - 1 - ly)
	for i := range rest {
		if fromSouth < *layers[i].Rows {
			return i
		}
		fromSouth -= *layers[i].Rows
	}
	fromNorth := int(ly)
	for i := len(layers) - 1; i > rest; i-- {
		if fromNorth < *layers[i].Rows {
			return i
		}
		fromNorth -= *layers[i].Rows
	}
	return rest
}

// rollFacilityInZone は地区の重み表から、規模 span と危険度 danger の足切りを通った施設 id を重みで抽選する。exclude の施設は引かない
func rollFacilityInZone(rng *rand.Rand, cat zoneCatalog, z rawschema.ZoneId, span consts.Chunk, danger consts.Danger, exclude string) string {
	zc := cat[z]
	i, ok := consts.Pick(rng, zc, func(f facilityWeight) float64 {
		if span < f.minSpan || danger < f.minDanger || f.kind == exclude {
			return 0
		}
		return float64(f.weight)
	})
	if !ok {
		// 一番小さく浅い区域でも各地区に建てられる基本施設があることを raw の検証が保証する
		panic("rollFacilityInZone: zone has no facility within span and danger")
	}
	return zc[i].kind
}

// urbanFacilityAt は区域 r の中のチャンク c の記号の id を返す。施設を建てるチャンクは施設 id で、地図表示と生成の両方が使う。
// 施設を建てない自然の地面のチャンクは空を返す
func urbanFacilityAt(raws rawschema.Raws, cat zoneCatalog, r districtSite, c consts.Coord[consts.Chunk], spawnRow consts.Chunk) string {
	if !r.builds(r.local(c)) {
		return ""
	}
	return lotAt(lotsOf(raws, cat, r, spawnRow), r.local(c)).facility
}

// place は c が市街地の建物チャンクなら自分の建物を描く。各チャンクは自己完結するので
// 生成順に依存しない。
func (urbanFeature) place(world w.World, runSeed uint64, c consts.Coord[consts.Chunk], cols consts.Chunk, g chunkGeom) error {
	raws := world.Resources.RawMaster
	r, ok := districtAt(raws, runSeed, c, cols, spawnRowOf(world))
	if !ok {
		return nil
	}
	l := r.local(c)
	if !r.builds(l) {
		return nil
	}
	lots := lotsOf(raws, zoneCatalogFrom(raws), r, spawnRowOf(world))
	lot := lotAt(lots, l)
	var fence []consts.Coord[consts.Tile]
	fenceProp := ""
	if r.kind.Fence != nil {
		north, south := gateColumns(r, lots)
		fence = districtFence(r, l, g.chunkW, g.chunkH, north-r.anchor.X, south-r.anchor.X)
		fenceProp = *r.kind.Fence
	}
	enemies, err := consts.ParseDice(r.kind.StreetEnemies)
	if err != nil {
		return fmt.Errorf("district %q street enemies: %w", r.kind.Id, err)
	}
	bands := streetsOf(r, lots).chunkBands(l)
	streets := streetTilesOf(r.kind)
	if r.kind.TallLandmark != nil && l == r.tallLandmarkChunk() {
		streets.tallLandmark = *r.kind.TallLandmark
	}
	return renderUrbanChunk(world, g, consts.Mix2D(r.seed, l.X, l.Y), enemies, lot, l.Sub(lot.anchor), urbanDangerAt(world, c), fence, fenceProp, streets, bands)
}

// tallLandmarkChunk は区域の背の高い構造物を置くチャンクを返す。区域の真ん中に一番近い、建物を建てるチャンク。
// 距離が同じなら北、次に西を先にする
func (r districtSite) tallLandmarkChunk() consts.Coord[consts.Chunk] {
	center := consts.Coord[consts.Chunk]{X: r.w / 2, Y: r.h / 2}
	best, bestD := center, consts.Chunk(-1)
	builds := r.buildSet()
	for y := range r.h {
		for x := range r.w {
			l := consts.Coord[consts.Chunk]{X: x, Y: y}
			if !builds[l] {
				continue
			}
			d := max(l.X-center.X, center.X-l.X) + max(l.Y-center.Y, center.Y-l.Y)
			if bestD < 0 || d < bestD {
				best, bestD = l, d
			}
		}
	}
	return best
}

// gateColumns は区域 r の北と南の門の絶対チャンク列を、区域を埋めた区画 lots から返す。塀の門と、道の計画が道をつなぐ所に使う。
// 真ん中の列を覆う区画の西の端の列で、区画の西の帯は街路なので、門から区域の中の街路へ入れる
func gateColumns(r districtSite, lots []buildingLot) (north, south consts.Chunk) {
	column := func(y consts.Chunk) consts.Chunk {
		l := consts.Coord[consts.Chunk]{X: r.w / 2, Y: y}
		// 自然の地面は区画を持たないので真ん中の列を門にする
		if !r.builds(l) {
			return r.anchor.X + l.X
		}
		return r.anchor.X + lotAt(lots, l).anchor.X
	}
	return column(0), column(r.h - 1)
}

// districtFence は区域の中のチャンク l に置く塀のマスを、チャンク内の座標で返す。塀は区域の外周を巡り、
// 区域の中の列 northGate と southGate の北と南の端に、街路の幅だけ門を開ける。東と南の辺には街路が無いので、
// 建物の区画の外側の1列に置く
func districtFence(r districtSite, l consts.Coord[consts.Chunk], chunkW, chunkH consts.Tile, northGate, southGate consts.Chunk) []consts.Coord[consts.Tile] {
	northOpen := l.X == northGate && l.Y == 0
	southOpen := l.X == southGate && l.Y == r.h-1
	var out []consts.Coord[consts.Tile]
	add := func(x, y consts.Tile) {
		if ((northOpen && y == 0) || (southOpen && y == chunkH-1)) && x < urbanStreetW {
			return
		}
		out = append(out, consts.Coord[consts.Tile]{X: x, Y: y})
	}
	for y := range chunkH {
		for x := range chunkW {
			west := x == 0 && l.X == 0
			east := x == chunkW-1 && l.X == r.w-1
			north := y == 0 && l.Y == 0
			south := y == chunkH-1 && l.Y == r.h-1
			if west || east || north || south {
				add(x, y)
			}
		}
	}
	return out
}

// urbanDangerAt はチャンクの敵抽選に使う危険度を返す。北進度(空間)と日数(時間)の高い方。
// c.Y は絶対チャンク行なので consts.NorthDepth へそのまま渡せ、生成の再訪一致を壊さない。
func urbanDangerAt(world w.World, c consts.Coord[consts.Chunk]) consts.Danger {
	danger := query.DangerLevelAt(world)
	if sb := query.GetSeamlessBand(world); sb != nil {
		if d := query.DangerLevelForDepth(consts.NorthDepth(sb.SpawnChunkY(), c.Y)); d > danger {
			danger = d
		}
	}
	return danger
}

// renderUrbanChunk は1チャンクに街路と施設の絵と塀を置き、街路に enemies 体の敵を湧かせる。塀はチャンク内の座標と家具 fenceProp で受ける。
// bands はチャンクの北西の隅に集まる帯のうち街路のもの
func renderUrbanChunk(world w.World, g chunkGeom, seed uint64, enemies consts.Dice, lot buildingLot, l consts.Coord[consts.Chunk], danger consts.Danger, fence []consts.Coord[consts.Tile], fenceProp string, streets streetTiles, bands chunkStreetBands) error {
	// ストリーム識別子 0x2 は建物幾何と敵配置。施設抽選の 0x1、施設の絵の 0x3 と分けて相互干渉を避ける
	rng := rand.New(rand.NewPCG(seed, 0x2))
	loader, err := maptemplate.FacilityTemplates()
	if err != nil {
		return fmt.Errorf("failed to load facility templates: %w", err)
	}
	cells, origin, err := planUrbanChunk(world.Resources.RawMaster, loader, lot, l, g.chunkW, g.chunkH, seed, rng, streets, bands)
	if err != nil {
		return err
	}
	if origin != 0 && streets.street != "" {
		if err := drawUrbanStreets(world, g, streets, bands); err != nil {
			return err
		}
	}
	looted, err := lot.lootedChanceAt(world.Resources.RawMaster, l)
	if err != nil {
		return err
	}
	isWall, occupied, err := spawnFacilityLooted(world, g, cells, origin, origin, lot.facility, danger, seed, looted)
	if err != nil {
		return err
	}
	fac := lot.facility
	for _, p := range fence {
		pos := consts.Coord[consts.Tile]{X: g.offsetX + p.X, Y: g.offsetY + p.Y}
		occupied[pos] = true
		// 建物の外壁が敷地の外周に来れば、外壁を塀の代わりにする
		if isWall(p.X, p.Y) || g.tiles.hasProp(pos) {
			continue
		}
		e, err := lifecycle.SpawnProp(world, fenceProp, pos.X, pos.Y)
		if err != nil {
			return fmt.Errorf("failed to place district fence at %d,%d: %w", pos.X, pos.Y, err)
		}
		g.tiles.addProp(e, pos)
	}
	if err := placeTallLandmark(world, g, streets, occupied); err != nil {
		return err
	}
	if err := scatterStreetDecor(world, g, seed, streets, bands, occupied); err != nil {
		return err
	}
	return spawnUrbanEnemies(world, g, rng, enemies, fac, danger, isWall, occupied)
}

// placeTallLandmark は streets.tallLandmark の背の高い構造物を、チャンクの北西の帯の内側の角、つまり建物の
// 北西の角の外へ置く。車道の真ん中を塞がないよう、帯の縁のマスにする。置物があれば置かない
func placeTallLandmark(world w.World, g chunkGeom, streets streetTiles, occupied map[consts.Coord[consts.Tile]]bool) error {
	if streets.tallLandmark == "" {
		return nil
	}
	pos := consts.Coord[consts.Tile]{X: g.offsetX + urbanStreetW - 1, Y: g.offsetY + urbanStreetW - 1}
	if g.tiles.hasProp(pos) {
		return nil
	}
	e, err := lifecycle.SpawnProp(world, streets.tallLandmark, pos.X, pos.Y)
	if err != nil {
		return fmt.Errorf("failed to place tall landmark at %d,%d: %w", pos.X, pos.Y, err)
	}
	g.tiles.addProp(e, pos)
	occupied[pos] = true
	return nil
}

// scatterStreetDecor はチャンクの街路の帯の歩道のマスに、区域の飾りの置物を割合 decorDensity で散らす。置物のあるマスには
// 置かない。置いたマスは occupied に足し、後段の街路の敵が飾りの上に湧かないようにする
func scatterStreetDecor(world w.World, g chunkGeom, seed uint64, streets streetTiles, bands chunkStreetBands, occupied map[consts.Coord[consts.Tile]]bool) error {
	if streets.sidewalk == "" || len(streets.decor) == 0 {
		return nil
	}
	// ストリーム識別子 0x7 は街路の飾り。ほかのストリームと分け、飾りを足しても建物や敵の引きを変えない
	rng := rand.New(rand.NewPCG(seed, 0x7))
	for ly := range g.chunkH {
		for lx := range g.chunkW {
			if lx >= urbanStreetW && ly >= urbanStreetW {
				continue
			}
			if streetTerrain(lx, ly, streets, bands) != streets.sidewalk || rng.Float64() >= streets.decorDensity {
				continue
			}
			pos := consts.Coord[consts.Tile]{X: g.offsetX + lx, Y: g.offsetY + ly}
			if g.tiles.hasProp(pos) {
				continue
			}
			i, ok := consts.Pick(rng, streets.decor, func(d rawschema.StreetDecor) float64 { return float64(d.Weight) })
			if !ok {
				return nil
			}
			e, err := lifecycle.SpawnProp(world, streets.decor[i].Prop, pos.X, pos.Y)
			if err != nil {
				return fmt.Errorf("failed to place street decor at %d,%d: %w", pos.X, pos.Y, err)
			}
			g.tiles.addProp(e, pos)
			occupied[pos] = true
		}
	}
	return nil
}

// planUrbanChunk は区画 lot の中の座標 l のチャンクに置くマスと、マスを置くチャンク内の原点を返す。部屋の絵を持つ施設は
// 部屋と帯でチャンク全体を組み、それ以外は街路の帯の内側に1棟の絵を置く。厚い壁の塊の内側は虚空にする
func planUrbanChunk(raws rawschema.Raws, loader *maptemplate.TemplateLoader, lot buildingLot, l consts.Coord[consts.Chunk], chunkW, chunkH consts.Tile, seed uint64, rng *rand.Rand, streets streetTiles, bands chunkStreetBands) ([][]maptemplate.MapCell, consts.Tile, error) {
	isTall, blocks := tileIsTall(raws), tileBlocksPass(raws)
	if loader.HasRooms(lot.facility) {
		if lot.facesWater && lot.turns != 0 {
			return nil, 0, fmt.Errorf("facility %q faces water with %d turns: %w", lot.facility, lot.turns, errRoomFacilityNotNorthWater)
		}
		cells, err := roomChunkCells(loader, lot, l, chunkW, chunkH, streets, bands, isTall)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to plan facility %q room: %w", lot.facility, err)
		}
		// 区画の東と南の外だけが隣の区画の街路で、ほかの外は隣の部屋の壁か帯
		w, h := int(chunkW), int(chunkH)
		voidEnclosedTall(cells, blocks, isTall, func(x, y int) bool {
			return x >= w && l.X == lot.w-1 || y >= h && l.Y == lot.h-1
		})
		return cells, 0, nil
	}
	artSeed := rand.New(rand.NewPCG(seed, 0x3)).Uint64()
	var cells [][]maptemplate.MapCell
	var err error
	if lot.facesWater {
		cells, err = planFacilityTurned(loader, lot.facility, artSeed, rng, lot.turns)
	} else {
		cells, err = planFacility(loader, lot.facility, artSeed, rng)
	}
	if err != nil {
		return nil, 0, fmt.Errorf("failed to plan facility %q: %w", lot.facility, err)
	}
	// 1棟の絵は街路の帯に囲まれるので、絵の外は通れるものとして数える
	voidEnclosedTall(cells, blocks, isTall, func(int, int) bool { return true })
	return cells, urbanStreetW, nil
}

// facilityArtCenter は施設の絵の真ん中をチャンクの中の座標で返す。絵は北と西の街路の帯の内側に置くので、帯の分だけ南東にずれる
func facilityArtCenter(chunkW, chunkH consts.Tile) consts.Coord[consts.Tile] {
	return consts.Coord[consts.Tile]{X: urbanStreetW + (chunkW-urbanStreetW)/2, Y: urbanStreetW + (chunkH-urbanStreetW)/2}
}

// drawUrbanStreets はチャンクの北辺と西辺の帯のうち、街路の帯を描く。建物区画のタイルは建物の生成が描くので触らない
func drawUrbanStreets(world w.World, g chunkGeom, streets streetTiles, bands chunkStreetBands) error {
	tiles := g.tiles.get()
	for ly := range g.chunkH {
		for lx := range g.chunkW {
			if lx >= urbanStreetW && ly >= urbanStreetW {
				continue
			}
			t := streetTerrain(lx, ly, streets, bands)
			if t == maptemplate.GroundTerrain {
				continue
			}
			if _, err := replaceTile(world, tiles, consts.Coord[consts.Tile]{X: g.offsetX + lx, Y: g.offsetY + ly}, t); err != nil {
				return fmt.Errorf("failed to place urban street (x=%d, y=%d): %w", g.offsetX+lx, g.offsetY+ly, err)
			}
		}
	}
	return nil
}

// streetTiles は区域の街路に置くタイル。street が空なら街路を引かず、verge が空なら植え込みを置かず、
// sidewalk が空なら歩道を描かず、centerLine が空なら車道の中央線を引かない
type streetTiles struct {
	street     string
	verge      string
	sidewalk   string
	sidewalkW  consts.Tile           // 片側の歩道の幅
	centerLine [numDirections]string // 北、東、南、西の辺に線を引いたタイル
	// decor は歩道に散らす飾りの置物と重み。decorDensity は歩道のマスのうち飾りを置く割合
	decor        []rawschema.StreetDecor
	decorDensity float64
	// tallLandmark はこのチャンクに置く背の高い構造物の置物。空なら置かない
	tallLandmark string
}

// streetTilesOf は区域の行から街路に置くタイルを組む
func streetTilesOf(d *rawschema.District) streetTiles {
	var s streetTiles
	if d.Street != nil {
		s.street = *d.Street
	}
	if d.Verge != nil {
		s.verge = *d.Verge
	}
	s.sidewalk, s.sidewalkW = sidewalkOf(d.Sidewalk)
	s.centerLine = centerLineTiles(d.CenterLine)
	if d.StreetDecor != nil && d.StreetDecorDensity != nil {
		s.decor, s.decorDensity = *d.StreetDecor, *d.StreetDecorDensity
	}
	return s
}

// sidewalkOf は歩道の行からタイルと片側の幅を返す。省いた行は歩道を描かない空にする
func sidewalkOf(w *rawschema.Sidewalk) (string, consts.Tile) {
	if w == nil {
		return "", 0
	}
	return w.Tile, consts.Tile(w.Width)
}

// centerLineTiles は中央線の4枚を streetTiles.centerLine の並びに写す。省いた行は線を引かない空にする
func centerLineTiles(c *rawschema.StreetCenterLine) [numDirections]string {
	if c == nil {
		return [numDirections]string{}
	}
	return [numDirections]string{c.North, c.East, c.South, c.West}
}

// streetTerrain は帯のマス (x, y) に置くタイルを返す。街路を引かない区域と、街路でない帯は下地を残す予約語を返す。
// 北の帯は y、西の帯は x の、帯を横切る位置で塗り分ける。北西の隅は、東西の帯と南北の帯の両方が来れば交差点にし、
// 片方だけが来ればその帯を延ばす
func streetTerrain(x, y consts.Tile, s streetTiles, b chunkStreetBands) string {
	if s.street == "" {
		// 街路を引かない区域は、部屋の絵の帯も下地の地面のまま残す
		return maptemplate.GroundTerrain
	}
	inNorth, inWest := y < urbanStreetW, x < urbanStreetW
	ew := inNorth && (b.north && !inWest || inWest && (b.north || b.westNorth))
	ns := inWest && (b.west && !inNorth || inNorth && (b.west || b.northWest))
	c := streetCross{acrossEW: -1, acrossNS: -1, open: [numDirections]bool{b.northWest, b.north, b.west, b.westNorth}}
	if ew {
		c.acrossEW = y
	}
	if ns {
		c.acrossNS = x
	}
	if !ew && !ns {
		return maptemplate.GroundTerrain
	}
	return crossTerrain(c, urbanStreetW, s)
}

// streetCross は街路や道のマスが、東西に延びる帯と南北に延びる帯のそれぞれで、帯を横切る何列目に当たるか。
// 当たらない帯は -1。open は両方の帯に当たる交わりの四角から、北・東・南・西のどちらへ道が続くか
type streetCross struct {
	acrossEW consts.Tile // 東西に延びる帯の、北から数えた位置
	acrossNS consts.Tile // 南北に延びる帯の、西から数えた位置
	open     [numDirections]bool
}

// crossTerrain は幅 width の帯のマス c に置くタイルを返す。両方の帯に当たる交わりの四角では、道の続かない側の縁を
// まっすぐな帯の縁と同じく植え込みと歩道で塗る。曲がり角や丁字路で、道の無い側に歩道が回り込む。
// 道の続く2つの側に挟まれた隅は歩道にし、残りを中央線の無い車道にする
func crossTerrain(c streetCross, width consts.Tile, s streetTiles) string {
	switch {
	case c.acrossEW >= 0 && c.acrossNS >= 0:
		edge := consts.Tile(0)
		if s.sidewalk != "" {
			edge = s.sidewalkW
		}
		if s.verge != "" {
			edge = max(edge, 1)
		}
		if !c.open[dirNorth] && c.acrossEW < edge || !c.open[dirSouth] && c.acrossEW >= width-edge {
			return streetBandTerrain(c.acrossEW, width, s, dirSouth, dirNorth)
		}
		if !c.open[dirWest] && c.acrossNS < edge || !c.open[dirEast] && c.acrossNS >= width-edge {
			return streetBandTerrain(c.acrossNS, width, s, dirEast, dirWest)
		}
		if s.sidewalk != "" && sidewalkAt(c.acrossEW, width, s.sidewalkW) && sidewalkAt(c.acrossNS, width, s.sidewalkW) {
			return s.sidewalk
		}
		return s.street
	case c.acrossEW >= 0:
		return streetBandTerrain(c.acrossEW, width, s, dirSouth, dirNorth)
	}
	return streetBandTerrain(c.acrossNS, width, s, dirEast, dirWest)
}

// direction は辺の向き。北から時計回りに並べ、streetTiles.centerLine の添字に使う
type direction int

const (
	dirNorth direction = iota
	dirEast
	dirSouth
	dirWest
	numDirections
)

// sidewalkAt は幅 width の帯を横切る位置 pos が、片側の幅 sw の歩道に入るかを返す
func sidewalkAt(pos, width, sw consts.Tile) bool {
	return pos < sw || pos >= width-sw
}

// streetBandTerrain は幅 width の帯を横切る位置 pos のマスのタイルを返す。両端は植え込みか歩道、その内側は歩道、
// 真ん中の境を挟む2列は中央線、残りは車道にする。nearLine は真ん中より手前の列が線を引く辺、farLine は奥の列が線を引く辺
func streetBandTerrain(pos, width consts.Tile, s streetTiles, nearLine, farLine direction) string {
	switch {
	case (pos == 0 || pos == width-1) && s.verge != "":
		return s.verge
	case s.sidewalk != "" && sidewalkAt(pos, width, s.sidewalkW):
		return s.sidewalk
	case pos == width/2-1 && s.centerLine[nearLine] != "":
		return s.centerLine[nearLine]
	case pos == width/2 && s.centerLine[farLine] != "":
		return s.centerLine[farLine]
	}
	return s.street
}

// spawnUrbanEnemies はチャンクに敵を enemies 体湧かせる。種類は敵テーブルから危険度で重み抽選する。
// 壁マスに埋まる位置は避ける。危険度は呼び出し側が北進度と日数から決める。
func spawnUrbanEnemies(world w.World, g chunkGeom, rng *rand.Rand, enemies consts.Dice, fac string, danger consts.Danger, isWall func(lx, ly consts.Tile) bool, occupied map[consts.Coord[consts.Tile]]bool) error {
	enemyTable, err := urbanEnemyTableFor(world.Resources.RawMaster, fac)
	if err != nil {
		return fmt.Errorf("failed to get urban enemy table: %w", err)
	}
	// 敵種別は危険度でフィルタし、北へ進むほど・日が進むほど強敵が出る。
	count := enemies.Roll(rng)
	for range count {
		enemyName, err := raw.SelectEnemyByWeight(enemyTable, rng, int(danger))
		if err != nil {
			return fmt.Errorf("failed to select urban enemy: %w", err)
		}
		if enemyName == "" {
			continue // 危険度帯に該当する敵がいなければこの1体は諦める
		}
		// 敵は街路に湧かせ、建物の footprint と壁の上は避ける。占有は footprint 全域に及ぶので、一度引いて
		// 塞がっていたら目標数を満たすよう空きが出るまで位置を引き直す。試行を尽くしても空かなければその
		// 1体は諦める。抽選順は固定なので同じ seed なら同じ結果になる
		for range urbanSpawnTries {
			lx := consts.Tile(rng.IntN(int(g.chunkW)))
			ly := consts.Tile(rng.IntN(int(g.chunkH)))
			pos := consts.Coord[consts.Tile]{X: g.offsetX + lx, Y: g.offsetY + ly}
			if isWall(lx, ly) || occupied[pos] {
				continue
			}
			if _, err := lifecycle.SpawnEnemy(world, pos, enemyName); err != nil {
				return fmt.Errorf("failed to place urban enemy: %w", err)
			}
			break
		}
	}
	return nil
}

// urbanSpawnTries は敵1体あたり街路の空きタイルを探す最大試行数。建物が footprint 全域を占有し有効タイルが
// 減るので、数回の引き直しで目標数をほぼ満たせるだけの余裕を持たせる。
const urbanSpawnTries = 24

// tileIndex はチャンク生成中に地物が共有するタイルと置物の座標引き索引。地物が壁や道を置換するときと、置物を重ねないか
// 確かめるときに使う。どちらも最初に必要とした地物が範囲を1度だけ走査して作り、以降の地物は再利用する。置物の索引は
// hasProp を呼ぶ地物が無いチャンクでは作られず、addProp も何もしない。replaceTile が置換後の実体を書き戻し、地物が置いた
// 置物を addProp が書き足すので、地物をまたいでも索引は実状態を映し続ける
type tileIndex struct {
	world    w.World
	loX, hiX consts.Tile
	tiles    map[gc.GridElement]ecs.Entity
	props    map[consts.Coord[consts.Tile]]bool
}

// get はタイルの索引を返す。未構築なら、最初に呼んだ地物が範囲を走査して作る
func (ix *tileIndex) get() map[gc.GridElement]ecs.Entity {
	if ix.tiles == nil {
		ix.tiles = tileEntitiesInRange(ix.world, ix.loX, ix.hiX)
	}
	return ix.tiles
}

// hasProp は pos に置物があるかを返す
func (ix *tileIndex) hasProp(pos consts.Coord[consts.Tile]) bool {
	if ix.props == nil {
		ix.props = map[consts.Coord[consts.Tile]]bool{}
		q := query.ActiveFilter2[gc.GridElement, gc.Prop](ix.world).Query()
		for q.Next() {
			if g := ix.world.Components.GridElement.Get(q.Entity()); g.X >= ix.loX && g.X < ix.hiX {
				ix.props[g.Coord] = true
			}
		}
	}
	return ix.props[pos]
}

// addProp は pos に置いた実体 e が置物で、索引の範囲の中なら索引に足す。索引が未構築なら、後の構築の走査が e を拾う
func (ix *tileIndex) addProp(e ecs.Entity, pos consts.Coord[consts.Tile]) {
	if ix.props != nil && pos.X >= ix.loX && pos.X < ix.hiX && ix.world.Components.Prop.Has(e) {
		ix.props[pos] = true
	}
}

// tileEntitiesInRange は X 範囲 [loX, hiX) のタイルエンティティを座標引きできるよう集める。
func tileEntitiesInRange(world w.World, loX, hiX consts.Tile) map[gc.GridElement]ecs.Entity {
	tiles := make(map[gc.GridElement]ecs.Entity)
	q := query.ActiveFilter2[gc.GridElement, gc.Tile](world).Query()
	for q.Next() {
		e := q.Entity()
		g := *world.Components.GridElement.Get(e)
		if g.X >= loX && g.X < hiX {
			tiles[g] = e
		}
	}
	return tiles
}

// replaceTile は座標のタイルを取り除き、tileName のタイルへ置き換える。
// オートタイルのタイルは添字を仮の 0 で置き、後段の RecalcAutotileInRect が実状態から揃える。
// 単一の絵柄のタイルは添字を付けない。付けると絵の名前に添字が付き、絵が引けずに描かれない
func replaceTile(world w.World, tiles map[gc.GridElement]ecs.Entity, pos consts.Coord[consts.Tile], tileName string) (ecs.Entity, error) {
	row, err := raw.GetTile(world.Resources.RawMaster, tileName)
	if err != nil {
		return ecs.Entity{}, err
	}
	var index *int
	if row.Spawn != nil && row.Spawn.Autotile {
		index = new(0)
	}
	return replaceTileIndexed(world, tiles, pos, tileName, index)
}

// replaceTileIndexed は replaceTile と同じく置き換え、オートタイル添字 index を渡す。オートタイルしないタイルは nil を渡す
func replaceTileIndexed(world w.World, tiles map[gc.GridElement]ecs.Entity, pos consts.Coord[consts.Tile], tileName string, index *int) (ecs.Entity, error) {
	g := gc.GridElement{Coord: pos}
	if e, ok := tiles[g]; ok && world.ECS.Alive(e) {
		world.ECS.RemoveEntity(e)
	}
	e, err := lifecycle.SpawnTile(world, tileName, pos.X, pos.Y, index)
	if err != nil {
		return ecs.Entity{}, err
	}
	// 置換後の実体を索引へ書き戻す。索引を地物間で共有するため、後続の地物が同じ座標を
	// 正しく再置換でき、旧タイルの二重残留を防ぐ。呼び出し側が実体へ属性を足せるよう返す
	tiles[g] = e
	return e, nil
}
