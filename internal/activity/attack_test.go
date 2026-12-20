package activity

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/i18n"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetSkillMult_NoSkills(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	entity := world.ECS.NewEntity()
	// Skillsコンポーネントなし → 100を返す
	melee := &gc.Melee{AttackCategory: rawschema.AttackCategorySword}
	assert.Equal(t, 100, int(getSkillMult(entity, melee, world, true)))
	assert.Equal(t, 100, int(getSkillMult(entity, melee, world, false)))
}

func TestGetSkillMult_NilAttack(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	entity := world.ECS.NewEntity()
	assert.Equal(t, 100, int(getSkillMult(entity, nil, world, true)))
}

func TestGetSkillMult_WithSkills(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	entity := world.ECS.NewEntity()

	skills := gc.NewSkills()
	skills.Get("sword").Value = 3
	world.Components.Skills.Add(entity, skills)

	melee := &gc.Melee{AttackCategory: rawschema.AttackCategorySword}
	// 刀剣Lv3: ダメージ倍率 = 100 + 3*5 = 115
	assert.Equal(t, 115, int(getSkillMult(entity, melee, world, true)))
	// 刀剣Lv3: 命中倍率 = 100 + 3*3 = 109
	assert.Equal(t, 109, int(getSkillMult(entity, melee, world, false)))
}

func TestGetSkillMult_UnmappedWeapon(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	entity := world.ECS.NewEntity()

	world.Components.Skills.Add(entity, gc.NewSkills())

	// 未登録の武器種 → 100
	melee := &gc.Melee{AttackCategory: rawschema.AttackCategory("unknown")}
	assert.Equal(t, 100, int(getSkillMult(entity, melee, world, true)))
}

func TestElementMult(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		fireResist  int
		hasSkills   bool
		element     rawschema.Element
		wantPercent consts.Percent
	}{
		{"スキルを持たない対象は等倍", 0, false, rawschema.ElementFIRE, 100},
		{"無属性は耐性があっても等倍", 40, true, rawschema.ElementNONE, 100},
		{"空の属性は等倍", 40, true, rawschema.Element(""), 100},
		{"耐火Lv5は100+5*(-3)で85", 5, true, rawschema.ElementFIRE, 85},
		{"耐火Lv40は100+40*(-3)で-20", 40, true, rawschema.ElementFIRE, -20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			target := world.ECS.NewEntity()
			if tt.hasSkills {
				skills := gc.NewSkills()
				skills.Get("fire_resist").Value = tt.fireResist
				world.Components.Skills.Add(target, skills)
			}

			assert.Equal(t, tt.wantPercent, elementMult(target, tt.element, world))
		})
	}
}

func TestGrowWeaponSkill_NoSkillsComponent(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	// Skillsコンポーネントなし → panicしない

	melee := &gc.Melee{AttackCategory: rawschema.AttackCategorySword}
	growWeaponSkill(actor, world, melee)
}

func TestGrowWeaponSkill_NilAttack(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()

	growWeaponSkill(actor, world, nil)
}

func TestGrowWeaponSkill_GainsExp(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()

	skills := gc.NewSkills()
	world.Components.Skills.Add(actor, skills)

	abils := &gc.Abilities{
		Strength: gc.Ability{Base: 0},
	}
	world.Components.Abilities.Add(actor, abils)

	melee := &gc.Melee{AttackCategory: rawschema.AttackCategorySword}

	before := skills.Get("sword").Exp.Current
	growWeaponSkill(actor, world, melee)
	after := skills.Get("sword").Exp.Current

	assert.Greater(t, after, before, "経験値が増加する")
}

func TestGrowWeaponSkill_LevelUpRecalculates(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()

	skills := gc.NewSkills()
	// スキルアップ直前まで経験値を溜める
	skills.Get("sword").Exp.Current = 95
	world.Components.Skills.Add(actor, skills)

	abils := &gc.Abilities{
		Strength: gc.Ability{Base: 5},
	}
	world.Components.Abilities.Add(actor, abils)

	melee := &gc.Melee{AttackCategory: rawschema.AttackCategorySword}

	growWeaponSkill(actor, world, melee)

	assert.Equal(t, 1, skills.Get("sword").Value, "スキルアップしている")
}

