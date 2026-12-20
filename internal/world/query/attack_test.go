package query

import (
	"testing"

	"github.com/kijimaD/ruins/internal/i18n"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetAttackFromCommandTable(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	// 既存の「スライム」コマンドテーブルを使用する
	enemy := world.ECS.NewEntity()
	world.Components.MemberSource.Add(enemy, &gc.MemberSource{ID: "slime"})

	// テスト実行
	attack, weaponName, err := GetAttackFromCommandTable(world, enemy)

	// 検証: 有効な攻撃が返されることを確認する
	require.NoError(t, err)
	assert.NotEmpty(t, weaponName)
	assert.NotNil(t, attack)
	assert.Positive(t, attack.GetDamage())
}

func TestGetAttackFromCommandTable_NoCommandTable(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	// CommandTableを持たないエンティティ
	enemy := world.ECS.NewEntity()

	// テスト実行
	_, _, err := GetAttackFromCommandTable(world, enemy)

	// 検証
	require.ErrorIs(t, err, errNoCommandTable)
}

func TestGetAttackFromCommandTable_重みを持つ行が無い(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.RawMaster = rawschema.Raws{
		CommandTables: &[]rawschema.CommandTable{{
			Id: "idle", Name: "Idle", Entries: []rawschema.CommandTableEntry{{BodyAttack: new(rawschema.BodyAttackId("bite")), Weight: 0}},
		}},
		Members: &[]rawschema.Member{{Id: "idler", CommandTableId: new(rawschema.CommandTableId("idle"))}},
	}
	enemy := world.ECS.NewEntity()
	world.Components.MemberSource.Add(enemy, &gc.MemberSource{ID: "idler"})

	_, _, err := GetAttackFromCommandTable(world, enemy)

	require.ErrorIs(t, err, errEmptyCommandTable)
}

func TestGetFireFromWeapon(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	weapon := world.ECS.NewEntity()
	world.Components.Name.Add(weapon, &gc.Name{Name: "火炎放射器"})
	world.Components.Fire.Add(weapon, &gc.Fire{
		Damage:      5,
		Accuracy:    80,
		AttackCount: 1,
		Element:     rawschema.ElementFIRE,
	})

	fire, name, err := GetFireFromWeapon(world, weapon)
	require.NoError(t, err)
	assert.Equal(t, i18n.Msgid("火炎放射器"), name)
	assert.Equal(t, 5, fire.GetDamage())
	assert.Equal(t, rawschema.ElementFIRE, fire.GetElement())
}

func TestGetFireFromWeapon_NoFireComponent(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	weapon := world.ECS.NewEntity()
	world.Components.Name.Add(weapon, &gc.Name{Name: "近接武器"})

	_, _, err := GetFireFromWeapon(world, weapon)
	require.ErrorIs(t, err, errWeaponNoFire)
}

func TestGetFireFromWeapon_NoName(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	weapon := world.ECS.NewEntity()

	_, _, err := GetFireFromWeapon(world, weapon)
	require.ErrorIs(t, err, errWeaponNoName)
}

func TestGetMeleeFromWeapon_NoName(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	weapon := world.ECS.NewEntity()

	_, _, err := GetMeleeFromWeapon(world, weapon)
	require.ErrorIs(t, err, errWeaponNoName)
}

func TestGetMeleeFromWeapon_NoMelee(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	weapon := world.ECS.NewEntity()
	world.Components.Name.Add(weapon, &gc.Name{Name: "防具"})

	_, _, err := GetMeleeFromWeapon(world, weapon)
	require.ErrorIs(t, err, errWeaponNoMelee)
}

// 統合テスト: 敵とプレイヤーの攻撃取得が共通のAttackerインターフェースを返す
func TestAttackUnification(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	// 敵の攻撃取得
	enemy := world.ECS.NewEntity()
	world.Components.MemberSource.Add(enemy, &gc.MemberSource{ID: "slime"})
	enemyAttack, enemyWeaponName, err := GetAttackFromCommandTable(world, enemy)
	require.NoError(t, err)

	// 取得した敵の攻撃が有効であることを検証する
	assert.NotEmpty(t, enemyWeaponName)
	assert.NotNil(t, enemyAttack)
	assert.Positive(t, enemyAttack.GetDamage())

	// プレイヤーの武器攻撃取得も同じインターフェースで動作することを確認
	playerWeapon := world.ECS.NewEntity()
	world.Components.Name.Add(playerWeapon, &gc.Name{Name: "体当たり"})
	world.Components.Melee.Add(playerWeapon, &gc.Melee{
		Damage:         1,
		Accuracy:       100,
		AttackCount:    1,
		Element:        rawschema.ElementNONE,
		AttackCategory: rawschema.AttackCategoryFist,
	})
	playerAttack, playerWeaponName, err := GetMeleeFromWeapon(world, playerWeapon)
	require.NoError(t, err)
	assert.Equal(t, i18n.Msgid("体当たり"), playerWeaponName)
	assert.Equal(t, 1, playerAttack.GetDamage())
	assert.Equal(t, rawschema.ElementNONE, playerAttack.GetElement())

	// 両方ともAttackerインターフェースを満たすことを検証する
	assert.Implements(t, (*gc.Attacker)(nil), enemyAttack)
	assert.Implements(t, (*gc.Attacker)(nil), playerAttack)
}
