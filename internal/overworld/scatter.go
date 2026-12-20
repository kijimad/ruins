package overworld

import (
	"errors"
	"fmt"
	"math"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// relSpot は基準点からの相対座標に置くエンティティの定義。散布の起点を基準に、
// prop をずらして配置するのに使う。
type relSpot struct {
	name rawschema.PropId
	dx   consts.Tile
	dy   consts.Tile
}

// 屋外の散布は wasteland チャンクの開けた地表を自然の野原に仕立てる feature。草・低木・岩を撒く。
// 草と土の模様は透明背景の地面の飾りとして地面に重ねる。タイルのオートタイルで草地を作ると、
// 同種で埋めた面は中央が暗いフィルに、異種の境界は縁取りになり自然に繋がらないためである。飾りなら
// オートタイルを経由せず、地面へそのまま重なる。疎な Placement と違い、密度場と density 確率で個数を
// 決める。他フィーチャの後に評価し、道が floor 化した後の実状態を読んで土系の地面かつ非占有のタイルだけに
// 置く。人工物を原野一面に撒くと不自然なので置かない。

// scatterEntry は散布物の1候補。実スプライトのある自然物を使う。Big は通行を塞ぐ大物の印で、
// 位相格子と経路マスクの対象になる。Ref が空文字なら「置かない」を表し、null 重みとして扱う。
// Satellites があれば anchor 相対の小クラスタを1回で置く。
type scatterEntry[K ~string] struct {
	Ref        K
	Weight     int
	Big        bool
	Satellites []relSpot
}

// scatterCatalog は zone ごとの散布定義。GrassDensity は草・雑草の飾りをタイルへ置く平均の確率で、茂みの
// 濃淡を掛けて場所ごとに増減する。SoilDensity は草の生えていない土のタイルへ土の飾りを置く確率。
// PropDensity は木・低木・岩を撒く係数で、count = round(area * Density) で個数を導く。どれも座標と seed の純関数のまま。
type scatterCatalog struct {
	Zone         rawschema.ScatterZoneId
	GrassDensity float64
	SoilDensity  float64
	PropDensity  float64
	LootDensity  float64
	LootGroup    rawschema.ItemGroupId // 屋外 loot の item group id
	Entries      []scatterEntry[rawschema.PropId]
	Grass        []scatterEntry[rawschema.DecorId] // 草の種類と重み
	Soil         []scatterEntry[rawschema.DecorId] // 土の飾りの種類と重み
}

var errScatterZoneMissing = errors.New("scatter zone not found")

// outdoorZone は wasteland チャンクの人の手の残り具合。近傍の道・集落・区域までの距離で決まる。
// 実体は文字列にし、%v やログで数値でなく種別名が出て読みやすい。iota の連番は割に合わないので使わない。
type outdoorZone string

const (
	// zoneRoadside は道・集落・区域に近い。人が踏み分けた開けた原で、草や低木は疎。
	zoneRoadside outdoorZone = "roadside"
	// zoneWild は奥地。草が濃く、低木・木立・岩が茂る自然の野原。
	zoneWild outdoorZone = "wild"
)

// 位相格子と経路マスクの定数。どちらも Big の大物だけに効き、通行を塞がない小物は制約しない。
const (
	// scatterBigPhaseMod は大物を乗せる位相の法。候補タイルを (x + scatterBigPhaseK*y) mod P へ分け、
	// Big は位相 0 のタイルにだけ乗せる。実効密度が 1/P に希釈され、P が通行性のダイヤルになる。
	scatterBigPhaseMod consts.Tile = 3
	scatterBigPhaseK   consts.Tile = 2
	// scatterRouteBuffer は経路マスクのバッファ幅。道の中心線からこのタイル数以内では Big の大物を置かず、
	// 道の縁に大物が寄って通りを狭めないようにする。舗装した道のマスは土の地面でなくなるので散布されない。
	scatterRouteBuffer consts.Tile = 2
	// scatterRoadsideRange は道沿いゾーンの半径。道・集落のチャンクと区域からこのチャンク数以内を道沿いにする
	scatterRoadsideRange consts.Chunk = 1
	// scatterGrassChannel は草の選定を prop 選定と無相関にするハッシュチャネル。
	scatterGrassChannel uint64 = 0x67726173735f7072 // "grass_pr"
	// scatterVariantChannel は草と土の飾りの種類の抽選を、置くかの選定と無相関にするハッシュチャネル。
	scatterVariantChannel uint64 = 0x776565645f5f7072 // "weed__pr"
	// scatterSoilChannel は土の飾りの選定と種類の抽選を草と無相関にするハッシュチャネル。
	scatterSoilChannel uint64 = 0x736f696c5f5f7072 // "soil__pr"
)

// earthTiles は土の地面のタイルの id の集合。草や木を立てられ、道で上書きしてよい
type earthTiles map[rawschema.TileId]bool

// earthTilesOf はタイルの行の earth 欄から土の地面の集合を組む
func earthTilesOf(raws rawschema.Raws) earthTiles {
	set := earthTiles{}
	tiles := raw.PtrSlice(raws.Tiles)
	for i := range tiles {
		if tiles[i].Earth != nil && *tiles[i].Earth {
			set[tiles[i].Id] = true
		}
	}
	return set
}

// scatterCatalogFrom は zone の散布定義を scatterZones 行から組み立てる。未登録 zone は error。
func scatterCatalogFrom(raws rawschema.Raws, zone rawschema.ScatterZoneId) (scatterCatalog, error) {
	sz, ok := raw.GetScatterZone(raws, zone)
	if !ok {
		return scatterCatalog{}, fmt.Errorf("scatter zone %q: %w", zone, errScatterZoneMissing)
	}
	entries := make([]scatterEntry[rawschema.PropId], len(sz.Entries))
	for i, e := range sz.Entries {
		var sats []relSpot
		for _, s := range raw.PtrSlice(e.Satellites) {
			sats = append(sats, relSpot{name: s.Name, dx: consts.Tile(s.Dx), dy: consts.Tile(s.Dy)})
		}
		entries[i] = scatterEntry[rawschema.PropId]{Ref: rawschema.PropId(e.Ref), Weight: int(e.Weight), Big: e.Big, Satellites: sats}
	}
	return scatterCatalog{
		Zone:         zone,
		GrassDensity: sz.GrassDensity,
		SoilDensity:  sz.SoilDensity,
		PropDensity:  sz.PropDensity,
		LootDensity:  sz.LootDensity,
		LootGroup:    sz.LootGroup,
		Entries:      entries,
		Grass:        groundCoverEntries(sz.Grass),
		Soil:         groundCoverEntries(sz.Soil),
	}, nil
}

// groundCoverEntries は地面を覆う飾りの行を散布の候補にする
func groundCoverEntries(rows []rawschema.GroundCoverEntry) []scatterEntry[rawschema.DecorId] {
	entries := make([]scatterEntry[rawschema.DecorId], 0, len(rows))
	for _, r := range rows {
		entries = append(entries, scatterEntry[rawschema.DecorId]{Ref: r.Ref, Weight: int(r.Weight)})
	}
	return entries
}

// scatterCatalogForChunk はチャンクの分類から散布カタログを返す。散布しないチャンクなら ok=false。
// 開けた地形のバイオームごとにカタログを束ねる分岐点で、ここが散布の拡張口になる。砂漠など別の
// 開けた地形を足すときは、chunkTypeAt に種別を足したうえでここへ case を1つ加え、対応するカタログと
// 必要なら地面の塗りを用意する。建物・道・ランドマークなど開けていないチャンクは散布しないので default で
// false を返す。chunkType の一部だけを扱うので、exhaustive を強制せず default を残す。
func scatterCatalogForChunk(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk) (scatterCatalog, bool, error) {
	kind, r := classifyChunk(raws, runSeed, c, cols, spawnRow)
	switch kind {
	case chunkWasteland, chunkCrashSite, chunkRoad:
		cat, err := scatterCatalogFrom(raws, scatterZoneAt(raws, runSeed, c, cols, spawnRow))
		return cat, err == nil, err
	case chunkUrban:
		l := r.local(c)
		zone := r.scatterAt(l)
		if zone == nil || r.builds(l) {
			return scatterCatalog{}, false, nil
		}
		cat, err := scatterCatalogFrom(raws, *zone)
		return cat, err == nil, err
	default:
		return scatterCatalog{}, false, nil
	}
}

// openTerrainFeature は開けた地形のチャンクへ草・低木・岩を散布する feature。対象のチャンクとカタログは
// scatterCatalogForChunk が決める。荒れ地と、墜落現場の絵の外の土の地面が対象で、砂漠など他の開けた地形はそこへ足す。
type openTerrainFeature struct{}

// place は散布対象の開けたチャンクへ、まず草と土の飾りを撒き、続けて木・低木・岩の置物を疎に撒く。
// どのチャンクを散布するかとカタログの選択は scatterCatalogForChunk に集約する。草と土の飾りは絶対タイル
// 座標の、置物はチャンク相対座標と絶対チャンク seed の純関数で選び、帯の整列がずれても再訪一致する。
// 地面判定と占有は帯ローカルの実エンティティで引き、経路判定は絶対タイル座標で道の直線と比べる。
func (openTerrainFeature) place(world w.World, runSeed uint64, c plane.Coord[consts.Chunk], cols consts.Chunk, g chunkGeom) error {
	cat, ok, err := scatterCatalogForChunk(world.Resources.RawMaster, runSeed, c, cols, spawnRowOf(world))
	if err != nil || !ok {
		return err
	}
	sc := scatterChunk{
		world:    world,
		g:        g,
		cat:      cat,
		occupied: blockedTilesInChunk(world, g),
		earth:    earthTilesOf(world.Resources.RawMaster),
		lo:       plane.Coord[consts.Tile]{X: c.X.Tiles(g.chunkW), Y: c.Y.Tiles(g.chunkH)},
	}
	if err := sc.scatterDecors(runSeed); err != nil {
		return err
	}
	if err := sc.scatterProps(runSeed, c, cols); err != nil {
		return err
	}
	// 草・置物の後に拾える loot を疎に撒く。accept と occupied を共有し、地面かつ非占有のタイルにだけ置く
	return scatterOutdoorLoot(world, runSeed, c, g, cat, sc.accept, sc.occupied)
}

// scatterChunk は1チャンクの散布の間で共有する状態。occupied は先に置いた草・置物を含み、後の散布が重ならない
type scatterChunk struct {
	world    w.World
	g        chunkGeom
	cat      scatterCatalog
	occupied map[gc.GridElement]bool
	earth    earthTiles
	lo       plane.Coord[consts.Tile]
}

func (sc scatterChunk) bandLocal(rel plane.Coord[consts.Tile]) plane.Coord[consts.Tile] {
	return plane.Coord[consts.Tile]{X: sc.g.offsetX + rel.X, Y: sc.g.offsetY + rel.Y}
}

func (sc scatterChunk) absTile(rel plane.Coord[consts.Tile]) plane.Coord[consts.Tile] {
	return plane.Coord[consts.Tile]{X: sc.lo.X + rel.X, Y: sc.lo.Y + rel.Y}
}

// accept はチャンク相対の rel が土系の地面かつ非占有かを返す。占有は通れない壁と、先に撒いた草・置物を含む
func (sc scatterChunk) accept(rel plane.Coord[consts.Tile]) bool {
	bl := sc.bandLocal(rel)
	return sc.earth.at(sc.world, sc.g.tiles.get(), bl) && !sc.occupied[gc.GridElement{Coord: bl}]
}

// scatterDecors は草と土の飾りを撒く。透明な絵なのでオートタイルの縁が出ず、地面へ自然に重なる。歩行可能なので
// 通行を塞がず、位相や経路の制約は要らない。続く置物が草と重ならないよう占有を記録しながら先に撒く
func (sc scatterChunk) scatterDecors(runSeed uint64) error {
	grassSeed := runSeed ^ scatterSalt ^ scatterGrassChannel
	for y := range sc.g.chunkH {
		for x := range sc.g.chunkW {
			rel := plane.Coord[consts.Tile]{X: x, Y: y}
			abs := sc.absTile(rel)
			if !sc.accept(rel) {
				continue
			}
			var name rawschema.DecorId
			switch {
			case placesGrass(grassSeed, sc.cat.GrassDensity, abs):
				name = pickScatterEntry(sc.cat.Grass, true, random.Mix2D(grassSeed^scatterVariantChannel, abs.X, abs.Y)).Ref
			case random.HashRoll(random.Mix2D(grassSeed^scatterSoilChannel, abs.X, abs.Y)).Float64() < sc.cat.SoilDensity:
				name = pickScatterEntry(sc.cat.Soil, true, random.Mix2D(grassSeed^scatterSoilChannel^scatterVariantChannel, abs.X, abs.Y)).Ref
			default:
				continue
			}
			bl := sc.bandLocal(rel)
			decor, err := lifecycle.SpawnDecor(sc.world, name, bl.X, bl.Y)
			if err != nil {
				return fmt.Errorf("failed to place ground cover (%s): %w", name, err)
			}
			sc.g.tiles.addProp(decor, bl)
			sc.occupied[gc.GridElement{Coord: bl}] = true
		}
	}
	return nil
}

// scatterProps は木・低木・岩の置物を疎に撒く。Big の大物は位相 0 かつ経路外のタイルにだけ乗せ、二段で通行性を担保する
func (sc scatterChunk) scatterProps(runSeed uint64, c plane.Coord[consts.Chunk], cols consts.Chunk) error {
	selSeed := random.Mix2D(runSeed^scatterSalt, c.X, c.Y)
	propCount := int(math.Round(float64(sc.g.chunkW) * float64(sc.g.chunkH) * sc.cat.PropDensity))
	// 道のチャンクなら、その中の道の辺の近くに大物を置かない
	classed, _, err := roadSegsAt(sc.world.Resources.RawMaster, runSeed, c, cols, spawnRowOf(sc.world), sc.g.chunkW, sc.g.chunkH)
	if err != nil {
		return err
	}
	var route []roadSeg
	for i := range classed {
		route = append(route, classed[i].segs...)
	}
	for _, rel := range scatterTiles(sc.g.chunkW, sc.g.chunkH, sc.accept, selSeed, propCount) {
		bigAllowed := onBigPhase(rel) && !onScatterRoute(route, sc.absTile(rel))
		roll := random.Mix2D(selSeed, rel.X, rel.Y)
		entry := pickScatterEntry(sc.cat.Entries, bigAllowed, roll)
		if entry.Ref == "" {
			continue // null 重み。ここは置かない
		}
		if err := placeScatterEntry(sc.world, sc.g.tiles, sc.earth, sc.occupied, entry, sc.bandLocal(rel)); err != nil {
			return err
		}
	}
	return nil
}

// placeScatterEntry は anchor へ prop を1個置き、Satellites を anchor 相対へ順に置く。anchor が
// 先に占有されていれば丸ごと諦める。衛星は土系の地面かつ非占有のタイルにだけ置き、収まらない衛星は
// 落とす。anchor だけ置いて衛星を諦める「尽きたら諦める」方針にする。
func placeScatterEntry(world w.World, ix *tileIndex, earth earthTiles, occupied map[gc.GridElement]bool, entry scatterEntry[rawschema.PropId], origin plane.Coord[consts.Tile]) error {
	// scatterTiles は選定時点の occupied で候補を絞るが、その後この関数が衛星を置いて occupied を更新する。
	// 同じ scatterTiles が返した後続の anchor が、先の entry の衛星に占有されうるので入口で再確認する。
	if occupied[gc.GridElement{Coord: origin}] {
		return nil
	}
	anchor, err := lifecycle.SpawnProp(world, entry.Ref, origin.X, origin.Y)
	if err != nil {
		return fmt.Errorf("failed to place scatter prop (%s): %w", entry.Ref, err)
	}
	ix.addProp(anchor, origin)
	occupied[gc.GridElement{Coord: origin}] = true
	for _, s := range entry.Satellites {
		pos := plane.Coord[consts.Tile]{X: origin.X + s.dx, Y: origin.Y + s.dy}
		key := gc.GridElement{Coord: pos}
		if occupied[key] || !earth.at(world, ix.get(), pos) {
			continue
		}
		satellite, err := lifecycle.SpawnProp(world, s.name, pos.X, pos.Y)
		if err != nil {
			return fmt.Errorf("failed to place scatter satellite (%s): %w", s.name, err)
		}
		ix.addProp(satellite, pos)
		occupied[key] = true
	}
	return nil
}

// pickScatterEntry は重み付きで散布物を1つ選ぶ。bigAllowed が偽なら Big の大物を候補から外し、
// 実効的に大物を1位相かつ経路外へ寄せる。候補が無ければゼロ値を返す。
func pickScatterEntry[K ~string](entries []scatterEntry[K], bigAllowed bool, h uint64) scatterEntry[K] {
	i, ok := random.Pick(random.HashRoll(h), entries, func(e scatterEntry[K]) float64 {
		if e.Big && !bigAllowed {
			return 0
		}
		return float64(e.Weight)
	})
	if !ok {
		return scatterEntry[K]{}
	}
	return entries[i]
}

// scatterZoneAt は荒れ地のチャンク c に撒く散布の行を返す。森のチャンクはリージョンの森の散布を引く。ほかは道沿いか奥地かを
// outdoorZoneAt で決め、チャンクの行が属するリージョンの散布の行を引く。リージョンの表が無い raws では、道沿いと奥地の名前の行を引く。
// 区域は北の端の行でリージョンを決めるので、境目をまたぐ区域の南の部分の周りでは、区域の顔ぶれと散布のリージョンがずれる
func scatterZoneAt(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk) rawschema.ScatterZoneId {
	t, reg := terrainAt(raws, runSeed, c, cols, spawnRow)
	if t == terrainForest {
		return reg.Forest.Scatter
	}
	zone := outdoorZoneAt(raws, runSeed, c, cols, spawnRow)
	if reg == nil {
		return rawschema.ScatterZoneId(zone)
	}
	if zone == zoneRoadside {
		return reg.Roadside
	}
	return reg.Wild
}

// outdoorZoneAt は wasteland チャンクのゾーンを返す。道・集落・区域の近傍を道沿いにし、それ以外を奥地にする。
// 道と集落は計画区間の計画から生成せずに引く
func outdoorZoneAt(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk) outdoorZone {
	for dy := -scatterRoadsideRange; dy <= scatterRoadsideRange; dy++ {
		for dx := -scatterRoadsideRange; dx <= scatterRoadsideRange; dx++ {
			n := c.Add(plane.Coord[consts.Chunk]{X: dx, Y: dy})
			plan := planAt(raws, runSeed, n.Y, cols, spawnRow)
			if _, road := plan.roads[n]; road || plan.settlements[n] != 0 {
				return zoneRoadside
			}
		}
	}
	// 区域は Y 方向の枠に並ぶので枠は c.Y から引く。リージョンが出さない当選は区域にならないので数えない。
	// 開始チャンクとの距離や先の種類との重なりで出ない当選は数える
	q := newSiteFinder(raws, runSeed, cols, spawnRow)
	for i, d := range q.ds {
		ry := plane.FloorDiv(c.Y, consts.Chunk(d.row.Spacing))
		for _, pr := range []consts.Chunk{ry - 1, ry, ry + 1} {
			if r := q.site(i, pr); r.appears(q.plan, runSeed, cols, spawnRow) && r.distance(c) <= scatterRoadsideRange {
				return zoneRoadside
			}
		}
	}
	return zoneWild
}

// onBigPhase は相対タイルが大物を乗せる位相かを返す。パリティ格子 (x+y)%2 を一般の P 位相へ広げたもの。
// 相対座標で判定するのでチャンクごとに同じ格子が並び、帯の整列に依らず決定的になる。
// 負の座標でも周期が途切れないよう剰余を床方向へ寄せる。
func onBigPhase(rel plane.Coord[consts.Tile]) bool {
	m := (rel.X + scatterBigPhaseK*rel.Y) % scatterBigPhaseMod
	if m < 0 {
		m += scatterBigPhaseMod
	}
	return m == 0
}

// onScatterRoute は絶対タイル pos が道の辺 route からバッファ以内かを返す
func onScatterRoute(route []roadSeg, pos plane.Coord[consts.Tile]) bool {
	for _, seg := range route {
		var d consts.Tile
		if seg.orient == orientHorizontal {
			d = chebToHSeg(pos, seg.fixed, seg.lo, seg.hi)
		} else {
			d = chebToVSeg(pos, seg.fixed, seg.lo, seg.hi)
		}
		if d <= scatterRouteBuffer {
			return true
		}
	}
	return false
}

// blockedTilesInChunk はチャンク g の範囲で通れない地形と置物の占有タイルを集める。
// 散布はこの占有を避けて空きにだけ置く。フィーチャ間で共有される占有索引は持たない。
func blockedTilesInChunk(world w.World, g chunkGeom) map[gc.GridElement]bool {
	blocked := make(map[gc.GridElement]bool)
	loX, hiX := g.offsetX, g.offsetX+g.chunkW
	loY, hiY := g.offsetY, g.offsetY+g.chunkH
	query.ForEachImpassable(world, func(e ecs.Entity) {
		ge := *world.Components.GridElement.Get(e)
		if ge.X >= loX && ge.X < hiX && ge.Y >= loY && ge.Y < hiY {
			blocked[ge] = true
		}
	})
	return blocked
}

// at は帯ローカル座標 pos のタイルが土の地面かを返す。道や壁、他の地物が置いたタイルは土でない
func (e earthTiles) at(world w.World, tiles map[gc.GridElement]ecs.Entity, pos plane.Coord[consts.Tile]) bool {
	return e[tileIDAt(world, tiles, pos)]
}

// tileIDAt は帯ローカル座標 pos のタイル id を返す。タイルが無ければ空文字。
func tileIDAt(world w.World, tiles map[gc.GridElement]ecs.Entity, pos plane.Coord[consts.Tile]) rawschema.TileId {
	e, ok := tiles[gc.GridElement{Coord: pos}]
	if !ok || !world.ECS.Alive(e) || !world.Components.RawID.Has(e) {
		return ""
	}
	return rawschema.TileId(world.Components.RawID.Get(e).ID)
}

// chebToHSeg は点 p から水平線分、y=segY で x が [x0, x1]、までのチェビシェフ距離を返す。
func chebToHSeg(p plane.Coord[consts.Tile], segY, x0, x1 consts.Tile) consts.Tile {
	lo, hi := min(x0, x1), max(x0, x1)
	var dx consts.Tile
	if p.X < lo {
		dx = lo - p.X
	} else if p.X > hi {
		dx = p.X - hi
	}
	return max(dx, plane.Abs(p.Y-segY))
}

// chebToVSeg は点 p から垂直線分、x=segX で y が [y0, y1]、までのチェビシェフ距離を返す。
func chebToVSeg(p plane.Coord[consts.Tile], segX, y0, y1 consts.Tile) consts.Tile {
	lo, hi := min(y0, y1), max(y0, y1)
	var dy consts.Tile
	if p.Y < lo {
		dy = lo - p.Y
	} else if p.Y > hi {
		dy = p.Y - hi
	}
	return max(dy, plane.Abs(p.X-segX))
}
