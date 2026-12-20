package activity

import (
	"testing"

	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/mlange-42/ark/ecs"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestReloadBehavior_Info(t *testing.T) {
	t.Parallel()
	ra := &ReloadBehavior{}
	info := ra.Info()
	assert.Equal(t, "Reload", info.Name)
	assert.Equal(t, gc.BehaviorReload, ra.Name())
	assert.True(t, info.Interruptible)
}

func TestReloadBehavior_Validate(t *testing.T) {
	t.Parallel()

	t.Run("正常なリロードが検証を通過する", func(t *testing.T) {
		t.Parallel()
		world, player, _, weaponEntity := setupShootingWorld(t)

		// マガジンを空にする
		fire := world.Components.Fire.Get(weaponEntity)
		fire.Magazine = 0

		ra := &ReloadBehavior{}
		comp := NewActivity(gc.BehaviorReload, 0)

		err := ra.Validate(comp, player, world)
		assert.NoError(t, err)
	})

	t.Run("マガジン満タンなら不要", func(t *testing.T) {
		t.Parallel()
		world, player, _, _ := setupShootingWorld(t)

		ra := &ReloadBehavior{}
		comp := NewActivity(gc.BehaviorReload, 0)

		err := ra.Validate(comp, player, world)
		var ve *UserError
		assert.ErrorAs(t, err, &ve)
	})

	t.Run("弾薬なしでエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		we, err := lifecycle.SpawnBackpackItem(world, "handgun", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		// マガジンを空にする（弾薬アイテムは持っていない）
		fire := world.Components.Fire.Get(we)
		fire.Magazine = 0

		ra := &ReloadBehavior{}
		comp := NewActivity(gc.BehaviorReload, 0)

		err = ra.Validate(comp, player, world)
		var ve *UserError
		assert.ErrorAs(t, err, &ve)
	})

	t.Run("近接武器ではリロード不可", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		we, err := lifecycle.SpawnBackpackItem(world, "wooden_sword", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		ra := &ReloadBehavior{}
		comp := NewActivity(gc.BehaviorReload, 0)

		err = ra.Validate(comp, player, world)
		var ve *UserError
		assert.ErrorAs(t, err, &ve)
	})

	t.Run("弾を使わない武器はリロードしない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		we, err := lifecycle.SpawnBackpackItem(world, "crystal_staff", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		ra := &ReloadBehavior{}
		err = ra.Validate(NewActivity(gc.BehaviorReload, 0), player, world)
		var ve *UserError
		require.ErrorAs(t, err, &ve)
		assert.Equal(t, query.T(world, "this weapon does not use ammo"), ve.Msg)
	})

	t.Run("別の弾種が残弾以下しか無ければ入れ替えない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		we, err := lifecycle.SpawnBackpackItem(world, "handgun", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		fire := world.Components.Fire.Get(we)
		fire.Magazine = 3
		fire.LoadedAmmo = "9mm_hp"
		_, err = lifecycle.SpawnBackpackItem(world, "9mm_ap", 3)
		require.NoError(t, err)

		ra := &ReloadBehavior{}
		err = ra.Validate(NewActivity(gc.BehaviorReload, 0), player, world)
		var ve *UserError
		require.ErrorAs(t, err, &ve)
		assert.Equal(t, query.T(world, "not enough ammo to swap"), ve.Msg)
	})
}

func TestReloadBehavior_Start(t *testing.T) {
	t.Parallel()

	t.Run("必要工数が設定される", func(t *testing.T) {
		t.Parallel()
		world, player, _, weaponEntity := setupShootingWorld(t)

		fire := world.Components.Fire.Get(weaponEntity)
		fire.Magazine = 0

		comp := NewReloadActivity(player, world)

		assert.Equal(t, fire.ReloadEffort, comp.Progress.Max)
	})
}

