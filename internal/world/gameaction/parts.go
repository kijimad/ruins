package gameaction

import (
	"errors"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// 部品を付け外しも溶接もできない理由。呼び出し側とテストが errors.Is で同定できるよう sentinel にする
var (
	// ErrPartIntact は耐久の減っていない部品を溶接しようとしたことを表す
	ErrPartIntact  = errors.New("the part is not damaged")
	errNotPart     = errors.New("target is not a vehicle part")
	errNotWeldable = errors.New("the part cannot be welded")
	errCannotMount = errors.New("missing what is needed to mount the part")
	errCannotWeld  = errors.New("missing what is needed to weld the part")
)

// MountCheck は actor が部品 part を車体から外すか車体へ付けるのに要る物を確かめる。要る物は部品ごとの行の mount で、
// 外すのにも付けるのにも同じ物を使う。part が部品でなければ ok は偽
func MountCheck(world w.World, actor, part ecs.Entity) (RequirementCheck, bool) {
	if !world.Components.VehicleFrame.Has(part) {
		return RequirementCheck{}, false
	}
	req := world.Components.VehicleFrame.Get(part).Mount
	return CheckRequirements(world, actor, req, query.ToolGradesInReach(world, actor)), true
}

// RemovePart は actor が車体の部品 frame を外し、耐久を持ったまま actor のバックパックへ入れる。
// 車体に付いた部品でないか、要る物が揃っていないか、部品の上に設備が載っていれば何も変えずに error を返す
func RemovePart(world w.World, actor, frame ecs.Entity) error {
	check, ok := MountCheck(world, actor, frame)
	if !ok || !query.IsPlacedFrame(world, frame) {
		return errNotPart
	}
	if !check.Met() {
		return errCannotMount
	}
	if _, onTop := query.FacilityAt(world, world.Components.GridElement.Get(frame).Coord); onTop {
		return lifecycle.ErrFrameUnderFacility
	}
	if err := consumeRequirements(world, actor, check); err != nil {
		return err
	}
	return lifecycle.RemoveFrame(world, frame, actor)
}

// InstallPart は actor がバックパックの部品 item を、vehicle の車体の coord の空いたマスへ付ける。
// 要る物が揃っていないか、actor の持ち物でないか、マスに合わない部品か、マスに部品か物があれば何も変えずに error を返す
func InstallPart(world w.World, actor, vehicle, item ecs.Entity, coord plane.Coord[consts.Tile]) error {
	check, ok := MountCheck(world, actor, item)
	if !ok {
		return errNotPart
	}
	if !check.Met() {
		return errCannotMount
	}
	if !world.Components.LocationInBackpack.Has(item) || world.Components.LocationInBackpack.Get(item).Owner != actor {
		return lifecycle.ErrNotFrame
	}
	slot, inBody := query.SlotAt(world, vehicle, coord)
	if !inBody || slot.Frame != world.Components.ItemSource.Get(item).ID {
		return lifecycle.ErrFrameKindMismatch
	}
	if !query.NewBodyView(world, vehicle).SlotMissing(coord) {
		return lifecycle.ErrSlotFilled
	}
	if err := consumeRequirements(world, actor, check); err != nil {
		return err
	}
	return lifecycle.InstallFrame(world, vehicle, item, actor, coord)
}

// WeldCheck は actor が部品 part を溶接するのに要る物を確かめる。part が溶接で直せる部品でなければ ok は偽
func WeldCheck(world w.World, actor, part ecs.Entity) (RequirementCheck, bool) {
	if !world.Components.VehicleFrame.Has(part) || world.Components.VehicleFrame.Get(part).Weld == nil {
		return RequirementCheck{}, false
	}
	req := *world.Components.VehicleFrame.Get(part).Weld
	return CheckRequirements(world, actor, req, query.ToolGradesInReach(world, actor)), true
}

// WeldPart は actor が部品 part を溶接し、耐久を上限まで満たす。actor の立つ車体に付いた部品も、actor のバックパックの部品も
// 同じに直す。傷みの深さによらず要る物は同じ。溶接で直せないか、そのどちらでもないか、傷んでいないか、要る物が揃っていなければ
// 何も変えずに error を返す
func WeldPart(world w.World, actor, part ecs.Entity) error {
	check, ok := WeldCheck(world, actor, part)
	if !ok {
		return errNotWeldable
	}
	if !withinWork(world, actor, part) {
		return errNotPart
	}
	// 部品の行は耐久を必ず持つ。CUE の deployable.frame の条件で守る
	charge := world.Components.Charge.Get(part)
	if charge.Current >= charge.Max {
		return ErrPartIntact
	}
	if !check.Met() {
		return errCannotWeld
	}
	if err := consumeRequirements(world, actor, check); err != nil {
		return err
	}
	charge.Current = charge.Max
	return nil
}

// withinWork は部品 part が、actor のバックパックにあるか、actor の立つ乗り物の車体に付いているかを返す
func withinWork(world w.World, actor, part ecs.Entity) bool {
	if world.Components.LocationInBackpack.Has(part) {
		return world.Components.LocationInBackpack.Get(part).Owner == actor
	}
	vehicle, ok := query.FacilityVehicle(world, part)
	if !ok || !query.IsPlacedFrame(world, part) || !world.Components.GridElement.Has(actor) {
		return false
	}
	return query.InVehicleBody(world, vehicle, world.Components.GridElement.Get(actor).Coord)
}