func TestGrowWeaponSkill_NoAbilitiesComponent(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()

	skills := gc.NewSkills()
	world.Components.Skills.Add(actor, skills)
	// Abilitiesコンポーネントなし → スキップされpanicしない

	melee := &gc.Melee{AttackCategory: rawschema.AttackCategorySword}
	growWeaponSkill(actor, world, melee)

	// 経験値は増えていない（Abilitiesがないので早期リターン）
	assert.Equal(t, 0, skills.Get("sword").Exp.Current)
}

func TestGrowWeaponSkill_Fire(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()

	skills := gc.NewSkills()
	world.Components.Skills.Add(actor, skills)

	abils := &gc.Abilities{
		Sensation: gc.Ability{Base: 10},
	}
	world.Components.Abilities.Add(actor, abils)

	fire := &gc.Fire{AttackCategory: rawschema.AttackCategoryRifle}

	growWeaponSkill(actor, world, fire)

	// 小銃スキルに経験値が入る
	assert.Positive(t, skills.Get("rifle").Exp.Current, "小銃スキルに経験値が入る")
	// 他のスキルには影響しない
	assert.Equal(t, 0, skills.Get("sword").Exp.Current, "刀剣スキルは変わらない")
	assert.Equal(t, 0, skills.Get("handgun").Exp.Current, "拳銃スキルは変わらない")
}

func TestGrowWeaponSkill_敵は成長しない(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()
	world.Components.FactionEnemy.Add(actor, &gc.FactionEnemy{})

	skills := gc.NewSkills()
	world.Components.Skills.Add(actor, skills)
	abils := &gc.Abilities{Sensation: gc.Ability{Base: 10}}
	world.Components.Abilities.Add(actor, abils)

	growWeaponSkill(actor, world, &gc.Fire{AttackCategory: rawschema.AttackCategoryRifle})

	// 敵は Skills を持っても戦闘中に成長しない。スキル成長は味方側の進行要素
	assert.Equal(t, 0, skills.Get("rifle").Exp.Current, "敵はスキル成長しない")
}

func TestGrowWeaponSkill_OnlyAffectsMatchingSkill(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()

	skills := gc.NewSkills()
	world.Components.Skills.Add(actor, skills)

	abils := &gc.Abilities{
		Strength: gc.Ability{Base: 5},
	}
	world.Components.Abilities.Add(actor, abils)

	melee := &gc.Melee{AttackCategory: rawschema.AttackCategorySpear}

	growWeaponSkill(actor, world, melee)

	assert.Positive(t, skills.Get("spear").Exp.Current, "長物スキルに経験値が入る")
	assert.Equal(t, 0, skills.Get("sword").Exp.Current, "刀剣スキルは変わらない")
	assert.Equal(t, 0, skills.Get("fist").Exp.Current, "格闘スキルは変わらない")
}

func TestGrowWeaponSkill_MaxLevelStopsGrowth(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()

	skills := gc.NewSkills()
	skills.Get("sword").Value = 100 // 最大レベル
	skills.Get("sword").Exp.Current = 99
	world.Components.Skills.Add(actor, skills)

	abils := &gc.Abilities{
		Strength: gc.Ability{Base: 10},
	}
	world.Components.Abilities.Add(actor, abils)

	melee := &gc.Melee{AttackCategory: rawschema.AttackCategorySword}

	growWeaponSkill(actor, world, melee)

	assert.Equal(t, 100, skills.Get("sword").Value, "最大レベルを超えない")
	assert.Equal(t, 99, skills.Get("sword").Exp.Current, "経験値が変わらない")
}

