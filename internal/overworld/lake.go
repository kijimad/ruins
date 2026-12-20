package overworld

import (
	"fmt"
	"math"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
)

// lakeShoreChannel は湖の岸の出入りのノイズを他の抽選と無相関にするハッシュチャネル
const lakeShoreChannel uint64 = 0x6c616b655f7368 // "lake_sh"

// waterSide は湖に接する区域 r の中の座標 l から、区域の外の湖のチャンクがある向きを、北・南・西・東の順に最初に見つけたもので返す。
// 湖に接する区域でなければ ok=false
func (r districtSite) waterSide(raws rawschema.Raws, spawnRow consts.Chunk, l plane.Coord[consts.Chunk], wa gc.WideAreaParams) (plane.Coord[consts.Chunk], bool) {
	if r.kind.Shore == nil || !*r.kind.Shore {
		return plane.Coord[consts.Chunk]{}, false
	}
	for _, d := range []plane.Coord[consts.Chunk]{{Y: -1}, {Y: 1}, {X: -1}, {X: 1}} {
		n := r.anchor.Add(l).Add(d)
		if !r.contains(n) && isLake(raws, r.runSeed, n, r.cols, spawnRow, wa) {
			return d, true
		}
	}
	return plane.Coord[consts.Chunk]{}, false
}

// quarterTurnsToward は北を向いた絵を向き d へ向けるのに要る左回りの90度の回数を返す。d は上下左右の1マスで、北なら0
func quarterTurnsToward(d plane.Coord[consts.Chunk]) int {
	switch d {
	case plane.Coord[consts.Chunk]{X: -1}:
		return 1
	case plane.Coord[consts.Chunk]{Y: 1}:
		return 2
	case plane.Coord[consts.Chunk]{X: 1}:
		return 3
	}
	return 0
}

// lakeShape は湖のチャンクの水面と桟橋。岸は湖のノイズの等高線で、湖でない隣のチャンクの手前で切り、値ノイズで陸の側へ出入りさせる。
// 水は湖のチャンクの外へ出ない
type lakeShape struct {
	water          *rawschema.LakeWater
	runSeed        uint64
	wa             gc.WideAreaParams
	threshold      float64
	chunkW, chunkH consts.Tile
	lake           func(plane.Coord[consts.Chunk]) bool
	piers          map[plane.Coord[consts.Tile]]bool
}

// depth は絶対タイル座標 p が岸からどれだけ内側にあるかをマス数で返す。負なら陸。等高線から測った深さと、湖でない隣のチャンクまでの
// 距離の浅い方を取る。等高線の深さは、ノイズが格子1つで 0 から 1 まで変わるとして、閾値との差を格子の幅のタイル数に直す
func (s lakeShape) depth(p plane.Coord[consts.Tile]) float64 {
	c := plane.Coord[consts.Chunk]{X: consts.Chunk(plane.FloorDiv(p.X, s.chunkW)), Y: consts.Chunk(plane.FloorDiv(p.Y, s.chunkH))}
	if !s.lake(c) {
		return -1
	}
	// 隣のチャンクが全て湖なら、岸はチャンクの辺の長さより遠い
	dist := float64(s.chunkW + s.chunkH)
	px, py := float64(p.X)+0.5, float64(p.Y)+0.5
	for dy := consts.Chunk(-1); dy <= 1; dy++ {
		for dx := consts.Chunk(-1); dx <= 1; dx++ {
			n := c.Add(plane.Coord[consts.Chunk]{X: dx, Y: dy})
			if s.lake(n) {
				continue
			}
			x0, y0 := float64(n.X.Tiles(s.chunkW)), float64(n.Y.Tiles(s.chunkH))
			ex := max(x0-px, 0, px-(x0+float64(s.chunkW)))
			ey := max(y0-py, 0, py-(y0+float64(s.chunkH)))
			dist = min(dist, math.Hypot(ex, ey))
		}
	}
	fx, fy := (float64(p.X)+0.5)/float64(s.chunkW), (float64(p.Y)+0.5)/float64(s.chunkH)
	iso := (lakeField(s.runSeed, fx, fy, s.wa) - s.threshold) * s.wa.LakeCell * float64(min(s.chunkW, s.chunkH))
	return min(dist, iso) - 2*float64(s.water.ShoreWobble)*plane.ValueNoise(s.runSeed^lakeShoreChannel, p, consts.Tile(s.water.ShoreCell))
}

// tileAt は絶対タイル座標 p に置く水面か桟橋のタイルを返す。陸なら ok=false
func (s lakeShape) tileAt(p plane.Coord[consts.Tile]) (rawschema.TileId, bool) {
	d := s.depth(p)
	switch {
	case s.piers[p]:
		return s.water.Pier, true
	case d < 0:
		return "", false
	case d < float64(s.water.BeachWidth):
		return s.water.Beach, true
	case d < float64(s.water.BeachWidth+s.water.ShallowWidth):
		return s.water.Shallow, true
	}
	return s.water.Deep, true
}

