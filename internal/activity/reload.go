package activity

import (
	"errors"
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// リロードシステムの定数
const (
	BaseReloadEffort = 10 // 1ターンあたりの基本装填工数
)

// ReloadBehavior はリロードアクティビティの実装。
// 継続処理は GetBehavior が毎回作るゼロ値インスタンスで回るため、
// 蓄積した装填工数などの進捗はフィールドに持たず gc.Activity 側に持たせる。
type ReloadBehavior struct{}

// Info はBehaviorの実装
func (rb *ReloadBehavior) Info() Info {
	return Info{
		Name:            "Reload",
		Description:     "Load ammunition into a weapon",
		Interruptible:   true,
		Resumable:       false,
		ActionPointCost: consts.StandardActionCost,
	}
}

// Name はBehaviorの実装
func (rb *ReloadBehavior) Name() gc.BehaviorName {
	return gc.BehaviorReload
}

// NewReloadActivity は装填アクティビティを組む。必要総工数は装備中の遠距離武器から求める。
// 遠距離武器が無ければ工数0で組み、遠距離武器なしの判定は Validate に委ねる
func NewReloadActivity(actor ecs.Entity, world w.World) *gc.Activity {
	effort := 0
	if fire, _, _, err := getEquippedFire(actor, world); err == nil {
		effort = fire.ReloadEffort
	}
	return NewActivity(gc.BehaviorReload, effort)
}

// Validate はリロードの検証を行う
func (rb *ReloadBehavior) Validate(_ *gc.Activity, actor ecs.Entity, world w.World) error {
	// 継続アクティビティ共通の周囲安全チェック。敵が近ければ装填を始めさせない
	if !query.IsAreaSafe(world, actor) {
		return &UserError{Msg: query.T(world, "cannot reload because enemies are nearby")}
	}

	fire, _, _, err := getEquippedFire(actor, world)
	if err != nil {
		if errors.Is(err, ErrShootNoFireWeapon) {
			return &UserError{Msg: query.T(world, "no ranged weapon equipped")}
		}
		return err
	}

	if !fire.UsesAmmo() {
		return &UserError{Msg: query.T(world, "this weapon does not use ammo")}
	}
	if fire.Magazine >= fire.MagazineSize {
		return &UserError{Msg: query.T(world, "reload is not needed")}
	}

	_, err = selectAmmo(world, actor, fire)
	switch {
	case errors.Is(err, errNoAmmo):
		return &UserError{Msg: query.T(world, "no ammo")}
	case errors.Is(err, errNotEnoughAmmoToSwap):
		return &UserError{Msg: query.T(world, "not enough ammo to swap")}
	case err != nil:
		return err
	}

	return nil
}

// selectAmmo は装填に使う弾薬を選ぶ。残弾があり同じ弾種が手元にあればそれを選び、無ければ一番多い弾種を選ぶ。
// 別の弾種は残弾を戻して入れ替えるので、入れ替えで装弾数が減らないよう、入れ替え後の装弾数が今の残弾を超えるときだけ選ぶ
func selectAmmo(world w.World, actor ecs.Entity, fire *gc.Fire) (ecs.Entity, error) {
	var prefer rawschema.ItemId
	if fire.Magazine > 0 {
		prefer = fire.LoadedAmmo
	}
	ammo, found := query.FindAmmoInInventory(world, actor, fire.AmmoTag, prefer)
	if !found {
		return gc.InvalidEntity, errNoAmmo
	}
	if fire.Magazine == 0 || rawschema.ItemId(world.Components.RawID.Get(ammo).ID) == fire.LoadedAmmo {
		return ammo, nil
	}
	if min(query.GetEntityCount(world, ammo), fire.MagazineSize) <= fire.Magazine {
		return gc.InvalidEntity, errNotEnoughAmmoToSwap
	}
	return ammo, nil
}

// Start はリロード開始時の処理
func (rb *ReloadBehavior) Start(_ *gc.Activity, _ ecs.Entity, world w.World) error {
	gamelog.New(query.GetGameLog(world)).
		Markup(query.T(world, "started reloading")).
		Log()
	return nil
}

// DoTurn はリロードの1ターン分の処理
func (rb *ReloadBehavior) DoTurn(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	// 装填中に敵が接近したら中断する。他の継続系と同じ契約
	if !query.IsAreaSafe(world, actor) {
		Cancel(comp, "reload interrupted because enemies are nearby")
		return nil
	}

	fire, _, weapon, err := getEquippedFire(actor, world)
	if err != nil {
		return err
	}

	// 1ターンあたりの工数を計算。能力が高いほど速く装填する
	comp.Progress.Current += rb.calcEffortPerTurn(actor, fire, world)

	// 工数が目標に達したら装填完了
	if comp.Progress.Current >= comp.Progress.Max {
		ammoEntity, err := selectAmmo(world, actor, fire)
		switch {
		case errors.Is(err, errNoAmmo):
			Cancel(comp, "ran out of ammo")
			return nil
		case errors.Is(err, errNotEnoughAmmoToSwap):
			Cancel(comp, "not enough ammo to swap")
			return nil
		case err != nil:
			return err
		}
		ammoID := rawschema.ItemId(world.Components.RawID.Get(ammoEntity).ID)

		// 修正値はマガジンに1種類分しか持てないので、別の種類を装填する前に残弾をバックパックへ戻す
		if fire.Magazine > 0 && ammoID != fire.LoadedAmmo {
			unloaded, err := lifecycle.SpawnItemInBackpack(world, fire.LoadedAmmo, fire.Magazine, actor)
			if err != nil {
				return fmt.Errorf("failed to unload %d rounds of %q: %w", fire.Magazine, fire.LoadedAmmo, err)
			}
			formattedName := query.FormatNameCount(query.GetEntityName(unloaded, world), fire.Magazine)
			gamelog.New(query.GetGameLog(world)).
				Markup(query.T(world, "Unloaded %s.", gamelog.Tag("item", formattedName))).
				Log()
			// 弾薬の生成は構造変更で、Get で得たポインタを無効にしうるので取り直す
			fire = world.Components.Fire.Get(weapon)
			fire.Magazine = 0
		}

		needed := fire.MagazineSize - fire.Magazine
		loaded := min(query.GetEntityCount(world, ammoEntity), needed)

		ammoComp := world.Components.Ammo.Get(ammoEntity)
		fire.LoadedAmmo = ammoID
		fire.LoadedDamageBonus = ammoComp.DamageBonus
		fire.LoadedAccuracyBonus = ammoComp.AccuracyBonus

		fire.Magazine += loaded
		magazine, magazineSize := fire.Magazine, fire.MagazineSize
		if err := lifecycle.ChangeItemCount(world, ammoEntity, -loaded); err != nil {
			return fmt.Errorf("failed to consume ammo: %w", err)
		}

		gamelog.New(query.GetGameLog(world)).
			Markup(query.T(world, "reload complete (%d/%d)", magazine, magazineSize)).
			Log()

		Complete(comp)
		return nil
	}

	return nil
}

// Finish はリロード完了時の処理
func (rb *ReloadBehavior) Finish(_ *gc.Activity, actor ecs.Entity, _ w.World) error {
	log.Debug("reload finished", "actor", actor)
	return nil
}

// Canceled はリロードキャンセル時の処理
func (rb *ReloadBehavior) Canceled(comp *gc.Activity, actor ecs.Entity, world w.World) error {
	gamelog.New(query.GetGameLog(world)).
		Markup(query.T(world, "interrupted reloading")).
		Log()
	log.Debug("reload canceled", "actor", actor, "reason", comp.CancelReason)
	return nil
}

// calcEffortPerTurn は1ターンあたりの装填工数を計算する
func (rb *ReloadBehavior) calcEffortPerTurn(actor ecs.Entity, fire *gc.Fire, world w.World) int {
	effort := BaseReloadEffort

	// DEXを加算
	if abils, ok := query.AbilitiesOf(world, actor); ok {
		effort += abils.Dexterity.Total()
	}

	// 武器スキルレベルを加算
	if weapon, ok := world.Resources.SkillDefs.Weapon(fire.AttackCategory); ok {
		if world.Components.Skills.Has(actor) {
			effort += world.Components.Skills.Get(actor).Level(weapon.Skill)
		}
	}

	return effort
}
