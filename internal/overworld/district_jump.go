package overworld

import (
	"errors"
	"fmt"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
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

// districtJumpSearch は北の区域を探す枠の数の上限
const districtJumpSearch = 100

// JumpToDistrict はプレイヤーの北で一番近い種類 id の区域まで帯を進め、プレイヤーを区域の南の端の
// 真ん中の列のすぐ外へ、キューブをその隣へ置く。シフトは南端の行を捨てるので、シフトのたびにプレイヤーと
// キューブを1行北へ動かして中央の行に留める
func (dr *Driver) JumpToDistrict(world w.World, id string) error {
	raws := world.Resources.RawMaster
	ds := districtsFrom(raws)
	i := slices.IndexFunc(ds, func(d district) bool { return d.row.Id == id })
	if i < 0 {
		return fmt.Errorf("%w: %q", errDistrictNotFound, id)
	}

	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	sb := query.GetSeamlessBand(world)
	chunkH := sb.ChunkH
	playerRow := sb.AbsChunkRow(world.Components.GridElement.Get(player).Y)

	r, ok := nearestDistrictNorth(newSiteFinder(world.Resources.RawMaster, sb.RunSeed, sb.Cols, sb.SpawnChunkY()), i, playerRow)
	if !ok {
		return fmt.Errorf("%w: %q", errNoDistrictNorth, id)
	}

	for range playerRow - (r.anchor.Y + r.h) {
		world.Components.GridElement.Get(player).Y -= chunkH
		// 車体の設備も一緒に動かす。残すと南端の行に入って消え、容器の中身も失われる
		for _, cube := range activeCubes(world) {
			lifecycle.ShiftCube(world, cube, consts.Coord[consts.Tile]{Y: -chunkH})
		}
		dr.dropCubesInSouthRow(world)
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
	// 車体が空く場所へ、設備を相対位置ごと移す。停めているか運転しているかは変えない。運転しているなら
	// プレイヤーを運転席の上へ移し、運転席に立っている決まりを保つ
	query.InvalidateSpatialIndex(world)
	for _, cube := range activeCubes(world) {
		r := query.CubeBodyRange(world, cube)
		to, ok := query.FindBodySpace(world, cube, spawn.Add(consts.Coord[consts.Tile]{X: cubeSpawnOffset + r - consts.CubeBodyBaseRange}), r, cubeSpawnReach)
		if !ok {
			// プレイヤーはもう運転席から離れたので、運転したまま残すと運転席に立っている決まりが崩れる
			lifecycle.StopDriving(world, cube)
			continue
		}
		lifecycle.ShiftCube(world, cube, to.Sub(world.Components.GridElement.Get(cube).Coord))
		if world.Components.Deployed.Has(cube) {
			continue
		}
		for _, f := range query.BodyFacilities(world, cube) {
			if world.Components.DriverSeat.Has(f) {
				if err := lifecycle.MovePlayerToPosition(world, world.Components.GridElement.Get(f).Coord); err != nil {
					return err
				}
			}
		}
	}
	query.InvalidateSpatialIndex(world)
	query.GetVisionState(world).RequestUpdate()
	return nil
}

// nearestDistrictNorth は絶対チャンク行 playerRow より北にある種類 d の区域のうち、一番近いものを返す。
// 種類の違う区域との重なりや、リージョンが出さない区域は飛ばす。k は raw の行の順の種類の添字
func nearestDistrictNorth(q siteFinder, k int, playerRow consts.Chunk) (districtSite, bool) {
	start := consts.FloorDiv(playerRow, consts.Chunk(q.ds[k].row.Spacing))
	for i := range consts.Chunk(districtJumpSearch) {
		r := q.site(k, start-i)
		if r.anchor.Y+r.h >= playerRow {
			continue
		}
		if q.shows(r, k) {
			return r, true
		}
	}
	return districtSite{}, false
}

// activeCubes は現ステージのキューブを集めて返す。動かす前に集め、クエリの反復中に構造を変えない
func activeCubes(world w.World) []ecs.Entity {
	var out []ecs.Entity
	q := query.ActiveFilter1[gc.Cube](world).Query()
	for q.Next() {
		out = append(out, q.Entity())
	}
	return out
}
