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

// 部品を付け外しも溶接もできない理由
var (
	// ErrPartIntact は耐久の減っていない部品を溶接しようとしたことを表す
	ErrPartIntact  = errors.New("the part is not damaged")
	errNotPart     = errors.New("target is not a vehicle part")
	errNotWeldable = errors.New("the part cannot be welded")
	errCannotMount = errors.New("missing what is needed to mount the part")
	errCannotWeld  = errors.New("missing what is needed to weld the part")
)

// MountCheck は actor が部品 part を付け外しするのに要る物を確かめる。part が部品でなければ ok は偽
func MountCheck(world w.World, actor, part ecs.Entity) (RequirementCheck, bool) {
	if !world.Components.Deployable.Has(part) {
		return RequirementCheck{}, false
	}
	req := world.Components.Deployable.Get(part).Mount
	return CheckRequirements(world, actor, req, query.ToolGradesInReach(world, actor)), true
}

// RemovePart は actor が車体の部品 part を外し、actor のバックパックへ入れる。できなければ何も変えずに error を返す
func RemovePart(world w.World, actor, part ecs.Entity) error {
	check, ok := MountCheck(world, actor, part)
	if !ok || !query.IsPlacedPart(world, part) {
		return errNotPart
	}
	if !check.Met() {
		return errCannotMount
	}
	if len(query.GetStorageItems(world, part)) > 0 {
		return lifecycle.ErrFacilityNotEmpty
	}
	if err := consumeRequirements(world, actor, check); err != nil {
		return err
	}
	return lifecycle.RemoveFacility(world, part, actor)
}

// InstallPart は actor がバックパックの部品 item を、vehicle の車体の coord のマスへ付ける。できなければ何も変えずに error を返す
func InstallPart(world w.World, actor, vehicle, item ecs.Entity, coord plane.Coord[consts.Tile]) error {
	check, ok := MountCheck(world, actor, item)
	if !ok || !world.Components.LocationInBackpack.Has(item) || world.Components.LocationInBackpack.Get(item).Owner != actor {
		return errNotPart
	}
	if !check.Met() {
		return errCannotMount
	}
	if !lifecycle.PartLocationFree(world, vehicle, item, coord) {
		return lifecycle.ErrLocationTaken
	}
	if err := consumeRequirements(world, actor, check); err != nil {
		return err
	}
	_, err := lifecycle.PlaceFacility(world, vehicle, item, coord)
	return err
}

// MovePart は actor が車体の部品 part を、同じ車体 vehicle の coord のマスへ移す。付け外しと同じ物が要る。
// できなければ何も変えずに error を返す
func MovePart(world w.World, actor, vehicle, part ecs.Entity, coord plane.Coord[consts.Tile]) error {
	check, ok := MountCheck(world, actor, part)
	if !ok || !query.IsPlacedPart(world, part) {
		return errNotPart
	}
	if !check.Met() {
		return errCannotMount
	}
	if !lifecycle.PartLocationFree(world, vehicle, part, coord) {
		return lifecycle.ErrLocationTaken
	}
	if err := consumeRequirements(world, actor, check); err != nil {
		return err
	}
	return lifecycle.MoveFacility(world, vehicle, part, coord)
}

// WeldCheck は actor が部品 part を溶接するのに要る物を確かめる。part が溶接で直せる部品でなければ ok は偽
func WeldCheck(world w.World, actor, part ecs.Entity) (RequirementCheck, bool) {
	if !world.Components.Deployable.Has(part) || world.Components.Deployable.Get(part).Weld == nil {
		return RequirementCheck{}, false
	}
	req := *world.Components.Deployable.Get(part).Weld
	return CheckRequirements(world, actor, req, query.ToolGradesInReach(world, actor)), true
}

// WeldPart は actor が部品 part を溶接し、耐久を上限まで満たす。できなければ何も変えずに error を返す
func WeldPart(world w.World, actor, part ecs.Entity) error {
	check, ok := WeldCheck(world, actor, part)
	if !ok {
		return errNotWeldable
	}
	// 溶接で直せる部品は耐久を持つ。耐久を持たない部品は直す耐久が無い
	if !world.Components.Charge.Has(part) {
		return errNotWeldable
	}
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