func TestReloadBehavior_DoTurn(t *testing.T) {
	t.Parallel()

	t.Run("工数蓄積で装填が完了する", func(t *testing.T) {
		t.Parallel()
		world, player, _, weaponEntity := setupShootingWorld(t)

		fire := world.Components.Fire.Get(weaponEntity)
		fire.Magazine = 0

		ra := &ReloadBehavior{}
		comp := NewReloadActivity(player, world)

		err := ra.Start(comp, player, world)
		require.NoError(t, err)

		// DoTurnを繰り返してリロード完了させる
		for range comp.Progress.Max + 1 {
			if comp.State == gc.ActivityStateCompleted {
				break
			}
			err = ra.DoTurn(comp, player, world)
			require.NoError(t, err)
		}

		assert.Equal(t, gc.ActivityStateCompleted, comp.State)
		assert.Positive(t, fire.Magazine)
	})

	t.Run("弾薬が不足していたら持っている分だけ装填する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		we, err := lifecycle.SpawnBackpackItem(world, "handgun", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		fire := world.Components.Fire.Get(we)
		fire.Magazine = 0

		// 弾薬を2発だけ持たせる
		_, err = lifecycle.SpawnBackpackItem(world, "9mm_fmj", 2)
		require.NoError(t, err)

		ra := &ReloadBehavior{}
		comp := NewReloadActivity(player, world)

		err = ra.Start(comp, player, world)
		require.NoError(t, err)

		for range comp.Progress.Max + 1 {
			if comp.State == gc.ActivityStateCompleted {
				break
			}
			err = ra.DoTurn(comp, player, world)
			require.NoError(t, err)
		}

		assert.Equal(t, gc.ActivityStateCompleted, comp.State)
		assert.Equal(t, 2, fire.Magazine)
		assert.Equal(t, rawschema.ItemId("9mm_fmj"), fire.LoadedAmmo)
	})

	t.Run("弓は矢を装填する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		we, err := lifecycle.SpawnBackpackItem(world, "hunter_bow", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1
		_, err = lifecycle.SpawnBackpackItem(world, "iron_arrow", 3)
		require.NoError(t, err)

		ra := &ReloadBehavior{}
		comp := NewReloadActivity(player, world)
		require.NoError(t, ra.Validate(comp, player, world))
		require.NoError(t, ra.Start(comp, player, world))
		for range comp.Progress.Max + 1 {
			if comp.State == gc.ActivityStateCompleted {
				break
			}
			require.NoError(t, ra.DoTurn(comp, player, world))
		}

		fire := world.Components.Fire.Get(we)
		assert.Equal(t, gc.ActivityStateCompleted, comp.State)
		assert.Equal(t, 1, fire.Magazine)
		assert.Equal(t, rawschema.ItemId("iron_arrow"), fire.LoadedAmmo)
	})

	t.Run("残弾と同じ種類が手元にあればそれで補充する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		we, err := lifecycle.SpawnBackpackItem(world, "handgun", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		fire := world.Components.Fire.Get(we)
		fire.Magazine = 3
		fire.LoadedAmmo = "9mm_hp"
		_, err = lifecycle.SpawnBackpackItem(world, "9mm_ap", 10)
		require.NoError(t, err)
		_, err = lifecycle.SpawnBackpackItem(world, "9mm_hp", 10)
		require.NoError(t, err)

		ra := &ReloadBehavior{}
		comp := NewReloadActivity(player, world)
		require.NoError(t, ra.Start(comp, player, world))
		for range comp.Progress.Max + 1 {
			if comp.State == gc.ActivityStateCompleted {
				break
			}
			require.NoError(t, ra.DoTurn(comp, player, world))
		}

		assert.Equal(t, gc.ActivityStateCompleted, comp.State)
		assert.Equal(t, 6, fire.Magazine)
		assert.Equal(t, rawschema.ItemId("9mm_hp"), fire.LoadedAmmo)
		assert.Equal(t, -5, fire.LoadedAccuracyBonus)
		assert.Equal(t, 3, fire.LoadedDamageBonus)
		ap, found := query.FindAmmoInInventory(world, player, "9mm", "9mm_ap")
		require.True(t, found)
		assert.Equal(t, 10, query.GetEntityCount(world, ap))
		hp, found := query.FindAmmoInInventory(world, player, "9mm", "9mm_hp")
		require.True(t, found)
		assert.Equal(t, 7, query.GetEntityCount(world, hp))
	})

	t.Run("別の弾種が複数あれば一番多い弾種に入れ替える", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		we, err := lifecycle.SpawnBackpackItem(world, "handgun", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		fire := world.Components.Fire.Get(we)
		fire.Magazine = 3
		fire.LoadedAmmo = "9mm_hp"
		_, err = lifecycle.SpawnBackpackItem(world, "9mm_ap", 2)
		require.NoError(t, err)
		_, err = lifecycle.SpawnBackpackItem(world, "9mm_fmj", 15)
		require.NoError(t, err)

		ra := &ReloadBehavior{}
		comp := NewReloadActivity(player, world)
		require.NoError(t, ra.Validate(comp, player, world))
		require.NoError(t, ra.Start(comp, player, world))
		for range comp.Progress.Max + 1 {
			if comp.State == gc.ActivityStateCompleted {
				break
			}
			require.NoError(t, ra.DoTurn(comp, player, world))
		}

		assert.Equal(t, gc.ActivityStateCompleted, comp.State)
		assert.Equal(t, 6, fire.Magazine)
		assert.Equal(t, rawschema.ItemId("9mm_fmj"), fire.LoadedAmmo)
	})

	t.Run("残弾が無ければ前の弾種より多い弾種を装填する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		we, err := lifecycle.SpawnBackpackItem(world, "handgun", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		fire := world.Components.Fire.Get(we)
		fire.Magazine = 0
		fire.LoadedAmmo = "9mm_hp"
		_, err = lifecycle.SpawnBackpackItem(world, "9mm_hp", 1)
		require.NoError(t, err)
		_, err = lifecycle.SpawnBackpackItem(world, "9mm_ap", 30)
		require.NoError(t, err)

		ra := &ReloadBehavior{}
		comp := NewReloadActivity(player, world)
		require.NoError(t, ra.Start(comp, player, world))
		for range comp.Progress.Max + 1 {
			if comp.State == gc.ActivityStateCompleted {
				break
			}
			require.NoError(t, ra.DoTurn(comp, player, world))
		}

		assert.Equal(t, gc.ActivityStateCompleted, comp.State)
		assert.Equal(t, 6, fire.Magazine)
		assert.Equal(t, rawschema.ItemId("9mm_ap"), fire.LoadedAmmo)
	})

	t.Run("残弾が無ければ前の弾種と違っても何も戻さない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		we, err := lifecycle.SpawnBackpackItem(world, "handgun", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		fire := world.Components.Fire.Get(we)
		fire.Magazine = 0
		fire.LoadedAmmo = "9mm_hp"
		_, err = lifecycle.SpawnBackpackItem(world, "9mm_ap", 10)
		require.NoError(t, err)

		ra := &ReloadBehavior{}
		comp := NewReloadActivity(player, world)
		require.NoError(t, ra.Start(comp, player, world))
		for range comp.Progress.Max + 1 {
			if comp.State == gc.ActivityStateCompleted {
				break
			}
			require.NoError(t, ra.DoTurn(comp, player, world))
		}

		assert.Equal(t, gc.ActivityStateCompleted, comp.State)
		assert.Equal(t, 6, fire.Magazine)
		assert.Equal(t, rawschema.ItemId("9mm_ap"), fire.LoadedAmmo)
		var ids []string
		q := ecs.NewFilter3[gc.LocationInBackpack, gc.Ammo, gc.ItemSource](world.ECS).Query()
		for q.Next() {
			ids = append(ids, string(world.Components.ItemSource.Get(q.Entity()).ID))
		}
		assert.Equal(t, []string{"9mm_ap", "9mm_ap", "9mm_ap", "9mm_ap"}, ids, "9mm_hp はバックパックに戻らない")
	})

	t.Run("装填の途中で入れ替えられるだけの弾薬が無くなれば取り消す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		we, err := lifecycle.SpawnBackpackItem(world, "handgun", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		fire := world.Components.Fire.Get(we)
		fire.Magazine = 3
		fire.LoadedAmmo = "9mm_hp"
		ap, err := lifecycle.SpawnBackpackItem(world, "9mm_ap", 10)
		require.NoError(t, err)

		ra := &ReloadBehavior{}
		comp := NewReloadActivity(player, world)
		require.NoError(t, ra.Validate(comp, player, world))
		require.NoError(t, ra.Start(comp, player, world))
		require.NoError(t, lifecycle.ChangeItemCount(world, ap, -8))
		for range comp.Progress.Max + 1 {
			if comp.State != gc.ActivityStateRunning {
				break
			}
			require.NoError(t, ra.DoTurn(comp, player, world))
		}

		assert.Equal(t, gc.ActivityStateCanceled, comp.State)
		assert.Equal(t, i18n.Msgid("not enough ammo to swap"), comp.CancelReason)
		assert.Equal(t, 3, fire.Magazine)
		assert.Equal(t, rawschema.ItemId("9mm_hp"), fire.LoadedAmmo)
	})

	t.Run("残弾と別の種類しか無ければ残弾を戻して入れ替える", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		we, err := lifecycle.SpawnBackpackItem(world, "handgun", 1)
		require.NoError(t, err)
		lifecycle.MoveToEquip(world, we, player, gc.SlotHand1)
		query.GetHandSelection(world).Slot = gc.SlotHand1

		fire := world.Components.Fire.Get(we)
		fire.Magazine = 3
		fire.LoadedAmmo = "9mm_hp"
		_, err = lifecycle.SpawnBackpackItem(world, "9mm_ap", 10)
		require.NoError(t, err)

		ra := &ReloadBehavior{}
		comp := NewReloadActivity(player, world)
		require.NoError(t, ra.Start(comp, player, world))
		for range comp.Progress.Max + 1 {
			if comp.State == gc.ActivityStateCompleted {
				break
			}
			require.NoError(t, ra.DoTurn(comp, player, world))
		}

		assert.Equal(t, gc.ActivityStateCompleted, comp.State)
		assert.Equal(t, 6, fire.Magazine)
		assert.Equal(t, rawschema.ItemId("9mm_ap"), fire.LoadedAmmo)
		assert.Equal(t, 5, fire.LoadedAccuracyBonus)
		assert.Equal(t, -2, fire.LoadedDamageBonus)
		ap, found := query.FindAmmoInInventory(world, player, "9mm", "9mm_ap")
		require.True(t, found)
		assert.Equal(t, 4, query.GetEntityCount(world, ap))
		hp, found := query.FindAmmoInInventory(world, player, "9mm", "9mm_hp")
		require.True(t, found)
		assert.Equal(t, rawschema.ItemId("9mm_hp"), world.Components.ItemSource.Get(hp).ID)
		assert.Equal(t, 3, query.GetEntityCount(world, hp), "戻した残弾はバックパックに入る")
	})
}

