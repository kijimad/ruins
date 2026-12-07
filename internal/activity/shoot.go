package activity

import (
	"fmt"
	"math"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/geometry"
	"github.com/kijimaD/ruins/internal/i18n"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// 射撃システムの定数
const (
	CoverPenaltyPerObject = 15 // 射線上の遮蔽物1つにつきの命中率ペナルティ(%)
)

// ShootBehavior は射撃アクティビティの実装
type ShootBehavior struct{}

// Info はBehaviorの実装
func (sb *ShootBehavior) Info() Info {
	return Info{
		Name:            "Shoot",
		Description:     "Attack an enemy from range",
		Interruptible:   false,
		Resumable:       false,
		ActionPointCost: consts.StandardActionCost,
	}
}

// Name はBehaviorの実装
func (sb *ShootBehavior) Name() gc.BehaviorName {
	return gc.BehaviorShoot
}

// NewShootActivity は射撃対象を指定して射撃アクティビティを組む。
func NewShootActivity(target ecs.Entity) *gc.Activity {
	comp := NewActivity(gc.BehaviorShoot, 0)
	comp.Params = &gc.ShootParams{Target: target}
	return comp
}

// Validate は射撃の検証を行う
func (sb *ShootBehavior) Validate(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.ShootParams)
	if !ok {
		return ErrParamsTypeMismatch
	}
	if world.Components.Dead.Has(actor) {
		return ErrAttackerDead
	}
	// 対象は CanShootTarget が事前に絞る。存在しない・死亡はここでは選べないので、
	// 発火するのは選択後の消失など不変条件違反。システムエラーとして伝播させる
	if !world.Components.GridElement.Has(p.Target) {
		return fmt.Errorf("target has no position")
	}
	if world.Components.Dead.Has(p.Target) {
		return fmt.Errorf("target is already dead")
	}

	// 遠距離武器が装備されているか。CanShootTarget が事前に絞るので、手持ち欄不正も
	// 遠距離武器なしもここでは起こらない。発火したら不変条件違反なのでそのまま伝播させる
	fire, _, _, err := getEquippedFire(actor, world)
	if err != nil {
		return err
	}

	// 残弾チェック
	if fire.UsesAmmo() && fire.Magazine <= 0 {
		return fmt.Errorf("out of ammo")
	}

	// 射程・射線チェック
	distance := EntityDistance(actor, p.Target, world)
	rangeParams, rangeOK := world.Resources.SkillDefs.RangeParams(fire.AttackCategory)
	if !rangeOK {
		return fmt.Errorf("no ranged weapon equipped")
	}
	if distance > float64(rangeParams.MaxRange) {
		return fmt.Errorf("target is out of range")
	}

	// 射線上に壁がないか
	if blocked, _ := checkLineOfSight(actor, p.Target, world); blocked {
		return fmt.Errorf("line of sight is blocked")
	}

	return nil
}

// Start はBehaviorの実装
func (sb *ShootBehavior) Start(comp *gc.Activity, actor ecs.Entity, _ w.World) error {
	if p, ok := comp.Params.(*gc.ShootParams); ok {
		log.Debug("shoot started", "actor", actor, "target", p.Target)
	}
	return nil
}

// DoTurn は射撃の実行処理
func (sb *ShootBehavior) DoTurn(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.ShootParams)
	if !ok {
		return ErrParamsTypeMismatch
	}

	target := p.Target

	// 装備武器を取得
	fire, weaponName, weapon, err := getEquippedFire(actor, world)
	if err != nil {
		return err
	}

	accuracyBonus, damageBonus := fire.LoadedAccuracyBonus, fire.LoadedDamageBonus
	if fire.UsesAmmo() {
		fire.Magazine--
		// 撃ち切ったら装填の記録を消す。空の銃が最後に撃った弾種で別の束に分かれないようにする
		if fire.Magazine == 0 {
			fire.LoadedAmmo = ""
			fire.LoadedAccuracyBonus = 0
			fire.LoadedDamageBonus = 0
		}
	}

	// 命中率修正を計算（距離ペナルティ + 遮蔽ペナルティ + 弾薬修正）
	hitModifier := calculateRangedHitModifier(actor, target, fire, world)
	hitModifier += accuracyBonus

	// ダメージ適用（共通関数を使用）
	if err := applyAttackDamage(actor, target, world, weapon, fire, weaponName, hitModifier, damageBonus); err != nil {
		return err
	}

	Complete(comp)
	return nil
}