// layPier は from から step の向きへ、水の上に幅2の板を張る。深い水へ pierLength だけ入るか、湖の中ほどを越えて浅くなり始めるか、
// 板を張った後に陸へ出たら止める
func (s lakeShape) layPier(from, step plane.Coord[consts.Tile], limit consts.Tile) {
	// 2列目を負の向きに張り、どの向きでも中心の列にそろえる
	side := plane.Coord[consts.Tile]{X: -tileAbs(step.Y), Y: -tileAbs(step.X)}
	end := float64(s.water.BeachWidth + s.water.ShallowWidth + s.water.PierLength)
	prev := math.Inf(-1)
	laid := false
	for p, n := from, consts.Tile(0); n < limit; p, n = p.Add(step), n+1 {
		depth := s.depth(p)
		if depth >= end || laid && (depth < 0 || depth < prev) {
			return
		}
		prev = depth
		if depth >= 0 {
			laid = true
			s.piers[p] = true
			if s.depth(p.Add(side)) >= 0 {
				s.piers[p.Add(side)] = true
			}
		}
	}
}

// lakeFeature は湖のチャンクに水面と、隣の湖に接する区域の区画から伸ばす桟橋を描く
type lakeFeature struct{}

func (lakeFeature) place(world w.World, runSeed uint64, c plane.Coord[consts.Chunk], cols consts.Chunk, g chunkGeom, p gc.GenParams) error {
	raws := world.Resources.RawMaster
	spawnRow := spawnRowOf(world)
	t, reg := shownTerrainAt(raws, runSeed, c, cols, spawnRow, p.WideArea)
	if t != terrainLake {
		return nil
	}
	// 水面の深さはマスごとに隣のチャンクが湖かを引くので、チャンクごとに1度だけ求めて覚えておく
	lakes := map[plane.Coord[consts.Chunk]]bool{}
	shape := lakeShape{
		water: &reg.Lake.Water, runSeed: runSeed, wa: p.WideArea, threshold: reg.Lake.Threshold, chunkW: g.chunkW, chunkH: g.chunkH,
		lake: func(n plane.Coord[consts.Chunk]) bool {
			lake, ok := lakes[n]
			if !ok {
				t, _ := shownTerrainAt(raws, runSeed, n, cols, spawnRow, p.WideArea)
				lake = t == terrainLake
				lakes[n] = lake
			}
			return lake
		},
		piers: map[plane.Coord[consts.Tile]]bool{},
	}
	layShorePiers(raws, runSeed, c, cols, spawnRow, shape, p.WideArea)
	rows := map[rawschema.TileId]rawschema.Tile{}
	for _, id := range []rawschema.TileId{shape.water.Deep, shape.water.Shallow, shape.water.Beach, shape.water.Pier} {
		t, err := raw.GetTile(raws, id)
		if err != nil {
			return fmt.Errorf("lake tile %q: %w", id, err)
		}
		rows[id] = t
	}
	origin := plane.Coord[consts.Tile]{X: c.X.Tiles(g.chunkW), Y: c.Y.Tiles(g.chunkH)}
	tiles := g.tiles.get()
	for y := range g.chunkH {
		for x := range g.chunkW {
			tile, ok := shape.tileAt(origin.Add(plane.Coord[consts.Tile]{X: x, Y: y}))
			if !ok {
				continue
			}
			if err := spawnFacilityTile(world, tiles, plane.Coord[consts.Tile]{X: g.offsetX + x, Y: g.offsetY + y}, rows[tile]); err != nil {
				return err
			}
		}
	}
	return nil
}

// layShorePiers は湖のチャンク c に接する区域の区画のうち、入口のチャンクが c の側を向くものから、施設の絵の真ん中を起点に c へ桟橋を伸ばす
func layShorePiers(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, shape lakeShape, wa gc.WideAreaParams) {
	cat := zoneCatalogFrom(raws)
	for _, d := range []plane.Coord[consts.Chunk]{{Y: -1}, {Y: 1}, {X: -1}, {X: 1}} {
		e := c.Add(d)
		r, ok := districtAt(raws, runSeed, e, cols, spawnRow, wa)
		if !ok {
			continue
		}
		for _, lot := range lotsOf(raws, cat, r, spawnRow, wa) {
			l := lot.anchor.Add(lot.entrance())
			side, ok := r.waterSide(raws, spawnRow, l, wa)
			if !ok || r.anchor.Add(l) != e || e.Add(side) != c {
				continue
			}
			center := plane.Coord[consts.Tile]{X: e.X.Tiles(shape.chunkW), Y: e.Y.Tiles(shape.chunkH)}.Add(facilityArtCenter(shape.chunkW, shape.chunkH))
			shape.layPier(center, plane.Coord[consts.Tile]{X: consts.Tile(side.X), Y: consts.Tile(side.Y)}, shape.chunkW+shape.chunkH)
		}
	}
}

func tileAbs(v consts.Tile) consts.Tile {
	return max(v, -v)
}