// TestReloadBehavior_進捗はアクティビティごとに独立する は、装填工数の累積を
// Behavior インスタンスのフィールドではなく gc.Activity 側に持たせる規律を固定する。
// 進捗をインスタンスに置くと、1つのインスタンスへ複数アクティビティを通したとき
// 互いの累積を書き換えてしまう。同時装填の破綻に相当する。
func TestReloadBehavior_進捗はアクティビティごとに独立する(t *testing.T) {
	t.Parallel()
	world, player, _, weaponEntity := setupShootingWorld(t)

	fire := world.Components.Fire.Get(weaponEntity)
	fire.Magazine = 0
	fire.ReloadEffort = 1_000_000 // 1ターンでは完了しない十分な工数にする

	// Behavior を1つ取得する
	b, err := GetBehavior(gc.BehaviorReload)
	require.NoError(t, err)
	ra, ok := b.(*ReloadBehavior)
	require.Truef(t, ok, "GetBehavior(BehaviorReload) は *ReloadBehavior を返すべきだが %T だった", b)

	// 同一インスタンスに通す2つの独立したアクティビティを用意する
	comp1 := NewReloadActivity(player, world)
	require.NoError(t, ra.Start(comp1, player, world))

	comp2 := NewReloadActivity(player, world)
	require.NoError(t, ra.Start(comp2, player, world))

	// 1ターンあたりの工数。同一アクター・同一武器なので両アクティビティで等しい
	expected := ra.calcEffortPerTurn(player, fire, world)
	require.Positive(t, expected)

	// comp1 を1ターン進める。自分の1ターン分だけ累積し、comp2 へ漏れてはいけない
	require.NoError(t, ra.DoTurn(comp1, player, world))
	assert.Equal(t, expected, comp1.Progress.Current)
	assert.Zero(t, comp2.Progress.Current, "comp1 の進行が comp2 に漏れてはいけない")

	// comp2 を1ターン進める。comp1 の累積を引き継がず、自分の1ターン分だけになるべき。
	// 進捗をインスタンスに置くと comp2 は expected の2倍になり、comp1 も書き換わる
	require.NoError(t, ra.DoTurn(comp2, player, world))
	assert.Equal(t, expected, comp2.Progress.Current, "comp2 は自分の1ターン分だけを累積すべき")
	assert.Equal(t, expected, comp1.Progress.Current, "comp2 の進行が comp1 の進捗を書き換えてはいけない")
}

