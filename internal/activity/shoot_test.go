package activity

import (
	"math"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/formula"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	iw "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setupShootingWorld は射撃テスト用のWorldを構築する。
// プレイヤーと敵を配置し、プレイヤーにハンドガンを装備させて弾薬を持たせる
func setupShootingWorld(t *testing.T) (world iw.World, player, enemy, weaponEntity ecs.Entity) {
	t.Helper()
	world = testutil.InitTestWorld(t)

	// プレイヤーを生成
	p, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)

	// ハンドガンを生成して装備
	we, err := lifecycle.SpawnBackpackItem(world, "handgun", 1)
	require.NoError(t, err)
	lifecycle.MoveToEquip(world, we, p, gc.SlotHand1)
	query.GetHandSelection(world).Slot = gc.SlotHand1
	// 武器は空で出現するので装填済みにする
	fire := world.Components.Fire.Get(we)
	fire.Magazine = fire.MagazineSize
	fire.LoadedAmmo = "9mm_fmj"

	// 弾薬を持たせる
	_, err = lifecycle.SpawnBackpackItem(world, "9mm_fmj", 30)
	require.NoError(t, err)

	// 敵を生成（射程内）
	e, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 13, Y: 10}, "fireball")
	require.NoError(t, err)

	// 敵の位置を探索済みにする
	query.GetCurrentStageField(world).ExploredTiles[gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 13, Y: 10}}] = true

	return world, p, e, we
}

// === ShootBehavior テスト ===

func TestShootBehavior_Info(t *testing.T) {
	t.Parallel()
	sa := &ShootBehavior{}
	info := sa.Info()
	assert.Equal(t, "Shoot", info.Name)
	assert.Equal(t, gc.BehaviorShoot, sa.Name())
	assert.False(t, info.Interruptible)
}

func TestShootBehavior_Validate(t *testing.T) {
	t.Parallel()

	t.Run("正常な射撃が検証を通過する", func(t *testing.T) {
		t.Parallel()
		world, player, enemy, _ := setupShootingWorld(t)

		sa := &ShootBehavior{}
		activity := NewActivity(gc.BehaviorShoot, 0)
		activity.Params = &gc.ShootParams{Target: enemy}

		err := sa.Validate(activity, player, world)
		assert.NoError(t, err)
	})

	t.Run("ターゲット未設定でエラー", func(t *testing.T) {
		t.Parallel()
		world, player, _, _ := setupShootingWorld(t)

		sa := &ShootBehavior{}
		activity := NewActivity(gc.BehaviorShoot, 0)

		err := sa.Validate(activity, player, world)
		assert.Error(t, err)
	})

	t.Run("弾切れは不変条件違反でシステムエラー", func(t *testing.T) {
		t.Parallel()
		world, player, enemy, weaponEntity := setupShootingWorld(t)

		// マガジンを空にする
		fire := world.Components.Fire.Get(weaponEntity)
		fire.Magazine = 0

		sa := &ShootBehavior{}
		activity := NewActivity(gc.BehaviorShoot, 0)
		activity.Params = &gc.ShootParams{Target: enemy}

		err := sa.Validate(activity, player, world)
		require.Error(t, err)
		var ve *UserError
		require.NotErrorAs(t, err, &ve)
	})

	t.Run("射程外は不変条件違反でシステムエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		we, err := lifecycle.SpawnBackpackItem(world, "handgun", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		// ハンドガンの最大射程(8)より遠くに配置
		enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 20, Y: 10}, "fireball")
		require.NoError(t, err)

		sa := &ShootBehavior{}
		activity := NewActivity(gc.BehaviorShoot, 0)
		activity.Params = &gc.ShootParams{Target: enemy}

		err = sa.Validate(activity, player, world)
		require.Error(t, err)
		var ve *UserError
		require.NotErrorAs(t, err, &ve)
	})

	t.Run("近接武器は不変条件違反でシステムエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		// 近接武器（木刀）を装備
		we, err := lifecycle.SpawnBackpackItem(world, "wooden_sword", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 12, Y: 10}, "fireball")
		require.NoError(t, err)

		sa := &ShootBehavior{}
		activity := NewActivity(gc.BehaviorShoot, 0)
		activity.Params = &gc.ShootParams{Target: enemy}

		err = sa.Validate(activity, player, world)
		require.Error(t, err)
		var ve *UserError
		require.NotErrorAs(t, err, &ve)
	})

	t.Run("射線上に壁があると不変条件違反でシステムエラー", func(t *testing.T) {
		t.Parallel()
		world, player, enemy, _ := setupShootingWorld(t)

		// 射線上に壁を配置
		wall := world.ECS.NewEntity()
		world.Components.GridElement.Add(wall, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 11, Y: 10}})
		world.Components.Tile.Add(wall, &gc.Tile{})
		world.Components.Passage.Add(wall, &gc.Passage{})
		world.Components.Visibility.Add(wall, &gc.Visibility{})

		sa := &ShootBehavior{}
		activity := NewActivity(gc.BehaviorShoot, 0)
		activity.Params = &gc.ShootParams{Target: enemy}

		err := sa.Validate(activity, player, world)
		require.Error(t, err)
		var ve *UserError
		require.NotErrorAs(t, err, &ve)
	})

	t.Run("死亡した攻撃者はエラー", func(t *testing.T) {
		t.Parallel()
		world, player, enemy, _ := setupShootingWorld(t)
		world.Components.Dead.Add(player, &gc.Dead{})

		sa := &ShootBehavior{}
		activity := NewActivity(gc.BehaviorShoot, 0)
		activity.Params = &gc.ShootParams{Target: enemy}

		err := sa.Validate(activity, player, world)
		assert.ErrorIs(t, err, ErrAttackerDead)
	})

	t.Run("死亡したターゲットは不変条件違反でシステムエラー", func(t *testing.T) {
		t.Parallel()
		world, player, enemy, _ := setupShootingWorld(t)
		world.Components.Dead.Add(enemy, &gc.Dead{})

		sa := &ShootBehavior{}
		activity := NewActivity(gc.BehaviorShoot, 0)
		activity.Params = &gc.ShootParams{Target: enemy}

		err := sa.Validate(activity, player, world)
		require.Error(t, err)
		var ve *UserError
		require.NotErrorAs(t, err, &ve)
	})
}