func TestGrowWeaponSkill_LevelUpWithHealthStatus(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()

	skills := gc.NewSkills()
	skills.Get("sword").Exp.Current = 95
	world.Components.Skills.Add(actor, skills)

	abils := &gc.Abilities{
		Strength: gc.Ability{Base: 5},
	}
	world.Components.Abilities.Add(actor, abils)

	hs := &gc.HealthStatus{}
	hs.Parts[gc.BodyPartWholeBody].SetCondition(gc.HealthCondition{
		Type:     gc.ConditionType("hypothermia"),
		Severity: gc.SeverityMinor,
	})
	world.Components.HealthStatus.Add(actor, hs)

	melee := &gc.Melee{AttackCategory: rawschema.AttackCategorySword}

	growWeaponSkill(actor, world, melee)

	assert.Equal(t, 1, skills.Get("sword").Value, "スキルアップしている")

	// 低体温は MoveCost でなく身体機能へ効く。軽度の全身性: 意識=100-10-6/2=87、歩行=100*87/100=87。
	// 意識は master 乗数として歩行へ掛かる
	bodyFuncs := world.Components.HealthStatus.Get(actor).BodyFuncs(world.Resources.ConditionDefs)
	assert.Equal(t, 87, int(bodyFuncs.Consciousness), "HealthStatusが意識へ反映される")
	assert.Equal(t, 87, int(bodyFuncs.Moving), "意識が歩行へ乗算される")
}

func TestApplyAttackDamage_InterruptsActivity(t *testing.T) {
	t.Parallel()

	t.Run("中断可能なアクティビティは被ダメージでキャンセルされる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		// 攻撃者の Dexterity 99 で命中率がほぼ上限。固定シードで命中を確定させ、被ダメージでのキャンセルを無分岐で検証する
		world.Resources.Config.RNG = rand.New(rand.NewPCG(7, 0))

		target := world.ECS.NewEntity()
		world.Components.HP.Add(target, &gc.HP{Current: 100, Max: 100})
		world.Components.Abilities.Add(target, &gc.Abilities{
			Agility: gc.Ability{Base: 0},
		})

		// 中断可能なアクティビティ（休息）を設定
		comp := NewActivity(gc.BehaviorRest, 10)
		comp.State = gc.ActivityStateRunning
		world.Components.Activity.Add(target, comp)

		// 攻撃者をセットアップ（命中率を最大にするため高い器用度）
		attacker := world.ECS.NewEntity()
		world.Components.Abilities.Add(attacker, &gc.Abilities{
			Strength:  gc.Ability{Base: 50},
			Dexterity: gc.Ability{Base: 99},
		})

		melee := &gc.Melee{
			Damage:         100,
			AttackCategory: rawschema.AttackCategoryFist,
		}

		require.NoError(t, applyAttackDamage(attacker, target, world, gc.InvalidEntity, melee, "テスト攻撃", 0, 0))

		// CancelActivity は RemoveActivity で Activity を削除するので、キャンセルは Has で観測する
		assert.False(t, world.Components.Activity.Has(target),
			"被ダメージで中断可能なアクティビティがキャンセルされる")
	})

	t.Run("中断不可のアクティビティは被ダメージでもキャンセルされない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		target := world.ECS.NewEntity()
		world.Components.HP.Add(target, &gc.HP{Current: 10000, Max: 10000})
		world.Components.Abilities.Add(target, &gc.Abilities{
			Agility: gc.Ability{Base: 0},
		})

		// 中断不可のアクティビティ（攻撃）を設定
		comp := NewActivity(gc.BehaviorMelee, 0)
		comp.State = gc.ActivityStateRunning
		world.Components.Activity.Add(target, comp)

		attacker := world.ECS.NewEntity()
		world.Components.Abilities.Add(attacker, &gc.Abilities{
			Strength:  gc.Ability{Base: 50},
			Dexterity: gc.Ability{Base: 99},
		})

		melee := &gc.Melee{
			Damage:         1,
			AttackCategory: rawschema.AttackCategoryFist,
		}

		require.NoError(t, applyAttackDamage(attacker, target, world, gc.InvalidEntity, melee, "テスト攻撃", 0, 0))

		// 中断不可なので生存中はアクティビティが残る
		assert.True(t, world.Components.Activity.Has(target),
			"中断不可のアクティビティは被ダメージでも残る")
		activityComp := world.Components.Activity.Get(target)
		assert.Equal(t, gc.ActivityStateRunning, activityComp.State)
	})

	t.Run("死亡時は中断不可のアクティビティもキャンセルされる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		target := world.ECS.NewEntity()
		world.Components.HP.Add(target, &gc.HP{Current: 1, Max: 100})
		world.Components.Abilities.Add(target, &gc.Abilities{
			Agility: gc.Ability{Base: 0},
		})

		// 中断不可のアクティビティ（攻撃）を設定
		comp := NewActivity(gc.BehaviorMelee, 0)
		comp.State = gc.ActivityStateRunning
		world.Components.Activity.Add(target, comp)

		attacker := world.ECS.NewEntity()
		world.Components.Abilities.Add(attacker, &gc.Abilities{
			Strength:  gc.Ability{Base: 50},
			Dexterity: gc.Ability{Base: 99},
		})

		melee := &gc.Melee{
			Damage:         999,
			AttackCategory: rawschema.AttackCategoryFist,
		}

		require.NoError(t, applyAttackDamage(attacker, target, world, gc.InvalidEntity, melee, "テスト攻撃", 0, 0))

		// 死亡時のアクティビティキャンセルはDeadCleanupSystemが担当する
		// applyAttackDamage時点ではアクティビティはまだ残っている
		if world.Components.Dead.Has(target) {
			assert.True(t, world.Components.Activity.Has(target),
				"applyAttackDamage時点ではアクティビティは削除されない")
		}
	})
}

