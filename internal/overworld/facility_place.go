package overworld

import (
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/maptemplate"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/kijimaD/ruins/internal/world/stage"
	"github.com/mlange-42/ark/ecs"
)

// FacilityAnchor は施設 fac の絵を seed で引いた時の幅と高さと、置物 prop の絵の中の位置を返す。絵を置く左上を、その
// 置物が狙ったマスに来るように決めるのに使う。絵に prop が無ければ errFacilityNoAnchor を返す
func FacilityAnchor(fac string, seed uint64, prop string) (size, at consts.Coord[consts.Tile], err error) {
	cells, err := facilityCells(fac, seed)
	if err != nil {
		return size, at, err
	}
	size = consts.Coord[consts.Tile]{X: consts.Tile(len(cells[0])), Y: consts.Tile(len(cells))}
	for y, row := range cells {
		for x, cell := range row {
			if cell.Prop == prop {
				return size, consts.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}, nil
			}
		}
	}
	return size, at, fmt.Errorf("facility %q prop %q: %w", fac, prop, errFacilityNoAnchor)
}

// PlaceFacilityAt は帯ができた後に、施設 fac の絵を1枚、帯の (ox, oy) を左上として置く。区画の中の置物、アイテム、
// 飾り、キャラクターは先に消し、地形のタイルは絵のタイルに置き換える。プレイヤーとキューブがいる区画には置かない。
// 絵の下地を残すマスは使えないので、全てのマスにタイルを描いた絵だけを置く
func PlaceFacilityAt(world w.World, fac string, ox, oy consts.Tile, danger consts.Danger, seed uint64) error {
	cells, err := facilityCells(fac, seed)
	if err != nil {
		return err
	}
	width, height := consts.Tile(len(cells[0])), consts.Tile(len(cells))
	inRect := func(c consts.Coord[consts.Tile]) bool {
		return c.X >= ox && c.X < ox+width && c.Y >= oy && c.Y < oy+height
	}
	var toRemove []ecs.Entity
	q := query.ActiveFilter1[gc.GridElement](world).Query()
	for q.Next() {
		e := q.Entity()
		if !inRect(world.Components.GridElement.Get(e).Coord) || world.Components.Tile.Has(e) {
			continue
		}
		if world.Components.Player.Has(e) || world.Components.Cube.Has(e) {
			q.Close()
			return fmt.Errorf("facility %q at %d,%d: %w", fac, ox, oy, errFacilityOverPlayer)
		}
		toRemove = append(toRemove, e)
	}
	lifecycle.RemoveOwnedEntities(world, toRemove)
	for _, e := range toRemove {
		if world.ECS.Alive(e) {
			world.ECS.RemoveEntity(e)
		}
	}
	query.InvalidateSpatialIndex(world)

	g := chunkGeom{offsetX: ox, offsetY: oy, chunkW: width, chunkH: height, tiles: &tileIndex{world: world, loX: ox, hiX: ox + width}}
	if _, _, err := spawnFacility(world, g, cells, 0, 0, fac, danger, seed); err != nil {
		return err
	}
	RecalcAutotileInXRange(world, ox-1, ox+width+1)
	stage.Bind(world, gc.NewOverworldStage())
	query.InvalidateSpatialIndex(world)
	query.InvalidateDistanceMaps(world)
	query.GetVisionState(world).RequestUpdate()
	return nil
}

// facilityCells は施設 fac の絵を seed で引き、下地を残すマスが無いことを確かめて返す
func facilityCells(fac string, seed uint64) ([][]maptemplate.MapCell, error) {
	loader, err := maptemplate.FacilityTemplates()
	if err != nil {
		return nil, fmt.Errorf("failed to load facility templates: %w", err)
	}
	_, cells, err := loader.FacilityChunk(fac, seed)
	if err != nil {
		return nil, fmt.Errorf("failed to plan facility %q: %w", fac, err)
	}
	for y, row := range cells {
		for x, cell := range row {
			if cell.Terrain == maptemplate.GroundTerrain {
				return nil, fmt.Errorf("facility %q at %d,%d: %w", fac, x, y, errFacilityGroundCell)
			}
		}
	}
	return cells, nil
}
