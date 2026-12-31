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
// 外すのにも付けるのにも同じ物を使う。mount を持たない部品は何も要らない。part が部品でなければ ok は偽
func MountCheck(world w.World, actor, part ecs.Entity) (RequirementCheck, bool) {
	if !world.Components.Deployable.Has(part) {
		return RequirementCheck{}, false
	}
	req := world.Components.Deployable.Get(part).Mount
	return CheckRequirements(world, actor, req, query.ToolGradesInReach(world, actor)), true
}

// RemovePart は actor が車体の部品 part を外し、耐久を持ったまま actor のバックパックへ入れる。
// 車体に付いた部品でないか、要る物が揃っていないか、収納に中身が残っていれば何も変えずに error を返す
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

// InstallPart は actor がバックパックの部品 item を、vehicle の車体の coord のマスへ付ける。
// 要る物が揃っていないか、actor の持ち物でないか、そのマスで item の付く場所が空いていなければ何も変えずに error を返す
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

// WeldCheck は actor が部品 part を溶接するのに要る物を確かめる。part が溶接で直せる部品でなければ ok は偽
func WeldCheck(world w.World, actor, part ecs.Entity) (RequirementCheck, bool) {
	if !world.Components.Deployable.Has(part) || world.Components.Deployable.Get(part).Weld == nil {
		return RequirementCheck{}, false
	}
	req := *world.Components.Deployable.Get(part).Weld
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

// withinWork は部品 part が、actor のバックパックにあるか、actor の立つ乗り物の車体に付いているかを返す
func withinWork(world w.World, actor, part ecs.Entity) bool {
	if world.Components.LocationInBackpack.Has(part) {
		return world.Components.LocationInBackpack.Get(part).Owner == actor
	}
	vehicle, ok := query.FacilityVehicle(world, part)
	if !ok || !query.IsPlacedPart(world, part) || !world.Components.GridElement.Has(actor) {
		return false
	}
	return query.InVehicleBody(world, vehicle, world.Components.GridElement.Get(actor).Coord)
}