func TestReloadBehavior_CalcEffortPerTurn(t *testing.T) {
	t.Parallel()

	t.Run("基本工数にDEXが加算される", func(t *testing.T) {
		t.Parallel()
		world, player, _, _ := setupShootingWorld(t)

		fire, _, _, err := getEquippedFire(player, world)
		require.NoError(t, err)

		ra := &ReloadBehavior{}
		effort := ra.calcEffortPerTurn(player, fire, world)

		// BaseReloadEffort + DEX + weaponSkill
		assert.Greater(t, effort, BaseReloadEffort)
	})

	t.Run("Abilitiesなしなら基本工数のみ", func(t *testing.T) {
		t.Parallel()
		world, player, _, _ := setupShootingWorld(t)

		fire, _, _, err := getEquippedFire(player, world)
		require.NoError(t, err)

		// Abilitiesを削除
		world.Components.Abilities.Remove(player)

		ra := &ReloadBehavior{}
		effort := ra.calcEffortPerTurn(player, fire, world)
		assert.Equal(t, BaseReloadEffort, effort)
	})
}

func TestExecute_Reload(t *testing.T) {
	t.Parallel()

	t.Run("正常にリロードアクティビティが設定される", func(t *testing.T) {
		t.Parallel()
		world, player, _, weaponEntity := setupShootingWorld(t)

		fire := world.Components.Fire.Get(weaponEntity)
		fire.Magazine = 0

		_, err := Execute(NewReloadActivity(player, world), player, world)
		require.NoError(t, err)

		assert.True(t, world.Components.Activity.Has(player))
		activity := world.Components.Activity.Get(player)
		assert.Equal(t, gc.BehaviorReload, activity.BehaviorName)
	})

	t.Run("マガジン満タンではアクティビティが設定されない", func(t *testing.T) {
		t.Parallel()
		world, player, _, _ := setupShootingWorld(t)

		_, err := Execute(NewReloadActivity(player, world), player, world)
		require.NoError(t, err)

		assert.False(t, world.Components.Activity.Has(player))
	})
}