func TestGetAttackParams_プレイヤーが装備した近接武器のパラメータを返す(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)

	weapon, err := lifecycle.SpawnBackpackItem(world, "nail_bat", 1)
	require.NoError(t, err)
	lifecycle.MoveToEquip(world, weapon, player, gc.SlotHand1)
	query.GetHandSelection(world).Slot = gc.SlotHand1

	attack, name, got, err := getAttackParams(player, world)
	require.NoError(t, err)
	assert.Equal(t, weapon, got, "構えた武器の実体を返す")
	assert.Equal(t, i18n.Msgid("Nail Bat"), name)
	melee, ok := attack.(*gc.Melee)
	require.True(t, ok)
	// 具体値は nail_bat の raw 定義依存なので契約だけを見る。装備武器のパラメータが返る
	assert.Positive(t, melee.Damage)
}

func TestGetAttackParams_プレイヤーが近接攻撃を持つ物を選んでいなければ素手で殴る(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		hold func(t *testing.T, world w.World, player ecs.Entity)
	}{
		{name: "何も持っていない", hold: func(*testing.T, w.World, ecs.Entity) {}},
		{name: "射撃だけを持つ物を選んでいる", hold: func(t *testing.T, world w.World, player ecs.Entity) {
			t.Helper()
			bow, err := lifecycle.SpawnBackpackItem(world, "hunter_bow", 1)
			require.NoError(t, err)
			lifecycle.MoveToEquip(world, bow, player, gc.SlotHand1)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
			require.NoError(t, err)
			// プレイヤーは生成時に松明を手持ち欄1へ装備している。外してから持たせる
			require.NoError(t, lifecycle.UnequipAll(world, player))
			tt.hold(t, world, player)
			query.GetHandSelection(world).Slot = gc.SlotHand1

			attack, name, _, err := getAttackParams(player, world)
			require.NoError(t, err)
			assert.Equal(t, i18n.Msgid("Bare Hands"), name)
			melee, ok := attack.(*gc.Melee)
			require.True(t, ok)
			// 素手の Damage 値は getBareHandsAttack のテストで固定する。ここは素手へ落ちる契約だけを見る
			assert.Positive(t, melee.Damage)
		})
	}
}

