package overworld

import (
	"errors"
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

var (
	// errDistrictNotFound は raw に無い区域の種類を指定したときに返す
	errDistrictNotFound = errors.New("district not found")
	// errNoDistrictNorth は北に区域が見つからないときに返す
	errNoDistrictNorth = errors.New("no district to the north")
)

// districtJumpSearch は北の区域を探すリージョンの数の上限
const districtJumpSearch = 100

// JumpToDistrict はプレイヤーの北で一番近い種類 id の区域まで帯を進め、プレイヤーを区域の南の端の
// 真ん中の列のすぐ外へ、キューブをその隣へ置く。シフトは南端の行を捨てるので、シフトのたびにプレイヤーと
// キューブを1行北へ動かして中央の行に留める
func (dr *Driver) JumpToDistrict(world w.World, id string) error {
	raws := world.Resources.RawMaster
	var target *district
	for _, d := range districtsFrom(raws) {
		if d.row.Id == id {
			target = &d
			break
		}
	}
	if target == nil {
		return fmt.Errorf("%w: %q", errDistrictNotFound, id)
	}

	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	sb := query.GetSeamlessBand(world)
	chunkH := sb.ChunkH
	playerRow := sb.AbsChunkRow(world.Components.GridElement.Get(player).Y)

	r, ok := nearestDistrictNorth(raws, *target, sb.RunSeed, playerRow, sb.Cols, sb.SpawnChunkY())
	if !ok {
		return fmt.Errorf("%w: %q", errNoDistrictNorth, id)
	}

	for range playerRow - (r.anchor.Y + r.h) {
		world.Components.GridElement.Get(player).Y -= chunkH
		cubes := query.ActiveFilter2[gc.GridElement, gc.Cube](world).Query()
		for cubes.Next() {
			world.Components.GridElement.Get(cubes.Entity()).Y -= chunkH
		}
		if err := dr.band.ShiftNorth(world, dr.gen); err != nil {
			return err
		}
	}
	sb.NorthIndex = dr.band.NorthIndex()
	query.InvalidateSpatialIndex(world)

	rowTop := world.Components.GridElement.Get(player).Y / chunkH * chunkH
	gate := consts.Coord[consts.Tile]{X: (r.anchor.X + r.w/2).Tiles(sb.ChunkW) + urbanStreetW/2, Y: rowTop}
	spawn := walkableSpawnNear(world, gate, nil)
	if err := lifecycle.MovePlayerToPosition(world, spawn); err != nil {
		return err
	}
	// 置物や落ちている物の上に置くと、キューブに塞がれて触れなくなる
	taken := map[consts.Coord[consts.Tile]]bool{spawn: true}
	onField := query.ActiveFilter2[gc.GridElement, gc.LocationOnField](world).Without(ecs.C[gc.Cube]()).Query()
	for onField.Next() {
		taken[world.Components.GridElement.Get(onField.Entity()).Coord] = true
	}
	cubes := query.ActiveFilter2[gc.GridElement, gc.Cube](world).Query()
	for cubes.Next() {
		pos := walkableSpawnNear(world, spawn.Add(consts.Coord[consts.Tile]{X: 2}), taken)
		taken[pos] = true
		world.Components.GridElement.Get(cubes.Entity()).Coord = pos
	}
	query.InvalidateSpatialIndex(world)
	query.GetVisionState(world).RequestUpdate()
	return nil
}

// nearestDistrictNorth は絶対チャンク行 playerRow より北にある種類 d の区域のうち、一番近いものを返す。
// 種類の違う区域との重なりや、出る範囲の外にあって出ない区域は飛ばす
func nearestDistrictNorth(raws rawschema.Raws, d district, runSeed uint64, playerRow, cols, spawnRow consts.Chunk) (districtRegion, bool) {
	higher := higherThan(districtsFrom(raws), d)
	start := consts.FloorDiv(playerRow, consts.Chunk(d.row.Spacing))
	for i := range consts.Chunk(districtJumpSearch) {
		r := d.regionIn(runSeed, start-i, cols)
		if r.anchor.Y+r.h >= playerRow {
			continue
		}
		if r.shows(higher, runSeed, cols, spawnRow) {
			return r, true
		}
	}
	return districtRegion{}, false
}