func TestShootBehavior_DoTurn(t *testing.T) {
	t.Parallel()

	t.Run("弾薬が1消費される", func(t *testing.T) {
		t.Parallel()
		world, player, enemy, weaponEntity := setupShootingWorld(t)

		fire := world.Components.Fire.Get(weaponEntity)
		before := fire.Magazine
		chargeBefore := world.Components.Charge.Get(weaponEntity).Current

		sa := &ShootBehavior{}
		comp := NewActivity(gc.BehaviorShoot, 0)
		comp.Params = &gc.ShootParams{Target: enemy}

		err := sa.DoTurn(comp, player, world)
		require.NoError(t, err)

		assert.Equal(t, before-1, fire.Magazine)
		assert.Equal(t, chargeBefore-1, world.Components.Charge.Get(weaponEntity).Current, "撃つと銃の残量も1減る")
		assert.Equal(t, gc.ActivityStateCompleted, comp.State)
	})

	t.Run("撃ち切ると装填の記録を消す", func(t *testing.T) {
		t.Parallel()
		world, player, enemy, weaponEntity := setupShootingWorld(t)
		fire := world.Components.Fire.Get(weaponEntity)
		fire.Magazine = 1
		fire.LoadedAccuracyBonus = 5
		fire.LoadedDamageBonus = -2

		sa := &ShootBehavior{}
		comp := NewActivity(gc.BehaviorShoot, 0)
		comp.Params = &gc.ShootParams{Target: enemy}

		require.NoError(t, sa.DoTurn(comp, player, world))
		fire = world.Components.Fire.Get(weaponEntity)
		assert.Equal(t, 0, fire.Magazine)
		assert.Empty(t, fire.LoadedAmmo)
		assert.Zero(t, fire.LoadedAccuracyBonus)
		assert.Zero(t, fire.LoadedDamageBonus)
	})

	t.Run("弾倉を持たない武器は弾無しで撃ち残量だけが減る", func(t *testing.T) {
		t.Parallel()
		world, player, enemy, _ := setupShootingWorld(t)
		staff, err := lifecycle.SpawnBackpackItem(world, "crystal_staff", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, staff, player, gc.SlotHand1)
		chargeBefore := world.Components.Charge.Get(staff).Current

		sa := &ShootBehavior{}
		comp := NewActivity(gc.BehaviorShoot, 0)
		comp.Params = &gc.ShootParams{Target: enemy}

		require.NoError(t, sa.Validate(comp, player, world))
		require.NoError(t, sa.DoTurn(comp, player, world))
		assert.Equal(t, 0, world.Components.Fire.Get(staff).Magazine)
		assert.Equal(t, chargeBefore-1, world.Components.Charge.Get(staff).Current)
		assert.Equal(t, gc.ActivityStateCompleted, comp.State)
	})

	t.Run("最後の1発で銃が壊れても撃ち終える", func(t *testing.T) {
		t.Parallel()
		world, player, enemy, weaponEntity := setupShootingWorld(t)
		world.Components.Charge.Get(weaponEntity).Current = 1

		sa := &ShootBehavior{}
		comp := NewActivity(gc.BehaviorShoot, 0)
		comp.Params = &gc.ShootParams{Target: enemy}

		require.NoError(t, sa.DoTurn(comp, player, world))
		assert.False(t, world.ECS.Alive(weaponEntity), "残量が尽きた銃は消える")
		assert.Equal(t, gc.ActivityStateCompleted, comp.State)
	})

	t.Run("ターゲット未設定でエラーを返す", func(t *testing.T) {
		t.Parallel()
		world, player, _, _ := setupShootingWorld(t)

		sa := &ShootBehavior{}
		comp := NewActivity(gc.BehaviorShoot, 0)

		err := sa.DoTurn(comp, player, world)
		require.ErrorIs(t, err, ErrParamsTypeMismatch)
		assert.Equal(t, gc.ActivityStateRunning, comp.State, "中断は呼び出し側が行う")
	})
}