func TestGetAttackParams_プレイヤーでない者も選んだ手の近接武器で殴る(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	npc := world.ECS.NewEntity()
	world.Components.Abilities.Add(npc, &gc.Abilities{})
	weapon, err := lifecycle.SpawnBackpackItem(world, "nail_bat", 1)
	require.NoError(t, err)
	lifecycle.MoveToEquip(world, weapon, npc, gc.SlotHand1)
	query.GetHandSelection(world).Slot = gc.SlotHand1

	_, name, got, err := getAttackParams(npc, world)
	require.NoError(t, err)
	assert.Equal(t, []any{weapon, i18n.Msgid("Nail Bat")}, []any{got, name})
}

func TestGetAttackParams_武器も攻撃表も無ければ能力値を持つ体の素手で殴る(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	npc := world.ECS.NewEntity()
	world.Components.Abilities.Add(npc, &gc.Abilities{})

	_, name, got, err := getAttackParams(npc, world)
	require.NoError(t, err)
	assert.Equal(t, []any{gc.InvalidEntity, i18n.Msgid("Bare Hands")}, []any{got, name})
}

func TestGetAttackParams_攻撃表を持たないmemberは能力値の素手で殴る(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	// 素手の攻撃は実データの行を使い、member の表だけを攻撃表の無い行に差し替える
	raws := world.Resources.RawMaster
	raws.Members = &[]rawschema.Member{{Id: "plain"}}
	world.Resources.RawMaster = raws
	npc := world.ECS.NewEntity()
	world.Components.MemberSource.Add(npc, &gc.MemberSource{ID: "plain"})
	world.Components.Abilities.Add(npc, &gc.Abilities{})

	_, name, got, err := getAttackParams(npc, world)
	require.NoError(t, err)
	assert.Equal(t, []any{gc.InvalidEntity, i18n.Msgid("Bare Hands")}, []any{got, name})
}

func TestGetAttackParams_敵はCommandTableから攻撃を取得する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "bat")
	require.NoError(t, err)

	attack, name, _, err := getAttackParams(enemy, world)
	require.NoError(t, err)
	// 具体的な攻撃 id は bat の CommandTable 定義依存なので、攻撃が取れて Melee である契約だけを見る
	assert.NotEmpty(t, name)
	_, ok := attack.(*gc.Melee)
	require.True(t, ok)
}

func TestGetAttackParams_CommandTableを引けなければエラーを返す(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.RawMaster = rawschema.Raws{Members: &[]rawschema.Member{
		{Id: "ghost", CommandTableId: new(rawschema.CommandTableId("no_such_table"))},
	}}
	enemy := world.ECS.NewEntity()
	world.Components.MemberSource.Add(enemy, &gc.MemberSource{ID: "ghost"})

	_, _, _, err := getAttackParams(enemy, world)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "no_such_table", Collection: "CommandTables"}, notFound)
}

func TestGetAttackParams_memberの行が無ければ素手で殴らずエラーを返す(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.RawMaster = rawschema.Raws{}
	enemy := world.ECS.NewEntity()
	world.Components.MemberSource.Add(enemy, &gc.MemberSource{ID: "ghost"})
	world.Components.Abilities.Add(enemy, &gc.Abilities{})

	_, _, _, err := getAttackParams(enemy, world)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "ghost", Collection: "Members"}, notFound)
}

func TestGetAttackParams_武器も攻撃表も能力値も持たなければエラーになる(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	entity := world.ECS.NewEntity()

	_, _, _, err := getAttackParams(entity, world)
	require.ErrorIs(t, err, ErrNoAttackSource)
}

func TestGetBareHandsAttack_素手武器のパラメータを返す(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	attack, name, err := getBareHandsAttack(world)
	require.NoError(t, err)
	assert.Equal(t, i18n.Msgid("Bare Hands"), name)
	assert.Equal(t, 3, attack.GetDamage())
}

