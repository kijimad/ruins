package gameaction

import (
	"errors"

	gc "github.com/kijimaD/ruins/internal/components"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// 部品を直せない理由。呼び出し側とテストが errors.Is で同定できるよう sentinel にする
var (
	// ErrNoSparePart は取り替える同じ種類の部品を持っていないことを表す。プレイヤーに知らせる理由なので公開する
	ErrNoSparePart = errors.New("no spare part of the same kind")
	// ErrPartIntact は耐久の減っていない部品を溶接しようとしたことを表す
	ErrPartIntact    = errors.New("the part is not damaged")
	errNotPart       = errors.New("target is not a vehicle part")
	errNotWeldable   = errors.New("the part cannot be welded")
	errCannotReplace = errors.New("missing what is needed to replace the part")
	errCannotWeld    = errors.New("missing what is needed to weld the part")
)

// ReplaceCheck は actor が車体の枠 frame を取り替えるのに要る物を確かめる。frame が枠でなければ ok は偽
func ReplaceCheck(world w.World, actor, frame ecs.Entity) (RequirementCheck, bool) {
	if !world.Components.VehicleFrame.Has(frame) {
		return RequirementCheck{}, false
	}
	req := world.Components.VehicleFrame.Get(frame).Replace
	return CheckRequirements(world, actor, req, query.ToolGradesInReach(world, actor)), true
}

// ReplacePart は actor が車体の枠 frame を、バックパックの同じ種類で耐久のより多い部品のうち一番多い物と取り替え、付けた部品を返す。
// 外した部品は傷んだまま actor のバックパックへ入る。要る物が揃っていないか、部品を持っていなければ何も変えずに error を返す
func ReplacePart(world w.World, actor, frame ecs.Entity) (ecs.Entity, error) {
	check, ok := ReplaceCheck(world, actor, frame)
	if !ok {
		return gc.InvalidEntity, errNotPart
	}
	if !check.Met() {
		return gc.InvalidEntity, errCannotReplace
	}
	spare, ok := query.SparePart(world, actor, frame)
	if !ok {
		return gc.InvalidEntity, ErrNoSparePart
	}
	if err := consumeRequirements(world, actor, check); err != nil {
		return gc.InvalidEntity, err
	}
	if err := lifecycle.SwapFrame(world, frame, spare, actor); err != nil {
		return gc.InvalidEntity, err
	}
	return spare, nil
}

// WeldCheck は actor が車体の枠 frame を外さずに溶接するのに要る物を確かめる。frame が溶接で直せる枠でなければ ok は偽
func WeldCheck(world w.World, actor, frame ecs.Entity) (RequirementCheck, bool) {
	if !world.Components.VehicleFrame.Has(frame) || world.Components.VehicleFrame.Get(frame).Weld == nil {
		return RequirementCheck{}, false
	}
	req := *world.Components.VehicleFrame.Get(frame).Weld
	return CheckRequirements(world, actor, req, query.ToolGradesInReach(world, actor)), true
}

// WeldPart は actor が車体の枠 frame を溶接し、耐久を上限まで満たす。傷みの深さによらず要る物は同じ。
// 溶接で直せないか、傷んでいないか、要る物が揃っていなければ何も変えずに error を返す
func WeldPart(world w.World, actor, frame ecs.Entity) error {
	check, ok := WeldCheck(world, actor, frame)
	if !ok {
		return errNotWeldable
	}
	// 枠の行は耐久を必ず持つ。CUE の deployable.frame の条件で守る
	charge := world.Components.Charge.Get(frame)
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