func TestReloadBehavior_Validate_敵が隣接していると開始できない(t *testing.T) {
	t.Parallel()
	world, player, _, weaponEntity := setupShootingWorld(t)

	fire := world.Components.Fire.Get(weaponEntity)
	fire.Magazine = 0

	// プレイヤー{10,10}の隣接タイルに敵を置く
	_, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "fireball")
	require.NoError(t, err)

	ra := &ReloadBehavior{}
	comp := NewActivity(gc.BehaviorReload, 0)
	err = ra.Validate(comp, player, world)
	var ve *UserError
	assert.ErrorAs(t, err, &ve, "敵が隣接していると装填を始められない")
}

func TestReloadBehavior_DoTurn_敵が接近すると中断する(t *testing.T) {
	t.Parallel()
	world, player, _, weaponEntity := setupShootingWorld(t)

	fire := world.Components.Fire.Get(weaponEntity)
	fire.Magazine = 0

	ra := &ReloadBehavior{}
	// 1ターンで完了しない大きな工数にして、途中で敵が接近する状況を作る
	comp := NewActivity(gc.BehaviorReload, 1000)
	require.NoError(t, ra.Validate(comp, player, world))
	require.NoError(t, ra.Start(comp, player, world))
	require.NoError(t, ra.DoTurn(comp, player, world))
	require.Equal(t, gc.ActivityStateRunning, comp.State, "敵がいなければ装填を続ける")

	// 装填の途中で敵が隣接タイルまで近づいてきた
	_, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 10, Y: 11}, "fireball")
	require.NoError(t, err)

	require.NoError(t, ra.DoTurn(comp, player, world))
	assert.Equal(t, gc.ActivityStateCanceled, comp.State)
	assert.Equal(t, i18n.Msgid("reload interrupted because enemies are nearby"), comp.CancelReason)
}

func TestReloadBehavior_Canceled_中断メッセージがログに出る(t *testing.T) {
	t.Parallel()
	world, player, _, _ := setupShootingWorld(t)

	ra := &ReloadBehavior{}
	comp := NewActivity(gc.BehaviorReload, 100)
	comp.CancelReason = "reload interrupted because enemies are nearby"

	require.NoError(t, ra.Canceled(comp, player, world))

	store := query.GetGameLog(world)
	recent := store.GetRecent(1)
	require.Len(t, recent, 1)
	assert.Contains(t, recent[0], "interrupted reloading")
}
