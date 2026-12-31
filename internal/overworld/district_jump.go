package overworld

import (
	"errors"
	"fmt"
	"slices"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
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

// districtJumpSearch は北の区域を探す枠の数の上限
const districtJumpSearch = 100

// JumpToDistrict はプレイヤーの北で一番近い種類 id の区域まで帯を進め、プレイヤーを区域の南の端の
// 真ん中の列のすぐ外へ、乗り物をその隣へ置く。シフトは南端の行を捨てるので、シフトのたびにプレイヤーと
// 乗り物を1行北へ動かして中央の行に留める
func (dr *Driver) JumpToDistrict(world w.World, id rawschema.DistrictId) error {
	sb := query.GetSeamlessBand(world)
	wa := sb.GenParams.WideArea
	raws := world.Resources.RawMaster
	ds := districtsFrom(raws, wa)
	i := slices.IndexFunc(ds, func(d district) bool { return d.row.Id == id })
	if i < 0 {
		return fmt.Errorf("%w: %q", errDistrictNotFound, id)
	}

	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	chunkH := sb.ChunkH
	playerRow := sb.AbsChunkRow(world.Components.GridElement.Get(player).Y)

	r, ok := nearestDistrictNorth(newSiteFinder(world.Resources.RawMaster, sb.RunSeed, sb.Cols, sb.SpawnChunkY(), wa), i, playerRow)
	if !ok {
		return fmt.Errorf("%w: %q", errNoDistrictNorth, id)
	}

	for range playerRow - (r.anchor.Y + r.h) {
		world.Components.GridElement.Get(player).Y -= chunkH
		// 車体の設備も一緒に動かす。残すと南端の行に入って消え、容器の中身も失われる
		for _, vehicle := range query.VehiclesOnStage(world) {
			lifecycle.ShiftVehicle(world, vehicle, plane.Coord[consts.Tile]{Y: -chunkH})
		}
		dr.dropVehiclesInSouthRow(world)
		if err := dr.band.ShiftNorth(world, dr.gen); err != nil {
			return err
		}
	}
	sb.NorthIndex = dr.band.NorthIndex()
	query.InvalidateSpatialIndex(world)

	rowTop := world.Components.GridElement.Get(player).Y / chunkH * chunkH
	gate := plane.Coord[consts.Tile]{X: (r.anchor.X + r.w/2).Tiles(sb.ChunkW) + urbanStreetW/2, Y: rowTop}
	spawn := walkableSpawnNear(world, gate)
	if err := lifecycle.MovePlayerToPosition(world, spawn); err != nil {
		return err
	}
	near := spawn.Add(plane.Coord[consts.Tile]{X: query.BodySpawnOffset})
	return settleVehicles(world, func(ecs.Entity) plane.Coord[consts.Tile] { return near })
}

// settleVehicles は各乗り物を、start が返す位置から探して車体が空く場所へ、設備を相対位置ごと移す。停めているか
// 運転しているかは変えない。運転しているならプレイヤーを操縦盤の上へ移し、操縦盤に立っている決まりを保つ
func settleVehicles(world w.World, start func(vehicle ecs.Entity) plane.Coord[consts.Tile]) error {
	query.InvalidateSpatialIndex(world)
	for _, vehicle := range query.VehiclesOnStage(world) {
		to, ok := query.FindBodySpace(world, vehicle, start(vehicle), query.BodyShape(world, vehicle), query.BodySpawnReach)
		if !ok {
			// プレイヤーはもう操縦盤から離れたので、運転したまま残すと操縦盤に立っている決まりが崩れる
			lifecycle.StopDriving(world, vehicle)
			continue
		}
		lifecycle.ShiftVehicle(world, vehicle, to.Sub(world.Components.GridElement.Get(vehicle).Coord))
		if world.Components.Deployed.Has(vehicle) {
			continue
		}
		if seat, ok := query.VehicleControlsOf(world, vehicle); ok {
			if err := lifecycle.MovePlayerToPosition(world, world.Components.GridElement.Get(seat).Coord); err != nil {
				return err
			}
		}
	}
	query.InvalidateSpatialIndex(world)
	return nil
}

// nearestDistrictNorth は絶対チャンク行 playerRow より北にある種類 d の区域のうち、一番近いものを返す。
// 種類の違う区域との重なりや、リージョンが出さない区域は飛ばす。k は raw の行の順の種類の添字
func nearestDistrictNorth(q siteFinder, k int, playerRow consts.Chunk) (districtSite, bool) {
	start := plane.FloorDiv(playerRow, q.ds[k].spacing)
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