// Finish はBehaviorの実装
func (sb *ShootBehavior) Finish(_ *gc.Activity, actor ecs.Entity, _ w.World) error {
	log.Debug("shoot finished", "actor", actor)
	return nil
}

// Canceled はBehaviorの実装
func (sb *ShootBehavior) Canceled(comp *gc.Activity, actor ecs.Entity, _ w.World) error {
	log.Debug("shoot canceled", "actor", actor, "reason", comp.CancelReason)
	return nil
}

// getEquippedFire はプレイヤーの装備中の遠距離武器のFireと武器名と武器の実体を取得する
func getEquippedFire(actor ecs.Entity, world w.World) (*gc.Fire, i18n.Msgid, ecs.Entity, error) {
	weapon, ok := query.SelectedHeld(world, actor)
	if !ok {
		return nil, "", gc.InvalidEntity, ErrShootNoFireWeapon
	}

	fire, name, err := query.GetFireFromWeapon(world, weapon)
	if err != nil {
		return nil, "", gc.InvalidEntity, ErrShootNoFireWeapon
	}
	return fire, name, weapon, nil
}

// calculateRangedHitModifier は距離と遮蔽による命中率修正を計算する
func calculateRangedHitModifier(actor, target ecs.Entity, attack gc.Attacker, world w.World) int {
	modifier := 0

	// 距離ペナルティ
	distance := EntityDistance(actor, target, world)
	rangeParams, ok := world.Resources.SkillDefs.RangeParams(attack.GetAttackCategory())
	if ok && distance > float64(rangeParams.OptimalRange) {
		excess := int(distance) - rangeParams.OptimalRange
		modifier -= excess * rangeParams.PenaltyPerTile
	}

	// 遮蔽ペナルティ
	_, coverCount := checkLineOfSight(actor, target, world)
	modifier -= coverCount * CoverPenaltyPerObject

	return modifier
}

// EntityDistance は2エンティティ間の距離を返す
func EntityDistance(a, b ecs.Entity, world w.World) float64 {
	if !world.Components.GridElement.Has(a) || !world.Components.GridElement.Has(b) {
		return math.MaxFloat64
	}
	aPos := world.Components.GridElement.Get(a)
	bPos := world.Components.GridElement.Get(b)
	return geometry.Distance(float64(aPos.X), float64(aPos.Y), float64(bPos.X), float64(bPos.Y))
}

// checkLineOfSight は射線上の壁と遮蔽物を1パスでチェックする。
// 見通せない物があればblocked=true、見通せるが通れない地形と置物の数を遮蔽物としてcoverCountで返す
func checkLineOfSight(actor, target ecs.Entity, world w.World) (blocked bool, coverCount int) {
	if !world.Components.GridElement.Has(actor) || !world.Components.GridElement.Has(target) {
		return true, 0
	}
	aPos := world.Components.GridElement.Get(actor)
	tPos := world.Components.GridElement.Get(target)

	points := geometry.BresenhamLine(consts.Coord[int]{X: int(aPos.X), Y: int(aPos.Y)}, consts.Coord[int]{X: int(tPos.X), Y: int(tPos.Y)})
	for _, p := range points {
		entities := query.GetEntitiesAt(world, consts.Tile(p.X), consts.Tile(p.Y))
		for _, e := range entities {
			if world.Components.Dead.Has(e) || !world.Components.Visibility.Has(e) || !world.Components.Passage.Has(e) {
				continue
			}
			if !world.Components.Visibility.Get(e).SeeThrough {
				return true, coverCount
			}
			if !world.Components.Passage.Get(e).Passable {
				coverCount++
			}
		}
	}
	return false, coverCount
}

// CanShootTarget はactorからtargetに射撃可能かを判定する。
// 射撃対象選択UIでのフィルタリング用
func CanShootTarget(actor, target ecs.Entity, world w.World) bool {
	comp := NewShootActivity(target)
	return (&ShootBehavior{}).Validate(comp, actor, world) == nil
}

// CalculateShootHitRate は射撃の命中率を計算して返す。情報パネル表示用
func CalculateShootHitRate(actor, target ecs.Entity, world w.World) int {
	fire, _, _, err := getEquippedFire(actor, world)
	if err != nil {
		return 0
	}

	modifier := calculateRangedHitModifier(actor, target, fire, world)
	modifier += fire.LoadedAccuracyBonus

	return calculateHitRate(actor, target, world, fire, modifier)
}
