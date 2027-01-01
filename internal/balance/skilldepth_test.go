package balance

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSkillDepthProfileFor_実効と死んだティアで全段を分ける(t *testing.T) {
	t.Parallel()
	master := loadTestMaster(t)
	bare, err := LoadWeaponFromBodyAttack(master, raw.BareHands)
	require.NoError(t, err)
	prof, err := SkillDepthProfileFor(master, bare, "ruins_area", 20)
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(prof.Tiers), 2)

	// 隣接ティアは実効か死んでいるかのどちらかで、合計は遷移数に一致する。
	transitions := len(prof.Tiers) - 1
	assert.Equal(t, transitions, prof.EffectiveSteps+prof.DeadTiers, "実効と死んだティアで全遷移を尽くす")

	// スキルが上がると熟練度倍率は非減少で、撃破ターンは非増加。強くなるほど速く倒せる。
	for i := 1; i < len(prof.Tiers); i++ {
		assert.GreaterOrEqual(t, prof.Tiers[i].DamageMult, prof.Tiers[i-1].DamageMult, "倍率は非減少")
		assert.LessOrEqual(t, prof.Tiers[i].PlayerTTK, prof.Tiers[i-1].PlayerTTK+1e-9, "撃破ターンは非増加")
	}
}

func TestSkillDepthProfileFor_弱い武器ほど死んだティアが多い(t *testing.T) {
	t.Parallel()
	master := loadTestMaster(t)
	// 素手はダメージが小さく、+5%%/レベルの倍率が整数丸めで多く吸われるので死んだティアが多い。
	// ダメージの大きい鉄剣は同じ倍率でも刻みが立ちやすく、実効ティアが増える。
	bareWeapon, err := LoadWeaponFromBodyAttack(master, raw.BareHands)
	require.NoError(t, err)
	ironWeapon, err := LoadWeaponFromItem(master, "iron_sword")
	require.NoError(t, err)
	bare, err := SkillDepthProfileFor(master, bareWeapon, "ruins_area", 20)
	require.NoError(t, err)
	iron, err := SkillDepthProfileFor(master, ironWeapon, "ruins_area", 20)
	require.NoError(t, err)
	assert.Greater(t, bare.DeadTiers, iron.DeadTiers, "弱い素手のほうが死んだティアが多い")
	assert.Less(t, bare.EffectiveSteps, iron.EffectiveSteps, "弱い素手のほうが実効ティアが少ない")
}

func TestPoolPlayerTTK(t *testing.T) {
	t.Parallel()
	player := CombatantStats{HP: 80, Strength: 5, Sensation: 5, Dexterity: 5, Agility: 5, Defense: 3}
	weapon := WeaponStats{Damage: 10, Accuracy: 90}

	tests := []struct {
		name   string
		raws   rawschema.Raws
		table  string
		danger int
		wantOk bool
	}{
		{
			name:   "敵テーブルが無いとfalse",
			raws:   rawschema.Raws{},
			table:  "nonexistent",
			danger: 1,
			wantOk: false,
		},
		{
			name: "危険度に該当する行が無いとfalse",
			raws: rawschema.Raws{
				EnemyTables: &[]rawschema.EnemyTable{{Id: "table", Entries: []rawschema.EnemyTableEntry{
					{Id: "slime", MinDanger: 5, MaxDanger: 10, Weight: 1},
				}}},
			},
			table:  "table",
			danger: 1,
			wantOk: false,
		},
		{
			name: "行の重みがすべて0だとfalse",
			raws: rawschema.Raws{
				Members: &[]rawschema.Member{{Id: "slime", Name: "Slime"}},
				EnemyTables: &[]rawschema.EnemyTable{{Id: "table", Entries: []rawschema.EnemyTableEntry{
					{Id: "slime", MinDanger: 1, MaxDanger: 10, Weight: 0},
				}}},
			},
			table:  "table",
			danger: 1,
			wantOk: false,
		},
		{
			name: "行が指すメンバーが存在しないとfalse",
			raws: rawschema.Raws{
				EnemyTables: &[]rawschema.EnemyTable{{Id: "table", Entries: []rawschema.EnemyTableEntry{
					{Id: "ghost", MinDanger: 1, MaxDanger: 10, Weight: 1},
				}}},
			},
			table:  "table",
			danger: 1,
			wantOk: false,
		},
		{
			name: "行が指すメンバーが存在するとtrue",
			raws: rawschema.Raws{
				Members: &[]rawschema.Member{{Id: "slime", Name: "Slime"}},
				EnemyTables: &[]rawschema.EnemyTable{{Id: "table", Entries: []rawschema.EnemyTableEntry{
					{Id: "slime", MinDanger: 1, MaxDanger: 10, Weight: 1},
				}}},
			},
			table:  "table",
			danger: 1,
			wantOk: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ttk, ok := poolPlayerTTK(tt.raws, player, weapon, rawschema.EnemyTableId(tt.table), tt.danger, consts.PercentBase)
			assert.Equal(t, tt.wantOk, ok)
			if tt.wantOk {
				assert.Positive(t, ttk)
			} else {
				assert.Zero(t, ttk)
			}
		})
	}
}