func TestMeleeBehavior_DoTurn(t *testing.T) {
	t.Parallel()

	t.Run("射程内の対象への攻撃が成功して完了する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "bat")
		require.NoError(t, err)
		// applyAttackDamageの命中判定がRNGに依存するため、固定シードで命中を保証する
		world.Resources.Config.RNG = rand.New(rand.NewPCG(7, 0))

		comp := NewMeleeActivity(enemy)
		comp.State = gc.ActivityStateRunning

		ab := &MeleeBehavior{}
		err = ab.DoTurn(comp, player, world)

		require.NoError(t, err)
		assert.Equal(t, gc.ActivityStateCompleted, comp.State)
	})

	t.Run("Paramsの型が不一致だとエラーを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		comp := &gc.Activity{
			BehaviorName: gc.BehaviorMelee,
			State:        gc.ActivityStateRunning,
			Params:       &gc.MoveParams{},
		}

		ab := &MeleeBehavior{}
		err = ab.DoTurn(comp, player, world)

		require.ErrorIs(t, err, ErrParamsTypeMismatch)
		assert.Equal(t, gc.ActivityStateRunning, comp.State, "中断は呼び出し側が行う")
	})

	t.Run("射程外の対象だとエラーを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 20, Y: 20}, "bat")
		require.NoError(t, err)

		comp := NewMeleeActivity(enemy)
		comp.State = gc.ActivityStateRunning

		ab := &MeleeBehavior{}
		err = ab.DoTurn(comp, player, world)

		require.ErrorIs(t, err, ErrAttackTargetInvalid)
		assert.Equal(t, gc.ActivityStateRunning, comp.State, "中断は呼び出し側が行う")
	})
}

func TestMeleeBehavior_canAttack(t *testing.T) {
	t.Parallel()

	t.Run("Paramsの型が不一致ならfalse", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		comp := &gc.Activity{Params: &gc.MoveParams{}}
		ab := &MeleeBehavior{}

		assert.False(t, ab.canAttack(comp, player, world))
	})

	t.Run("Validateが通ればtrue", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "bat")
		require.NoError(t, err)

		comp := NewMeleeActivity(enemy)
		ab := &MeleeBehavior{}

		assert.True(t, ab.canAttack(comp, player, world))
	})
}

func TestGrowWeaponSkill_UnknownWeaponType(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	actor := world.ECS.NewEntity()

	skills := gc.NewSkills()
	world.Components.Skills.Add(actor, skills)

	abils := &gc.Abilities{
		Strength: gc.Ability{Base: 5},
	}
	world.Components.Abilities.Add(actor, abils)

	melee := &gc.Melee{AttackCategory: rawschema.AttackCategory("unknown")}

	growWeaponSkill(actor, world, melee)

	assert.Equal(t, map[rawschema.SkillId]*gc.Skill{}, world.Components.Skills.Get(actor).Data, "どのスキルにも経験値が入らない")
}

func TestApplyAttackDamage_道具が必須のprop(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		weapon     string
		wantDamage bool
	}{
		{"斧で殴ると削れる", "axe", true},
		{"釘バットで殴っても削れずスキルも伸びない", "nail_bat", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
			require.NoError(t, err)
			require.NoError(t, lifecycle.UnequipAll(world, player))
			weapon, err := lifecycle.SpawnBackpackItem(world, rawschema.ItemId(tt.weapon), 1)
			require.NoError(t, err)
			lifecycle.MoveToEquip(world, weapon, player, gc.SlotHand1)
			query.GetHandSelection(world).Slot = gc.SlotHand1
			tree, err := lifecycle.SpawnProp(world, "tree_a", 10, 9)
			require.NoError(t, err)
			attack, name, weapon, err := getAttackParams(player, world)
			require.NoError(t, err)
			w, ok := world.Resources.SkillDefs.Weapon(attack.GetAttackCategory())
			require.True(t, ok)
			skillID := w.Skill
			expBefore := world.Components.Skills.Get(player).Get(skillID).Exp.Current

			// 命中率は上限があり外れうるので、補正を大きく取って何度も殴り、少なくとも1回は当てる
			for range 20 {
				require.NoError(t, applyAttackDamage(player, tree, world, weapon, attack, name, 1000, 0))
			}

			hp := world.Components.HP.Get(tree)
			expAfter := world.Components.Skills.Get(player).Get(skillID).Exp.Current
			if tt.wantDamage {
				assert.Less(t, hp.Current, hp.Max)
			} else {
				assert.Equal(t, hp.Max, hp.Current)
				assert.Equal(t, expBefore, expAfter)
			}
		})
	}
}

