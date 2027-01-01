package balance

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExpectedSkillLevelAtDay_攻撃頻度と日数で単調に伸びる(t *testing.T) {
	t.Parallel()
	// 攻撃頻度が同じなら日が進むほどスキルは非減少。
	prev := 0
	for days := 1; days <= 21; days++ {
		lv := ExpectedSkillLevelAtDay(0, DefaultAttacksPerDay, days)
		assert.GreaterOrEqual(t, lv, prev, "日が進むとスキルは非減少")
		prev = lv
	}
	// 想定攻撃頻度で20日戦えば素手スキルはおおむね Lv30 前後へ達する。
	assert.InDelta(t, 30, ExpectedSkillLevelAtDay(0, DefaultAttacksPerDay, 20), 3, "20日でLv30前後")
}

func TestProgressionCurve_想定は床より安全(t *testing.T) {
	t.Parallel()
	master := loadTestMaster(t)
	player, err := LoadCombatantFromMember(master, BaselinePlayer)
	require.NoError(t, err)
	weapon, err := LoadWeaponFromBodyAttack(master, raw.BareHands)
	require.NoError(t, err)
	curve, err := ProgressionCurve(master, player, weapon, BaselineAreaTable, BaselineDays, DefaultAttacksPerDay)
	require.NoError(t, err)
	require.Len(t, curve, BaselineDays)

	for _, d := range curve {
		// 想定プレイヤーはスキルと装備防御で育つので、常に床以上に安全。
		assert.LessOrEqual(t, d.DeathExpected, d.DeathFloor+1e-9, "想定は床より死ににくい")
	}
	// 終盤は床ではハードモードで、想定プレイヤーは目標帯の緊張を負う。進行度調整の効き具合を固定する。
	last := curve[BaselineDays-1]
	assert.Greater(t, last.DeathFloor, 0.30, "終盤の床はハードモード")
	lo, hi := TargetExpectedDeath(BaselineDays)
	assert.GreaterOrEqual(t, last.DeathExpected, lo, "終盤の想定死亡は目標帯の下限以上")
	assert.LessOrEqual(t, last.DeathExpected, hi, "終盤の想定死亡は目標帯の上限以下")
}

func TestExpectedGearDefenseAtDay_上限で頭打ちになる(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		days int
		want int
	}{
		{"0日目は0", 0, 0},
		{"1日目は0.8を四捨五入して1", 1, 1},
		{"3日目は2.4を四捨五入して2", 3, 2},
		{"19日目は15.2を四捨五入して15", 19, 15},
		{"20日目でちょうど上限", 20, ExpectedGearDefenseCap},
		{"上限を超える日数でも上限", 100, ExpectedGearDefenseCap},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, ExpectedGearDefenseAtDay(tt.days))
		})
	}
}

func TestProgressionCurve_不明な敵テーブルはエラー(t *testing.T) {
	t.Parallel()
	player := CombatantStats{HP: 80, Strength: 5, Dexterity: 5, Agility: 5}
	weapon := WeaponStats{Damage: 3, Accuracy: 100}
	_, err := ProgressionCurve(rawschema.Raws{}, player, weapon, "no_such_table", 1, DefaultAttacksPerDay)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "no_such_table", Collection: "EnemyTables"}, notFound)
}

func TestProgressionCurve_敵のいない日は想定の成長だけを置く(t *testing.T) {
	t.Parallel()
	raws := rawschema.Raws{
		EnemyTables: &[]rawschema.EnemyTable{{Id: "table", Entries: []rawschema.EnemyTableEntry{
			{Id: "ghost", MinDanger: 100, MaxDanger: 200, Weight: 1},
		}}},
	}
	player := CombatantStats{HP: 80, Strength: 5, Dexterity: 5, Agility: 5}
	weapon := WeaponStats{Damage: 3, Accuracy: 100}
	const days = 3
	curve, err := ProgressionCurve(raws, player, weapon, "table", days, DefaultAttacksPerDay)
	require.NoError(t, err)
	want := make([]ProgressionDay, 0, days)
	for d := 1; d <= days; d++ {
		want = append(want, ProgressionDay{
			Day:         consts.DayNumber(d),
			Danger:      int(query.DangerLevelForDay(consts.DayNumber(d))),
			SkillLevel:  ExpectedSkillLevelAtDay(0, DefaultAttacksPerDay, d),
			GearDefense: ExpectedGearDefenseAtDay(d),
		})
	}
	assert.Equal(t, want, curve)
	assert.Positive(t, curve[days-1].SkillLevel, "スキル値が0のままだと書き忘れを検出できない")
}