func TestExecute_Shoot(t *testing.T) {
	t.Parallel()

	t.Run("射撃が即時実行され弾薬が消費される", func(t *testing.T) {
		t.Parallel()
		world, player, enemy, weaponEntity := setupShootingWorld(t)

		fire := world.Components.Fire.Get(weaponEntity)
		before := fire.Magazine

		_, err := Execute(NewShootActivity(enemy), player, world)
		require.NoError(t, err)

		// 1ターンアクションなので即時完了し、Activityは残らない
		assert.False(t, world.Components.Activity.Has(player))
		// 弾薬が消費されている
		assert.Equal(t, before-1, fire.Magazine)
	})

	t.Run("近接武器では射撃しない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		we, err := lifecycle.SpawnBackpackItem(world, "wooden_sword", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 12, Y: 10}, "fireball")
		require.NoError(t, err)

		_, err = Execute(NewShootActivity(enemy), player, world)
		require.Error(t, err)

		assert.False(t, world.Components.Activity.Has(player))
	})
}

// === CanShootTarget テスト ===

func TestCanShootTarget(t *testing.T) {
	t.Parallel()

	t.Run("射程内の敵は射撃可能", func(t *testing.T) {
		t.Parallel()
		world, player, enemy, _ := setupShootingWorld(t)

		assert.True(t, CanShootTarget(player, enemy, world))
	})

	t.Run("射程外の敵は射撃不可", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		we, err := lifecycle.SpawnBackpackItem(world, "handgun", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		// ハンドガン最大射程(8)より遠く
		enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 20, Y: 10}, "fireball")
		require.NoError(t, err)

		assert.False(t, CanShootTarget(player, enemy, world))
	})

	t.Run("射線上に壁があると射撃不可", func(t *testing.T) {
		t.Parallel()
		world, player, enemy, _ := setupShootingWorld(t)

		wall := world.ECS.NewEntity()
		world.Components.GridElement.Add(wall, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 11, Y: 10}})
		world.Components.Tile.Add(wall, &gc.Tile{})
		world.Components.Passage.Add(wall, &gc.Passage{})
		world.Components.Visibility.Add(wall, &gc.Visibility{})

		assert.False(t, CanShootTarget(player, enemy, world))
	})

	t.Run("死亡した敵は射撃不可", func(t *testing.T) {
		t.Parallel()
		world, player, enemy, _ := setupShootingWorld(t)
		world.Components.Dead.Add(enemy, &gc.Dead{})

		assert.False(t, CanShootTarget(player, enemy, world))
	})
}

// === EntityDistance テスト ===

func TestEntityDistance(t *testing.T) {
	t.Parallel()

	t.Run("同じ位置なら距離0", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		a := world.ECS.NewEntity()
		world.Components.GridElement.Add(a, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
		b := world.ECS.NewEntity()
		world.Components.GridElement.Add(b, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})

		assert.Equal(t, 0.0, EntityDistance(a, b, world))
	})

	t.Run("水平距離", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		a := world.ECS.NewEntity()
		world.Components.GridElement.Add(a, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}})
		b := world.ECS.NewEntity()
		world.Components.GridElement.Add(b, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 0}})

		assert.Equal(t, 3.0, EntityDistance(a, b, world))
	})

	t.Run("斜め距離", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		a := world.ECS.NewEntity()
		world.Components.GridElement.Add(a, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}})
		b := world.ECS.NewEntity()
		world.Components.GridElement.Add(b, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 4}})

		assert.Equal(t, 5.0, EntityDistance(a, b, world))
	})

	t.Run("GridElementがないと最大値を返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		a := world.ECS.NewEntity()
		b := world.ECS.NewEntity()

		assert.Equal(t, math.MaxFloat64, EntityDistance(a, b, world))
	})
}

