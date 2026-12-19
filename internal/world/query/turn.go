package query

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/logger"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// Speed計算係数
const (
	speedBaseValue         = 100 // Speed計算の基本値
	speedAgilityMultiply   = 2   // Speed計算の敏捷係数
	speedDexterityMultiply = 1   // Speed計算の器用係数
	speedMinimum           = 25  // Speedの最小値。基本値の1/4
)

// CanPlayerAct はプレイヤーが行動可能かを判定する
// プレイヤーターンかつAP >= 0 の場合にtrueを返す
func CanPlayerAct(world w.World) bool {
	// プレイヤーターンでなければ行動不可
	turnState := GetTurnState(world)
	if turnState == nil || turnState.Phase != gc.TurnPhasePlayer {
		return false
	}

	// プレイヤーのAPをチェック
	playerEntity, err := GetPlayerEntity(world)
	if err != nil {
		return false
	}

	tb := world.Components.TurnBased.Get(playerEntity)
	if tb == nil {
		return false
	}
	return tb.AP.Current >= 0
}

// ConsumeActionPoints はエンティティのアクションポイントを消費する。
// TurnBasedを持たない（生存）エンティティには false を返す。
// entity の生存は呼び出し側が保証すること。Ark の Has/Get は死亡エンティティで panic する
func ConsumeActionPoints(world w.World, entity ecs.Entity, cost int) bool {
	if !world.Components.TurnBased.Has(entity) {
		return false
	}
	tb := world.Components.TurnBased.Get(entity)
	tb.AP.Current -= cost

	log := logger.New(logger.CategoryTurn)
	log.Debug("action points consumed",
		"entity", entity,
		"cost", cost,
		"remaining", tb.AP.Current)

	return true
}

// RestoreAllActionPoints は全エンティティのAPを回復する
func RestoreAllActionPoints(world w.World) {
	log := logger.New(logger.CategoryTurn)

	// 体ごとに装備と持ち物を走査し直すと、体の数と物の数の積で重くなる。持ち主ごとに先に1回で集める
	modifiers := equipModifiersByOwner(world)
	carried := carriedWeightByOwner(world)

	// 退避中ステージの敵はAP回復しない。現ステージのみ対象にする
	turnBasedQuery := ActiveFilter1[gc.TurnBased](world).Query()
	for turnBasedQuery.Next() {
		entity := turnBasedQuery.Entity()
		tb := world.Components.TurnBased.Get(entity)

		abils, ok := abilitiesWith(world, entity, modifiers[entity])
		maxAP := maxActionPointsWith(abils, ok)
		speed := speedWith(world, entity, abils, ok, carried[entity])
		tb.Speed = speed
		tb.AP.Max = maxAP

		// 現在AP + Speed で上限まで回復
		newAP := min(tb.AP.Current+speed, maxAP)
		tb.AP.Current = newAP

		log.Debug("action points restored",
			"entity", entity,
			"speed", speed,
			"current", tb.AP.Current,
			"max", maxAP)
	}
}

// CalculateMaxActionPoints はエンティティの最大アクションポイントを計算する
// 敏捷性を重視したAP計算式
func CalculateMaxActionPoints(world w.World, entity ecs.Entity) int {
	return maxActionPointsWith(AbilitiesOf(world, entity))
}

// maxActionPointsWith は導いた能力値から最大アクションポイントを求める。ok は能力値を持つか
func maxActionPointsWith(abils gc.AbilityTotals, ok bool) int {
	baseAP := 100
	agilityMultiplier := 3
	dexterityMultiplier := 1

	// 能力値を持たない行動主体は基準値で動く。CalculateSpeed と同じ扱い
	if !ok {
		return baseAP
	}

	calculatedAP := max(baseAP+abils.Agility.Total()*agilityMultiplier+abils.Dexterity.Total()*dexterityMultiplier, 20)

	return calculatedAP
}

// CalculateSpeed はエンティティのSpeedを計算する。
// 能力値の素の速度に、過積載・移動コスト・身体機能を掛ける。疲労・空腹は身体機能の意識低下を通じて
// Moving 経由で効くので、ここで状態を直接読まない
func CalculateSpeed(world w.World, entity ecs.Entity) int {
	abils, ok := AbilitiesOf(world, entity)
	return speedWith(world, entity, abils, ok, CarriedWeight(world, entity))
}

// speedWith は導いた能力値と持ち物の重さ carried から Speed を求める。ok は能力値を持つか
func speedWith(world w.World, entity ecs.Entity, abils gc.AbilityTotals, ok bool, carried consts.Milligram) int {
	speed := speedBaseValue
	var abilsRef *gc.AbilityTotals
	if ok {
		abilsRef = &abils
		// 能力値による素の速度
		speed += abils.Agility.Total()*speedAgilityMultiply + abils.Dexterity.Total()*speedDexterityMultiply
		// 過積載は加算ペナルティ。何も持たなければ超えようがないので、運べる重さを導かない
		if carried > 0 {
			speed += overweightPenalty(carryLimitWith(world, entity, abilsRef), carried)
		}
	}

	// MoveCost倍率を適用する。全エンティティへ毎ターン走る最頻経路なので、
	// 内訳を作らない単キー導出で読む。
	// 100% = 変化なし、90% = 速い（走破スキル）、130% = 遅い（低体温）
	// MoveCost はコスト倍率なので速度へは逆適用する（高いほど遅い）。ApplyInt は使わない
	moveCost := max(int(proficiencyValueWith(world, entity, abilsRef, rawschema.ProficiencyIdMoveCost)), 10)
	speed = speed * 100 / moveCost
	// 実効身体機能の歩行を掛ける。歩行は脚・足の怪我に加え、全身性の不調・疲労・空腹が
	// EffectiveBodyFuncs で畳まれているので、ここは歩行を読むだけでよい
	moving := EffectiveBodyFuncs(world, entity).Moving
	speed = max(moving.ApplyInt(speed), speedMinimum) // 最小値制限

	return speed
}

// overweightPenalty は運べる重さ limit を超えて carried を持つときの Speed ペナルティを計算する
func overweightPenalty(limit, carried consts.Milligram) int {
	if limit <= 0 || carried <= limit {
		return 0
	}
	return -min(int((carried-limit)*25/limit), 75)
}
