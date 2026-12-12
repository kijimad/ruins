package balance

import (
	"sort"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/world/query"
)

// ElementValue は武器を持たせたときと素手へ制限したときの死亡確率の差。劣化が大きいほど必須、ゼロ近いほど死にコンテンツ。
// Restricted Play をサバイバルへ翻案した指標。
type ElementValue struct {
	Element       string  // 武器 id
	DeathProbWith float64 // その武器を持たせたときの死亡確率
	Degradation   float64 // 素手へ制限したときの死亡確率の上昇量。BaselineDeathProb - DeathProbWith
	ExpTurnsWith  float64 // その武器での期待決着ターン
}

// WeaponRestrictionValues は day 日目の廃墟プールに対し、装備可能な武器(近接・遠距離)それぞれの死亡確率と素手へ
// 制限したときの劣化量を、劣化量の降順で返す。基準は強化なしの BaselinePlayer、素手 raw.BareHands がフォールバック。
func WeaponRestrictionValues(master rawschema.Raws, enemyTableName string, day gc.DayNumber) ([]ElementValue, float64, error) {
	danger := int(query.DangerLevelForDay(day))
	player, err := LoadCombatantFromMember(master, BaselinePlayer)
	if err != nil {
		return nil, 0, err
	}
	bare, err := LoadWeaponFromBodyAttack(master, raw.BareHands)
	if err != nil {
		return nil, 0, err
	}
	baseDeath, _, ok, err := PoolCombatRisk(master, player, bare, enemyTableName, danger, consts.PercentBase)
	if err != nil {
		return nil, 0, err
	}
	if !ok {
		return nil, 0, nil
	}

	items := raw.PtrSlice(master.Items)
	values := make([]ElementValue, 0, len(items))
	for i := range items {
		// 近接と遠距離の武器を対象にする。遠距離は Sensation で撃つが、
		// 弾薬の消費と費用はこの指標に含めないので、遠距離の劣化量は弾薬コストを無視した上限になる。
		if items[i].Melee == nil && items[i].Fire == nil {
			continue
		}
		weapon, err := LoadWeaponFromItem(master, items[i].Id)
		if err != nil {
			return nil, 0, err
		}
		death, turns, ok, err := PoolCombatRisk(master, player, weapon, enemyTableName, danger, consts.PercentBase)
		if err != nil {
			return nil, 0, err
		}
		if !ok {
			continue
		}
		values = append(values, ElementValue{
			Element:       items[i].Id,
			DeathProbWith: death,
			Degradation:   baseDeath - death,
			ExpTurnsWith:  turns,
		})
	}
	// 劣化量の降順。同値は id で安定化する
	sort.Slice(values, func(a, b int) bool {
		if values[a].Degradation != values[b].Degradation {
			return values[a].Degradation > values[b].Degradation
		}
		return values[a].Element < values[b].Element
	})
	return values, baseDeath, nil
}