func TestPoolPlayerTTK_重みで平均する(t *testing.T) {
	t.Parallel()
	player := CombatantStats{HP: 80, Strength: 5, Sensation: 5, Dexterity: 5, Agility: 5, Defense: 3}
	weapon := WeaponStats{Damage: 10, Accuracy: 90}
	raws := rawschema.Raws{
		Members: &[]rawschema.Member{
			{Id: "slime", Name: "Slime", Abilities: rawschema.Abilities{Vitality: 1}},
			{Id: "golem", Name: "Golem", Abilities: rawschema.Abilities{Vitality: 20, Defense: 5}},
		},
		EnemyTables: &[]rawschema.EnemyTable{{Id: "table", Entries: []rawschema.EnemyTableEntry{
			{Id: "slime", MinDanger: 1, MaxDanger: 10, Weight: 1},
			{Id: "golem", MinDanger: 1, MaxDanger: 10, Weight: 3},
		}}},
	}
	slime, err := LoadCombatantFromMember(raws, "slime")
	require.NoError(t, err)
	golem, err := LoadCombatantFromMember(raws, "golem")
	require.NoError(t, err)
	slimeTTK := ExpectedTTKWithSkill(player, slime, weapon, consts.PercentBase)
	golemTTK := ExpectedTTKWithSkill(player, golem, weapon, consts.PercentBase)
	require.NotEqual(t, slimeTTK, golemTTK)

	ttk, ok := poolPlayerTTK(raws, player, weapon, "table", 1, consts.PercentBase)
	require.True(t, ok)
	assert.InDelta(t, (slimeTTK+3*golemTTK)/4, ttk, 1e-9)
}

func TestSkillDepthProfileFor_基準プレイヤーが無いとエラー(t *testing.T) {
	t.Parallel()
	weapon := WeaponStats{Damage: 3, Accuracy: 100}
	_, err := SkillDepthProfileFor(rawschema.Raws{}, weapon, "table", 1)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: BaselinePlayer, Collection: "Members"}, notFound)
}

func TestSkillDepthProfileFor_敵がいなければティアも最小の粒も0(t *testing.T) {
	t.Parallel()
	raws := rawschema.Raws{
		Members: &[]rawschema.Member{{Id: BaselinePlayer, Name: "Ash"}},
		EnemyTables: &[]rawschema.EnemyTable{{Id: "table", Entries: []rawschema.EnemyTableEntry{
			{Id: "ghost", MinDanger: 100, MaxDanger: 200, Weight: 1},
		}}},
	}
	weapon := WeaponStats{Damage: 3, Accuracy: 100}
	// 全段で撃破ターンを引けないので、番兵の Inf を残さず 0 に戻す
	prof, err := SkillDepthProfileFor(raws, weapon, "table", 1)
	require.NoError(t, err)
	assert.Equal(t, SkillDepthProfile{}, prof)
}
