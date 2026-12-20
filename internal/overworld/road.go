package overworld

import (
	"fmt"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// 道は区域・集落・墜落現場をつなぐ舗装路。計画区間の計画 road_plan.go が道のチャンクと出入り口を決め、
// 各チャンクは自分の出入り口だけを舗装する。
type roadFeature struct{}

// place は道のチャンクに、各出入り口から中心まで道を舗装する。道の種類ごとに、幅の広い道から敷く
func (roadFeature) place(world w.World, runSeed uint64, c plane.Coord[consts.Chunk], cols consts.Chunk, g chunkGeom, p gc.GenParams) error {
	classed, ok, err := roadSegsAt(world.Resources.RawMaster, runSeed, c, cols, spawnRowOf(world), g.chunkW, g.chunkH, p.WideArea)
	if err != nil || !ok {
		return err
	}
	// 狭い道は、先に敷いた広い道の歩道と植え込みを置き換え、広い道の縁を抜けてつながる
	edges := map[rawschema.TileId]bool{}
	for i := range classed {
		if err := drawRoadSegments(world, g.tiles.get(), classed[i].segs, classed[i].spec, c, g, edges); err != nil {
			return err
		}
		for _, t := range []rawschema.TileId{classed[i].spec.tiles.sidewalk, classed[i].spec.tiles.verge} {
			if t != "" {
				edges[t] = true
			}
		}
	}
	return nil
}

// roadSpec は道の種類ごとの描き方。幅と、帯を塗るタイル
type roadSpec struct {
	width consts.Tile
	tiles streetTiles
}

// roadSpecOf は道の種類 id の描き方を raw の行から組む。行が無ければ ok=false
func roadSpecOf(raws rawschema.Raws, id rawschema.RoadId) (roadSpec, bool) {
	i, ok := roadIndex(raws, id)
	if !ok {
		return roadSpec{}, false
	}
	road := (*raws.Roads)[i]
	tiles := streetTiles{street: road.Tile, centerLine: centerLineTiles(road.CenterLine)}
	tiles.sidewalk, tiles.sidewalkW = sidewalkOf(road.Sidewalk)
	return roadSpec{width: consts.Tile(road.Width), tiles: tiles}, true
}

// roadIndex は道の種類 id の行の添字を返す。行が無ければ ok=false
func roadIndex(raws rawschema.Raws, id rawschema.RoadId) (int, bool) {
	if raws.Roads == nil {
		return 0, false
	}
	i := slices.IndexFunc(*raws.Roads, func(r rawschema.Road) bool { return r.Id == id })
	return i, i >= 0
}

// drawRoadSegments は道の辺 segs のうち、チャンク c に含まれるマスだけを描き方 spec で舗装する。既存タイルが土のマスだけを
// 置き換える。幅は中心線に対し進行方向と垂直へ広げ、偶数なら中心からわずかに片側へ寄せる。
// 歩道と中央線は区域の街路と同じく帯を横切る位置で塗り分け、辺の帯が重なる角は交差点として塗る
func drawRoadSegments(world w.World, tiles map[gc.GridElement]ecs.Entity, segs []roadSeg, spec roadSpec, c plane.Coord[consts.Chunk], g chunkGeom, over map[rawschema.TileId]bool) error {
	earth := earthTilesOf(world.Resources.RawMaster)
	loX, loY := c.X.Tiles(g.chunkW), c.Y.Tiles(g.chunkH)
	for p, cross := range roadCrossings(segs, spec.width) {
		if p.X < loX || p.X >= loX+g.chunkW || p.Y < loY || p.Y >= loY+g.chunkH {
			continue
		}
		wx := g.offsetX + (p.X - loX)
		wy := g.offsetY + (p.Y - loY)
		if err := paveEarthTile(world, tiles, earth, over, plane.Coord[consts.Tile]{X: wx, Y: wy}, crossTerrain(cross, spec.width, spec.tiles)); err != nil {
			return fmt.Errorf("failed to pave road (x=%d, y=%d): %w", wx, wy, err)
		}
	}
	return nil
}

// roadCrossings は道の辺 segs を幅 width の帯に広げ、マスごとに東西と南北の帯を横切る位置を絶対タイル座標で返す。
// 進行軸に沿って可変軸を進め、垂直に幅ぶん広げる。帯の重なる交わりの四角のマスは両方の位置と、四角の外へ道が続く向きを持つ
func roadCrossings(segs []roadSeg, width consts.Tile) map[plane.Coord[consts.Tile]]streetCross {
	out := map[plane.Coord[consts.Tile]]streetCross{}
	for _, seg := range segs {
		for v := seg.lo; v <= seg.hi; v++ {
			for w := range width {
				off := w - width/2
				p := plane.Coord[consts.Tile]{X: v, Y: seg.fixed + off}
				if seg.orient == orientVertical {
					p = plane.Coord[consts.Tile]{X: seg.fixed + off, Y: v}
				}
				c, ok := out[p]
				if !ok {
					c = streetCross{acrossEW: -1, acrossNS: -1}
				}
				if seg.orient == orientVertical {
					c.acrossNS = w
				} else {
					c.acrossEW = w
				}
				out[p] = c
			}
		}
	}
	// 交わりの四角の外側の隣のマスが同じ向きの帯に入っていれば、その側へ道が続く
	for p, c := range out {
		if c.acrossEW < 0 || c.acrossNS < 0 {
			continue
		}
		top, left := p.Y-c.acrossEW, p.X-c.acrossNS
		c.open = [numDirections]bool{
			hasNS(out, plane.Coord[consts.Tile]{X: p.X, Y: top - 1}),
			hasEW(out, plane.Coord[consts.Tile]{X: left + width, Y: p.Y}),
			hasNS(out, plane.Coord[consts.Tile]{X: p.X, Y: top + width}),
			hasEW(out, plane.Coord[consts.Tile]{X: left - 1, Y: p.Y}),
		}
		out[p] = c
	}
	return out
}

// hasNS は p が南北に延びる帯に入るかを返す
func hasNS(out map[plane.Coord[consts.Tile]]streetCross, p plane.Coord[consts.Tile]) bool {
	c, ok := out[p]
	return ok && c.acrossNS >= 0
}

// hasEW は p が東西に延びる帯に入るかを返す
func hasEW(out map[plane.Coord[consts.Tile]]streetCross, p plane.Coord[consts.Tile]) bool {
	c, ok := out[p]
	return ok && c.acrossEW >= 0
}

// paveEarthTile は座標のタイルが土の地面か、置き換えてよいタイル over のときだけ道のタイル tile へ置き換える。
// それ以外のタイルは他の地物の生成物なので触らない。
func paveEarthTile(world w.World, tiles map[gc.GridElement]ecs.Entity, earth earthTiles, over map[rawschema.TileId]bool, pos plane.Coord[consts.Tile], tile rawschema.TileId) error {
	if !earth.at(world, tiles, pos) && !over[tileIDAt(world, tiles, pos)] {
		return nil
	}
	_, err := replaceTile(world, tiles, pos, tile)
	return err
}
