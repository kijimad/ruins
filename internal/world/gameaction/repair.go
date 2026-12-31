package gameaction

import (
	"errors"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// 修理のエラー。呼び出し側とテストが errors.Is で同定できるよう sentinel にする。
var (
	// ErrNotRepairable は対象が直し方を持たないことを表す。行動の検証も同じ値を返す
	ErrNotRepairable = errors.New("target is not repairable")
	errCannotRepair  = errors.New("missing what is needed to repair")
	// ErrNoSpaceForRepair は直した乗り物を停める所が無いことを表す。プレイヤーに知らせる理由なので公開する
	ErrNoSpaceForRepair = errors.New("no space for the repaired vehicle")
)

// RepairCheck は actor が壊れた置物 target を直すのに要る物を確かめる。target が直せる物でなければ ok は偽
func RepairCheck(world w.World, actor, target ecs.Entity) (RequirementCheck, bool) {
	if !world.Components.Repair.Has(target) {
		return RequirementCheck{}, false
	}
	req := world.Components.Repair.Get(target).Requires
	return CheckRequirements(world, actor, req, query.ToolGradesInReach(world, actor)), true
}

// RepairSpot は壊れた置物 target を直した乗り物を停める位置を、置物のあったマスから探して返す。
// 直せる物でなければ ErrNotRepairable を、車体が空く所が無ければ ErrNoSpaceForRepair を返す
func RepairSpot(world w.World, target ecs.Entity) (plane.Coord[consts.Tile], error) {
	if !world.Components.Repair.Has(target) {
		return plane.Coord[consts.Tile]{}, ErrNotRepairable
	}
	row, err := raw.GetVehicle(world.Resources.RawMaster, world.Components.Repair.Get(target).Into)
	if err != nil {
		return plane.Coord[consts.Tile]{}, err
	}
	from := world.Components.GridElement.Get(target).Coord
	at, ok := query.FindBodySpace(world, target, from, raw.VehicleBodyShape(row), query.BodySpawnReach)
	if !ok {
		return plane.Coord[consts.Tile]{}, ErrNoSpaceForRepair
	}
	return at, nil
}

// Repair は actor が壊れた置物 target を直し、出来た乗り物を返す。要る物が揃っていれば材料を使い、置物を消して、
// RepairSpot の位置へ乗り物を停める。揃っていないか、停める所が無いか、乗り物を作れなければ何も変えずに error を返す
func Repair(world w.World, actor, target ecs.Entity) (ecs.Entity, error) {
	check, ok := RepairCheck(world, actor, target)
	if !ok {
		return gc.InvalidEntity, ErrNotRepairable
	}
	if !check.Met() {
		return gc.InvalidEntity, errCannotRepair
	}
	at, err := RepairSpot(world, target)
	if err != nil {
		return gc.InvalidEntity, err
	}
	into := world.Components.Repair.Get(target).Into
	if _, err := raw.NewVehicleSpec(world.Resources.RawMaster, into); err != nil {
		return gc.InvalidEntity, err
	}
	if err := consumeRequirements(world, actor, check); err != nil {
		return gc.InvalidEntity, err
	}
	lifecycle.Destroy(world, []ecs.Entity{target})
	return lifecycle.SpawnVehicle(world, into, at)
}