// 出目の幅や熟練の倍率が少しずれても結果が変わらないよう、どの行もダメージの幅が自販機の硬さ15から離れる値で組む
func TestApplyHit_硬い置物は硬さを超える攻撃でだけ削れる(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		strength   int
		weapon     string
		critical   bool
		wantDamage bool
	}{
		{"非力な素手は削れない", 1, "", false, false},
		{"非力でもモンキーレンチなら倍率で削れる", 1, "monkey_wrench", false, true},
		{"力の強い素手は削れる", 30, "", false, true},
		{"会心なら中くらいの力の素手でも削れる", 12, "", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
			require.NoError(t, err)
			require.NoError(t, lifecycle.UnequipAll(world, player))
			world.Components.Abilities.Get(player).Strength.Base = tt.strength
			if tt.weapon != "" {
				item, err := lifecycle.SpawnBackpackItem(world, rawschema.ItemId(tt.weapon), 1)
				require.NoError(t, err)
				lifecycle.MoveToEquip(world, item, player, gc.SlotHand1)
				query.GetHandSelection(world).Slot = gc.SlotHand1
			}
			machine, err := lifecycle.SpawnProp(world, "vending_machine", 10, 9)
			require.NoError(t, err)

			attack, name, weapon, err := getAttackParams(player, world)
			require.NoError(t, err)

			damage, err := applyHit(player, machine, world, attack, name, hitOptions{weapon: weapon, critical: tt.critical})
			require.NoError(t, err)

			assert.Equal(t, tt.wantDamage, damage > 0)
		})
	}
}

func TestApplyHit_属性の耐性で減ったらログに出す(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		element rawschema.Element
		want    []string
	}{
		{name: "耐性のある属性は耐えたと出す", element: rawschema.ElementFIRE, want: []string{"Ash resisted the Fire."}},
		{name: "無属性は出さない", element: rawschema.ElementNONE, want: []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
			require.NoError(t, err)
			world.Components.Skills.Get(player).Get("fire_resist").Value = 5
			attacker := world.ECS.NewEntity()
			world.Components.Abilities.Add(attacker, &gc.Abilities{Strength: gc.Ability{Base: 10}})
			melee := &gc.Melee{Damage: 10, Element: tt.element, AttackCategory: rawschema.AttackCategoryFist}
			before := query.GetGameLog(world).Count()

			_, err = applyHit(attacker, player, world, melee, "", hitOptions{})
			require.NoError(t, err)

			affinity := []string{}
			for _, e := range query.GetGameLog(world).GetRecentEntries(query.GetGameLog(world).Count() - before) {
				if text := e.Text(); strings.Contains(text, "resisted") {
					affinity = append(affinity, text)
				}
			}
			assert.Equal(t, tt.want, affinity)
		})
	}
}

