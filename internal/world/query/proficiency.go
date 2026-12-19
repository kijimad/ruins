package query

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// proficiencyInputs は効果倍率の導出に使う入力を集める。Skills が無ければ nil を返す。
// bodyFuncs は疲労・空腹による意識低下を畳んだ実効身体機能で、命中の畳み込みが読む
func proficiencyInputs(world w.World, entity ecs.Entity) (skills *gc.Skills, abils *gc.AbilityTotals, bodyFuncs gc.BodyFuncs) {
	if world.Components.Skills.Has(entity) {
		skills = world.Components.Skills.Get(entity)
	}
	if totals, ok := AbilitiesOf(world, entity); ok {
		abils = &totals
	}
	bodyFuncs = EffectiveBodyFuncs(world, entity)
	return skills, abils, bodyFuncs
}

// ProficiencyValue は key の効果倍率を都度計算して返す。保存済みの値ではなく
// Skills・Abilities・実効身体機能から読み取り時に導出する。
// 適用と表示の両方がこの1関数を読むので、両者は同じ値になる。
// Skills が無ければ等倍を返し、呼び出し側の存在ガードは不要
func ProficiencyValue(world w.World, entity ecs.Entity, key rawschema.ProficiencyId) consts.Percent {
	skills, abils, bodyFuncs := proficiencyInputs(world, entity)
	if skills == nil {
		return consts.PercentBase
	}
	return world.Resources.SkillDefs.ProficiencyValue(skills, abils, bodyFuncs, key)
}

// proficiencyValueWith は導いた能力値 abils を使い、ProficiencyValue と同じ値を返す。abils は能力値を持たなければ nil
func proficiencyValueWith(world w.World, entity ecs.Entity, abils *gc.AbilityTotals, key rawschema.ProficiencyId) consts.Percent {
	if !world.Components.Skills.Has(entity) {
		return consts.PercentBase
	}
	return world.Resources.SkillDefs.ProficiencyValue(world.Components.Skills.Get(entity), abils, EffectiveBodyFuncs(world, entity), key)
}

// ProficiencySources は key の効果倍率の内訳を都度計算して返す。詳細モーダルの表示用。
// Skills が無ければ空を返す
func ProficiencySources(world w.World, entity ecs.Entity, key rawschema.ProficiencyId) []gc.ProficiencySource {
	skills, abils, bodyFuncs := proficiencyInputs(world, entity)
	if skills == nil {
		return nil
	}
	return world.Resources.SkillDefs.ProficiencySources(skills, abils, bodyFuncs, key)
}

// AttackTypeName は攻撃の種類の訳した表示名を返す。表に無ければ id をそのまま返す
func AttackTypeName(world w.World, at rawschema.AttackCategory) string {
	if weapon, ok := world.Resources.SkillDefs.Weapon(at); ok {
		return T(world, weapon.Name)
	}
	return string(at)
}

// SkillName はスキルの訳した表示名を返す
func SkillName(world w.World, id rawschema.SkillId) string {
	return T(world, world.Resources.SkillDefs.Name(id))
}