// === checkLineOfSight テスト ===

func TestCheckLineOfSight(t *testing.T) {
	t.Parallel()

	t.Run("遮蔽物なしなら通過", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		actor := world.ECS.NewEntity()
		world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}})
		target := world.ECS.NewEntity()
		world.Components.GridElement.Add(target, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 0}})

		blocked, coverCount := checkLineOfSight(actor, target, world)
		assert.False(t, blocked)
		assert.Equal(t, 0, coverCount)
	})

	t.Run("壁があるとブロックされる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		actor := world.ECS.NewEntity()
		world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}})
		target := world.ECS.NewEntity()
		world.Components.GridElement.Add(target, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 0}})

		wall := world.ECS.NewEntity()
		world.Components.GridElement.Add(wall, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 0}})
		world.Components.Tile.Add(wall, &gc.Tile{})
		world.Components.Passage.Add(wall, &gc.Passage{})
		world.Components.Visibility.Add(wall, &gc.Visibility{})

		blocked, _ := checkLineOfSight(actor, target, world)
		assert.True(t, blocked)
	})

	t.Run("遮蔽物はカバーとしてカウントされる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		actor := world.ECS.NewEntity()
		world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}})
		target := world.ECS.NewEntity()
		world.Components.GridElement.Add(target, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 0}})

		// 通れないが見通せる置物 → 遮蔽物
		cover := world.ECS.NewEntity()
		world.Components.GridElement.Add(cover, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 2, Y: 0}})
		world.Components.Prop.Add(cover, &gc.Prop{})
		world.Components.Passage.Add(cover, &gc.Passage{})
		world.Components.Visibility.Add(cover, &gc.Visibility{SeeThrough: true})

		blocked, coverCount := checkLineOfSight(actor, target, world)
		assert.False(t, blocked)
		assert.Equal(t, 1, coverCount)
	})

	t.Run("見通せないが通れる置物は遮蔽物に数えず遮る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		actor := world.ECS.NewEntity()
		world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}})
		target := world.ECS.NewEntity()
		world.Components.GridElement.Add(target, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 0}})

		// 茂みやシャッターのように、通れるが視線は通らない置物
		thicket := world.ECS.NewEntity()
		world.Components.GridElement.Add(thicket, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 2, Y: 0}})
		world.Components.Prop.Add(thicket, &gc.Prop{})
		world.Components.Visibility.Add(thicket, &gc.Visibility{})
		world.Components.Passage.Add(thicket, &gc.Passage{Passable: true, Cost: 60})

		blocked, coverCount := checkLineOfSight(actor, target, world)
		assert.True(t, blocked)
		assert.Equal(t, 0, coverCount)
	})

	t.Run("壊れて掃除を待つ置物は遮らず遮蔽物にもならない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		actor := world.ECS.NewEntity()
		world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}})
		target := world.ECS.NewEntity()
		world.Components.GridElement.Add(target, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 0}})

		shelf := world.ECS.NewEntity()
		world.Components.GridElement.Add(shelf, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 2, Y: 0}})
		world.Components.Prop.Add(shelf, &gc.Prop{})
		world.Components.Passage.Add(shelf, &gc.Passage{})
		world.Components.Visibility.Add(shelf, &gc.Visibility{})
		world.Components.Dead.Add(shelf, &gc.Dead{})

		blocked, coverCount := checkLineOfSight(actor, target, world)
		assert.False(t, blocked)
		assert.Equal(t, 0, coverCount)
	})

	t.Run("射線上のキャラクターとアイテムと通れる床は遮蔽物にならない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		actor := world.ECS.NewEntity()
		world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}})
		target := world.ECS.NewEntity()
		world.Components.GridElement.Add(target, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 0}})

		character := world.ECS.NewEntity()
		world.Components.GridElement.Add(character, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 0}})
		item := world.ECS.NewEntity()
		world.Components.GridElement.Add(item, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 2, Y: 0}})
		world.Components.Item.Add(item, &gc.Item{})
		floor := world.ECS.NewEntity()
		world.Components.GridElement.Add(floor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 0}})
		world.Components.Tile.Add(floor, &gc.Tile{})
		world.Components.Passage.Add(floor, &gc.Passage{Passable: true})
		world.Components.Visibility.Add(floor, &gc.Visibility{SeeThrough: true})

		blocked, coverCount := checkLineOfSight(actor, target, world)
		assert.False(t, blocked)
		assert.Equal(t, 0, coverCount)
	})
}

