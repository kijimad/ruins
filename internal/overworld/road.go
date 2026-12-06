package overworld

import (
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// 道は区域・集落・墜落現場をつなぐ舗装路。計画区間の計画 road_plan.go が道のチャンクと出入り口を決め、
// 各チャンクは自分の出入り口だけを舗装する。
type roadFeature struct{}

// place は道のチャンクに、各出入り口から中心まで道を舗装する
func (roadFeature) place(world w.World, runSeed uint64, c consts.Coord[consts.Chunk], cols consts.Chunk, g chunkGeom) error {
	segs, road, ok, err := roadSegsAt(world.Resources.RawMaster, runSeed, c, cols, spawnRowOf(world), g.chunkW, g.chunkH)
	if err != nil || !ok {
		return err
	}
	return drawRoadSegments(world, g.tiles.get(), segs, road, c, g)
}

// drawRoadSegments は道の辺 segs のうち、チャンク c に含まれるマスだけを道 road のタイルで舗装する。既存タイルが土のマスだけを
// 置き換える。幅は中心線に対し進行方向と垂直へ広げ、偶数なら中心からわずかに片側へ寄せる。
// 歩道と中央線は区域の街路と同じく帯を横切る位置で塗り分け、辺の帯が重なる角は交差点として塗る
func drawRoadSegments(world w.World, tiles map[gc.GridElement]ecs.Entity, segs []roadSeg, road rawschema.Road, c consts.Coord[consts.Chunk], g chunkGeom) error {
	earth := earthTilesOf(world.Resources.RawMaster)
	st := streetTiles{street: road.Tile, centerLine: centerLineTiles(road.CenterLine)}
	if road.Sidewalk != nil {
		st.sidewalk = *road.Sidewalk
	}
	loX, loY := c.X.Tiles(g.chunkW), c.Y.Tiles(g.chunkH)
	for p, cross := range roadCrossings(segs, consts.Tile(road.Width)) {
		if p.X < loX || p.X >= loX+g.chunkW || p.Y < loY || p.Y >= loY+g.chunkH {
			continue
		}
		wx := g.offsetX + (p.X - loX)
		wy := g.offsetY + (p.Y - loY)
		if err := paveEarthTile(world, tiles, earth, consts.Coord[consts.Tile]{X: wx, Y: wy}, crossTerrain(cross, consts.Tile(road.Width), st)); err != nil {
			return fmt.Errorf("failed to pave road (x=%d, y=%d): %w", wx, wy, err)
		}
	}
	return nil
}

// roadCrossings は道の辺 segs を幅 width の帯に広げ、マスごとに東西と南北の帯を横切る位置を絶対タイル座標で返す。
// 進行軸に沿って可変軸を進め、垂直に幅ぶん広げる。帯の重なる角のマスは両方の位置を持つ
func roadCrossings(segs []roadSeg, width consts.Tile) map[consts.Coord[consts.Tile]]streetCross {
	out := map[consts.Coord[consts.Tile]]streetCross{}
	for _, seg := range segs {
		for v := seg.lo; v <= seg.hi; v++ {
			for w := range width {
				off := w - width/2
				p := consts.Coord[consts.Tile]{X: v, Y: seg.fixed + off}
				if seg.orient == orientVertical {
					p = consts.Coord[consts.Tile]{X: seg.fixed + off, Y: v}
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
	return out
}

// paveEarthTile は座標のタイルが土の地面のときだけ道のタイル tile へ置き換える。土でないタイルは他の地物の
// 生成物なので触らない。
func paveEarthTile(world w.World, tiles map[gc.GridElement]ecs.Entity, earth earthTiles, pos consts.Coord[consts.Tile], tile string) error {
	if !earth.at(world, tiles, pos) {
		return nil
	}
	_, err := replaceTile(world, tiles, pos, tile)
	return err
}