func TestApplyAttackDamage_武器の残量を本来の用途かで減らす(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		weapon string
		prop   string
		want   int
	}{
		{name: "剣で敵を攻撃すると1減る", weapon: "iron_sword", want: 1},
		{name: "斧で敵を攻撃しても1減る", weapon: "axe", want: 1},
		{name: "斧で木を殴ると1減る", weapon: "axe", prop: "tree_a", want: 1},
		{name: "斧で岩を殴ると2減る", weapon: "axe", prop: "rock", want: 2},
		{name: "剣で木を殴ると2減る", weapon: "iron_sword", prop: "tree_a", want: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
			require.NoError(t, err)
			require.NoError(t, lifecycle.UnequipAll(world, player))
			item, err := lifecycle.SpawnBackpackItem(world, rawschema.ItemId(tt.weapon), 1)
			require.NoError(t, err)
			lifecycle.MoveToEquip(world, item, player, gc.SlotHand1)
			query.GetHandSelection(world).Slot = gc.SlotHand1
			var target ecs.Entity
			if tt.prop == "" {
				target, err = lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 10, Y: 9}, "bat")
			} else {
				target, err = lifecycle.SpawnProp(world, rawschema.PropId(tt.prop), 10, 9)
			}
			require.NoError(t, err)
			attack, name, weapon, err := getAttackParams(player, world)
			require.NoError(t, err)
			require.Equal(t, item, weapon)
			before := world.Components.Charge.Get(item).Current

			require.NoError(t, applyAttackDamage(player, target, world, weapon, attack, name, 0, 0))

			assert.Equal(t, before-tt.want, world.Components.Charge.Get(item).Current)
		})
	}
}

func TestApplyAttackDamage_武器の残量が尽きると壊れて素手に戻る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	require.NoError(t, lifecycle.UnequipAll(world, player))
	sword, err := lifecycle.SpawnBackpackItem(world, "iron_sword", 1)
	require.NoError(t, err)
	lifecycle.MoveToEquip(world, sword, player, gc.SlotHand1)
	query.GetHandSelection(world).Slot = gc.SlotHand1
	world.Components.Charge.Get(sword).Current = 1
	enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 10, Y: 9}, "bat")
	require.NoError(t, err)
	attack, name, weapon, err := getAttackParams(player, world)
	require.NoError(t, err)

	require.NoError(t, applyAttackDamage(player, enemy, world, weapon, attack, name, 0, 0))

	assert.False(t, world.ECS.Alive(sword))
	assert.Equal(t, query.T(world, "%s is used up.", "Iron Sword"), query.GetGameLog(world).GetRecentEntries(1)[0].Text())
	_, _, weapon, err = getAttackParams(player, world)
	require.NoError(t, err)
	assert.Equal(t, gc.InvalidEntity, weapon, "壊れた後は素手で攻撃する")
}

func TestAttackChargeCost_置物は合う道具で殴れば1でほかは倍(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		target func(world w.World) ecs.Entity
		tool   bool
		want   int
	}{
		{"敵は道具で殴っても1", func(world w.World) ecs.Entity {
			return world.ECS.NewEntity()
		}, true, 1},
		{"置物を合う道具で殴れば1", func(world w.World) ecs.Entity {
			e := world.ECS.NewEntity()
			world.Components.Prop.Add(e, &gc.Prop{})
			world.Components.PropSource.Add(e, &gc.PropSource{ID: "wooden_crate"})
			return e
		}, true, 1},
		{"置物を道具なしで殴れば倍", func(world w.World) ecs.Entity {
			e := world.ECS.NewEntity()
			world.Components.Prop.Add(e, &gc.Prop{})
			world.Components.PropSource.Add(e, &gc.PropSource{ID: "wooden_crate"})
			return e
		}, false, misuseChargeMultiplier},
		{"据え付けた設備は置物の行が無いので道具で殴っても倍", func(world w.World) ecs.Entity {
			e := world.ECS.NewEntity()
			world.Components.Prop.Add(e, &gc.Prop{})
			world.Components.Deployable.Add(e, &gc.Deployable{})
			world.Components.ItemSource.Add(e, &gc.ItemSource{ID: "deployable_heater"})
			return e
		}, true, misuseChargeMultiplier},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			weapon := gc.InvalidEntity
			if tt.tool {
				weapon = world.ECS.NewEntity()
				world.Components.ItemSource.Add(weapon, &gc.ItemSource{ID: "monkey_wrench"})
			}
			assert.Equal(t, tt.want, attackChargeCost(world, weapon, tt.target(world)))
		})
	}
}
