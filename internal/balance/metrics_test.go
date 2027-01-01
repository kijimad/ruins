package balance

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExpectedDamagePerAttack_手計算と一致(t *testing.T) {
	t.Parallel()
	// 攻撃側 STR=5 DEX=5、素手相当 dmg=3 acc=100、防御側 AGI=5 DEF=3。
	// 命中率は 80+(5-5)*2+(100-80)=100 → clamp 95。クリティカルは roll<=5 なので pCrit=0.05、
	// 通常命中 pNormal=0.90。ダイス1-6を列挙して手計算すると期待ダメージは 8.35。
	attacker := CombatantStats{Strength: 5, Sensation: 5, Dexterity: 5, Agility: 5}
	defender := CombatantStats{Agility: 5, Defense: 3}
	weapon := WeaponStats{Damage: 3, Accuracy: 100}

	got := ExpectedDamagePerAttack(attacker, defender, weapon)
	assert.InDelta(t, 8.35, got, 1e-9)
}

func TestExpectedTTK_期待ダメージで割る(t *testing.T) {
	t.Parallel()
	// ExpectedTTK は HP を1撃期待ダメージで割った実効撃破打数と定義する。オーバーキルは無視する。
	attacker := CombatantStats{Strength: 5, Sensation: 5, Dexterity: 5, Agility: 5}
	defender := CombatantStats{HP: 80, Agility: 5, Defense: 3}
	weapon := WeaponStats{Damage: 3, Accuracy: 100}

	dmg := ExpectedDamagePerAttack(attacker, defender, weapon)
	assert.InDelta(t, 80.0/dmg, ExpectedTTK(attacker, defender, weapon), 1e-9)
}

func TestDifficultyCurveWithSkill_敵の行のメンバーが無いとエラー(t *testing.T) {
	t.Parallel()
	raws := rawschema.Raws{
		EnemyTables: &[]rawschema.EnemyTable{{Id: "table", Entries: []rawschema.EnemyTableEntry{
			{Id: "ghost", MinDanger: 1, MaxDanger: 10, Weight: 1},
		}}},
	}
	player := CombatantStats{HP: 80, Strength: 5, Dexterity: 5, Agility: 5}
	weapon := WeaponStats{Damage: 3, Accuracy: 100}
	_, err := DifficultyCurveWithSkill(raws, player, weapon, "table", 1, consts.PercentBase)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "ghost", Collection: "Members"}, notFound)
}

func TestDifficultyCurveWithSkill_敵の武器が引けないとエラー(t *testing.T) {
	t.Parallel()
	// 敵に攻撃表が無いと素手へ落ちるが、素手の行も無いので武器を引けない
	raws := rawschema.Raws{
		Members: &[]rawschema.Member{{Id: "slime", Name: "Slime", Abilities: rawschema.Abilities{Vitality: 1}}},
		EnemyTables: &[]rawschema.EnemyTable{{Id: "table", Entries: []rawschema.EnemyTableEntry{
			{Id: "slime", MinDanger: 1, MaxDanger: 10, Weight: 1},
		}}},
	}
	player := CombatantStats{HP: 80, Strength: 5, Dexterity: 5, Agility: 5}
	weapon := WeaponStats{Damage: 3, Accuracy: 100}
	_, err := DifficultyCurveWithSkill(raws, player, weapon, "table", 1, consts.PercentBase)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: raw.BareHands, Collection: "BodyAttacks"}, notFound)
}
