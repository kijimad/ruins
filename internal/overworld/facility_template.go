package overworld

import (
	"cmp"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/maptemplate"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

var (
	// errFacilityOutOfChunk は施設の絵が置く原点からチャンクに収まらないときに返す
	errFacilityOutOfChunk = errors.New("facility template does not fit in the chunk")
	// errFacilityGroundNotEarth は下地を残すマスの下が土の地面でないときに返す
	errFacilityGroundNotEarth = errors.New("facility ground cell is not on an earth tile")
	// errFacilityOverPlayer は、帯ができた後に置く施設の区画にプレイヤーか乗り物がいることを表す
	errFacilityOverPlayer = errors.New("facility rect contains the player or the vehicle")
)

// planFacility は施設 fac の絵を1枚選んで展開する。絵は入口を北に向けて描いてあり、rng で半々に左へ90度回して入口を西の街路へ向ける。左右の反転も半々で選ぶ
func planFacility(loader *maptemplate.TemplateLoader, fac rawschema.FacilityId, seed uint64, rng *rand.Rand) ([][]maptemplate.MapCell, error) {
	return planFacilityTurned(loader, fac, seed, rng, 1-rng.IntN(2))
}

// planFacilityTurned は施設 fac の絵を1枚選び、左回りに turns 回だけ回して展開する。左右の反転は rng で半々に選ぶ
func planFacilityTurned(loader *maptemplate.TemplateLoader, fac rawschema.FacilityId, seed uint64, rng *rand.Rand, turns int) ([][]maptemplate.MapCell, error) {
	_, cells, err := loader.FacilityChunk(fac, seed)
	if err != nil {
		return nil, err
	}
	return maptemplate.TransformCells(cells, turns, rng.IntN(2) == 0), nil
}

// cachedPropRows は施設の絵のマスの id から置物の行を引く関数を返す。同じ id は一度だけ引く
func cachedPropRows(raws rawschema.Raws) func(id rawschema.PropId) (rawschema.Prop, error) {
	rows := map[rawschema.PropId]rawschema.Prop{}
	return func(id rawschema.PropId) (rawschema.Prop, error) {
		if p, ok := rows[id]; ok {
			return p, nil
		}
		p, err := raw.GetProp(raws, id)
		if err != nil {
			return rawschema.Prop{}, err
		}
		rows[id] = p
		return p, nil
	}
}

// centerOrigin は絵 cells をチャンクの真ん中に置く原点を、チャンク内の座標で返す
func centerOrigin(g chunkGeom, cells [][]maptemplate.MapCell) plane.Coord[consts.Tile] {
	return plane.Coord[consts.Tile]{X: g.chunkW/2 - consts.Tile(len(cells[0]))/2, Y: g.chunkH/2 - consts.Tile(len(cells))/2}
}

// spawnFacility は施設の絵のマスを、チャンク内の区画の左上 (ox, oy) から実体として置く。
// 扉は左右か上下の壁から向きを決める。
// 壁判定の関数と占有したマスを返し、後段の街路の敵が建物の上に湧かないようにする
func spawnFacility(world w.World, g chunkGeom, cells [][]maptemplate.MapCell, ox, oy consts.Tile, fac rawschema.FacilityId, danger consts.Danger, seed uint64, p gc.FacilityParams) (func(lx, ly consts.Tile) bool, map[plane.Coord[consts.Tile]]bool, error) {
	if int(oy)+len(cells) > int(g.chunkH) || int(ox)+len(cells[0]) > int(g.chunkW) {
		return nil, nil, fmt.Errorf("facility %q %dx%d at %d,%d, chunk %dx%d: %w", fac, len(cells[0]), len(cells), ox, oy, g.chunkW, g.chunkH, errFacilityOutOfChunk)
	}

	tileRows := map[rawschema.TileId]rawschema.Tile{}
	tileOf := func(id rawschema.TileId) (rawschema.Tile, error) {
		if t, ok := tileRows[id]; ok {
			return t, nil
		}
		t, err := raw.GetTile(world.Resources.RawMaster, id)
		if err != nil {
			return rawschema.Tile{}, err
		}
		tileRows[id] = t
		return t, nil
	}
	inBounds := func(x, y int) bool { return y >= 0 && y < len(cells) && x >= 0 && x < len(cells[y]) }
	wallAt := func(x, y int) bool {
		if !inBounds(x, y) || cells[y][x].Terrain == maptemplate.GroundTerrain {
			return false
		}
		t, err := tileOf(rawschema.TileId(cells[y][x].Terrain))
		return err == nil && t.Passable == nil
	}

	propOf := cachedPropRows(world.Resources.RawMaster)
	propBlocksPass := func(id string) (bool, error) {
		if id == "" {
			return false, nil
		}
		prop, err := propOf(rawschema.PropId(id))
		if err != nil {
			return false, err
		}
		return prop.Passable == nil, nil
	}

	// 扉の隣には扉や窓が並ぶので、通行を塞ぐ置物も壁と同じく向きを決める側に数える
	blocks := func(x, y int) (bool, error) {
		if !inBounds(x, y) {
			return false, nil
		}
		if wallAt(x, y) {
			return true, nil
		}
		b, err := propBlocksPass(cells[y][x].Prop)
		if err != nil {
			return false, fmt.Errorf("facility %q prop at %d,%d: %w", fac, x, y, err)
		}
		return b, nil
	}

	door := doorOf(world.Resources.RawMaster)
	tiles := g.tiles.get()
	occupied := make(map[plane.Coord[consts.Tile]]bool)
	lootRNG := rand.New(rand.NewPCG(seed, 0x4))
	beingRNG := rand.New(rand.NewPCG(seed, 0x5))
	for y, row := range cells {
		for x, cell := range row {
			pos := plane.Coord[consts.Tile]{X: g.offsetX + ox + consts.Tile(x), Y: g.offsetY + oy + consts.Tile(y)}
			occupied[pos] = true

			if cell.Terrain == maptemplate.GroundTerrain {
				if err := checkFacilityGround(world, tiles, pos, tileOf); err != nil {
					return nil, nil, fmt.Errorf("facility %q at %d,%d: %w", fac, x, y, err)
				}
			} else {
				t, err := tileOf(rawschema.TileId(cell.Terrain))
				if err != nil {
					return nil, nil, fmt.Errorf("facility %q tile at %d,%d: %w", fac, x, y, err)
				}
				if err := spawnFacilityTile(world, tiles, pos, t); err != nil {
					return nil, nil, err
				}
			}
			orientation := gc.DoorOrientationHorizontal
			left, err := blocks(x-1, y)
			if err != nil {
				return nil, nil, err
			}
			right, err := blocks(x+1, y)
			if err != nil {
				return nil, nil, err
			}
			if left && right {
				orientation = gc.DoorOrientationVertical
			}
			if err := spawnFacilityCell(world, g.tiles, cell, door(cell), pos, orientation, fac, danger, p, lootRNG, beingRNG); err != nil {
				return nil, nil, err
			}
		}
	}

	// 残骸は施設の置物をすべて置いてから乗り物に置き換える。先に置き換えると、あとから置く置物と車体が重なる。
	// ストリームは戦利品の 0x4、敵の 0x5、建物の扉の 0x6 と分ける
	if err := replaceWrecks(world, occupied, rand.New(rand.NewPCG(seed, 0x7))); err != nil {
		return nil, nil, fmt.Errorf("facility %q wreck: %w", fac, err)
	}

	isWall := func(lx, ly consts.Tile) bool { return wallAt(int(lx-ox), int(ly-oy)) }
	return isWall, occupied, nil
}

// replaceWrecks は施設のマス area に置いた残骸を、上から下、左から右の順に乗り物へ置き換える。順を決めて同じ種から同じ傷みにする。
// 車体は area の中に収める。施設の外は街区の塀や道があとから置かれ、車体と重なる
func replaceWrecks(world w.World, area query.TileSet, rng *rand.Rand) error {
	var wrecks []ecs.Entity
	q := query.ActiveFilter2[gc.Wreck, gc.GridElement](world).Query()
	for q.Next() {
		_, g := q.Get()
		if area[g.Coord] {
			wrecks = append(wrecks, q.Entity())
		}
	}
	slices.SortFunc(wrecks, func(a, b ecs.Entity) int {
		ca, cb := world.Components.GridElement.Get(a).Coord, world.Components.GridElement.Get(b).Coord
		if ca.Y != cb.Y {
			return cmp.Compare(ca.Y, cb.Y)
		}
		return cmp.Compare(ca.X, cb.X)
	})
	for _, wreck := range wrecks {
		if _, _, err := lifecycle.ReplaceWreck(world, wreck, area, rng); err != nil {
			return err
		}
	}
	return nil
}

// checkFacilityGround は下地を残すマス pos の下に、土の地面のタイルが置かれていることを確かめる
func checkFacilityGround(world w.World, tiles map[gc.GridElement]ecs.Entity, pos plane.Coord[consts.Tile], tileOf func(rawschema.TileId) (rawschema.Tile, error)) error {
	e, ok := tiles[gc.GridElement{Coord: pos}]
	if !ok {
		return errFacilityGroundNotEarth
	}
	id, ok := query.TileIDOf(world, e)
	if !ok {
		return errFacilityGroundNotEarth
	}
	t, err := tileOf(id)
	if err != nil {
		return err
	}
	if t.Earth == nil || !*t.Earth {
		return errFacilityGroundNotEarth
	}
	return nil
}

// spawnFacilityTile はタイルの行 t を pos へ置く。行の生成の仕様が別のタイルを指せばそれを置き、オートタイルしないタイルは添字を付けない
func spawnFacilityTile(world w.World, tiles map[gc.GridElement]ecs.Entity, pos plane.Coord[consts.Tile], t rawschema.Tile) error {
	name := t.Id
	if t.Spawn != nil && t.Spawn.Tile != nil {
		name = *t.Spawn.Tile
	}
	var index *int
	if t.Spawn != nil && t.Spawn.Autotile {
		index = new(0)
	}
	if _, err := replaceTileIndexed(world, tiles, pos, name, index); err != nil {
		return fmt.Errorf("failed to place facility tile (x=%d, y=%d): %w", pos.X, pos.Y, err)
	}
	return nil
}

// spawnFacilityCell はマスの扉、家具と収納の中身、地面の飾り、床の戦利品、敵を pos へ置く。isDoor はマスの置物が扉か。扉の向きは呼び出し側が壁から決める
func spawnFacilityCell(world w.World, ix *tileIndex, cell maptemplate.MapCell, isDoor bool, pos plane.Coord[consts.Tile], orientation gc.DoorOrientation, fac rawschema.FacilityId, danger consts.Danger, p gc.FacilityParams, lootRNG, beingRNG *rand.Rand) error {
	switch {
	case isDoor:
		door, err := lifecycle.SpawnDoor(world, rawschema.PropId(cell.Prop), pos, orientation)
		if err != nil {
			return fmt.Errorf("failed to place facility door at %d,%d: %w", pos.X, pos.Y, err)
		}
		ix.addProp(door, pos)
	case cell.Prop != "" && !ix.hasProp(pos):
		ent, err := lifecycle.SpawnProp(world, rawschema.PropId(cell.Prop), pos.X, pos.Y)
		if err != nil {
			return fmt.Errorf("failed to place facility prop (%s at %d,%d): %w", cell.Prop, pos.X, pos.Y, err)
		}
		ix.addProp(ent, pos)
		if err := populateStorageLoot(world, ent, rawschema.PropId(cell.Prop), rawschema.ItemTableId(cell.LootTable), fac, p.LootMultiplier, lootRNG); err != nil {
			return fmt.Errorf("failed to populate storage loot (%s): %w", cell.Prop, err)
		}
	}
	if cell.Decor != "" {
		decor, err := lifecycle.SpawnDecor(world, rawschema.DecorId(cell.Decor), pos.X, pos.Y)
		if err != nil {
			return fmt.Errorf("failed to place facility decor (%s at %d,%d): %w", cell.Decor, pos.X, pos.Y, err)
		}
		ix.addProp(decor, pos)
	}
	for range random.Scale(lootRNG, cell.ItemCount, p.LootMultiplier) {
		if err := spawnFieldLoot(world, rawschema.ItemGroupId(cell.ItemGroup), pos, lootRNG); err != nil {
			return fmt.Errorf("failed to place field loot (%s at %d,%d): %w", cell.ItemGroup, pos.X, pos.Y, err)
		}
	}
	if cell.Being && p.EnemyMultiplier > 0 && (p.EnemyMultiplier >= 1 || beingRNG.Float64() < p.EnemyMultiplier) {
		if err := spawnFacilityBeing(world, fac, danger, pos, beingRNG); err != nil {
			return fmt.Errorf("failed to place being of facility %q at %d,%d: %w", fac, pos.X, pos.Y, err)
		}
	}
	return nil
}

// voidEnclosedTall は、直交と斜めの近傍8マスに通れる地形が無い高さのある地形を虚空にする。壁のオートタイルは部屋を囲む細い輪郭を
// 前提にするので、厚い壁の塊の内側を虚空にして描き崩れを防ぐ。マスの外は outsidePassable が通れると返す座標だけを通れるものとして
// 数える。家具の乗った壁は残す
func voidEnclosedTall(cells [][]maptemplate.MapCell, blocks, isTall func(terrain string) bool, outsidePassable func(x, y int) bool) {
	passable := func(x, y int) bool {
		if y < 0 || y >= len(cells) || x < 0 || x >= len(cells[y]) {
			return outsidePassable(x, y)
		}
		return !blocks(cells[y][x].Terrain)
	}
	var enclosed [][2]int
	for y, row := range cells {
		for x, c := range row {
			if !isTall(c.Terrain) || c.Prop != "" {
				continue
			}
			open := false
			for dy := -1; dy <= 1 && !open; dy++ {
				for dx := -1; dx <= 1 && !open; dx++ {
					open = (dx != 0 || dy != 0) && passable(x+dx, y+dy)
				}
			}
			if !open {
				enclosed = append(enclosed, [2]int{x, y})
			}
		}
	}
	for _, p := range enclosed {
		cells[p[1]][p[0]] = maptemplate.MapCell{Terrain: consts.TileNameVoid}
	}
}

// tileIsTall は地形 terrain が高さのあるタイルかを raw のタイルの行から返す
func tileIsTall(raws rawschema.Raws) func(terrain string) bool {
	tall := map[rawschema.TileId]bool{}
	tiles := raw.PtrSlice(raws.Tiles)
	for i := range tiles {
		tall[tiles[i].Id] = raw.TileIsTall(tiles[i])
	}
	return func(terrain string) bool { return tall[rawschema.TileId(terrain)] }
}

// tileBlocksPass は地形 terrain が通れないかを raw のタイルの行から返す。行の無い地形は通れないとする
func tileBlocksPass(raws rawschema.Raws) func(terrain string) bool {
	blocks := map[rawschema.TileId]bool{}
	tiles := raw.PtrSlice(raws.Tiles)
	for i := range tiles {
		blocks[tiles[i].Id] = tiles[i].Passable == nil
	}
	return func(terrain string) bool {
		if terrain == maptemplate.GroundTerrain {
			return false
		}
		b, ok := blocks[rawschema.TileId(terrain)]
		return !ok || b
	}
}