// === calculateRangedHitModifier テスト ===

func TestCalculateRangedHitModifier(t *testing.T) {
	t.Parallel()

	t.Run("最適射程内はペナルティなし", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		actor := world.ECS.NewEntity()
		world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}})
		target := world.ECS.NewEntity()
		world.Components.GridElement.Add(target, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 0}})

		fire := &gc.Fire{AttackCategory: rawschema.AttackCategoryHandgun}
		mod := calculateRangedHitModifier(actor, target, fire, world)
		assert.Equal(t, 0, mod)
	})

	t.Run("最適射程超過でペナルティ", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		actor := world.ECS.NewEntity()
		world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}})
		// ハンドガン: 最適射程3, ペナルティ8%/tile → 距離6なら(6-3)*8=24%ペナルティ
		target := world.ECS.NewEntity()
		world.Components.GridElement.Add(target, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 6, Y: 0}})

		fire := &gc.Fire{AttackCategory: rawschema.AttackCategoryHandgun}
		mod := calculateRangedHitModifier(actor, target, fire, world)
		assert.Negative(t, mod)
	})

	t.Run("遮蔽物があるとさらにペナルティ", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		actor := world.ECS.NewEntity()
		world.Components.GridElement.Add(actor, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}})
		target := world.ECS.NewEntity()
		world.Components.GridElement.Add(target, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 0}})

		cover := world.ECS.NewEntity()
		world.Components.GridElement.Add(cover, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 2, Y: 0}})
		world.Components.Prop.Add(cover, &gc.Prop{})
		world.Components.Passage.Add(cover, &gc.Passage{})
		world.Components.Visibility.Add(cover, &gc.Visibility{SeeThrough: true})

		fire := &gc.Fire{AttackCategory: rawschema.AttackCategoryHandgun}
		mod := calculateRangedHitModifier(actor, target, fire, world)
		assert.Equal(t, -CoverPenaltyPerObject, mod)
	})
}

// === getEquippedFire テスト ===

func TestGetEquippedFire(t *testing.T) {
	t.Parallel()

	t.Run("遠距離武器が取得できる", func(t *testing.T) {
		t.Parallel()
		world, player, _, _ := setupShootingWorld(t)

		fire, _, _, err := getEquippedFire(player, world)
		require.NoError(t, err)
		assert.Positive(t, fire.MagazineSize)
	})

	t.Run("武器未装備でエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		_, _, _, err = getEquippedFire(player, world)
		assert.ErrorIs(t, err, ErrShootNoFireWeapon)
	})
}

// === CalculateShootHitRate テスト ===

func TestCalculateShootHitRate(t *testing.T) {
	t.Parallel()

	t.Run("命中率が最低値以上最大値以下", func(t *testing.T) {
		t.Parallel()
		world, player, enemy, _ := setupShootingWorld(t)

		hitRate := CalculateShootHitRate(player, enemy, world)
		assert.GreaterOrEqual(t, hitRate, formula.MinHitRate)
		assert.LessOrEqual(t, hitRate, formula.MaxHitRate)
	})

	t.Run("遠距離ほど命中率が下がる", func(t *testing.T) {
		t.Parallel()
		worldNear, playerNear, _, _ := setupShootingWorld(t)

		// 近い敵（距離3）
		nearEnemy, err := lifecycle.SpawnEnemy(worldNear, plane.Coord[consts.Tile]{X: 13, Y: 10}, "fireball")
		require.NoError(t, err)
		nearRate := CalculateShootHitRate(playerNear, nearEnemy, worldNear)

		// 遠い敵用のWorldを別に構築
		worldFar, playerFar, _, _ := setupShootingWorld(t)
		farEnemy, err := lifecycle.SpawnEnemy(worldFar, plane.Coord[consts.Tile]{X: 17, Y: 10}, "fireball")
		require.NoError(t, err)
		farRate := CalculateShootHitRate(playerFar, farEnemy, worldFar)

		assert.Greater(t, nearRate, farRate, "近い方が命中率が高い")
	})
}
