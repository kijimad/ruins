package states

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecuteMoveAction(t *testing.T) {
	t.Parallel()

	t.Run("正常な移動", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})
		world.Components.TurnBased.Add(player, &gc.TurnBased{})

		// 移動を実行
		require.NoError(t, activity.ExecuteMoveAction(world, gc.DirectionUp))

		// 検証
		result := activity.GetLastResult(player, world)
		require.NotNil(t, result)
		assert.Equal(t, gc.BehaviorMove, result.BehaviorName)
		assert.True(t, result.Success)
		gridAfter := world.Components.GridElement.Get(player)
		assert.Equal(t, 10, int(gridAfter.X))
		assert.Equal(t, 9, int(gridAfter.Y))
	})

	t.Run("プレイヤーが存在しない場合", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// プレイヤーなしで移動を試みる（エラーが返ることを確認）
		assert.Error(t, activity.ExecuteMoveAction(world, gc.DirectionUp))
	})

	t.Run("GridElementがない場合はエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// GridElementなしのプレイヤーを作成
		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})

		assert.Error(t, activity.ExecuteMoveAction(world, gc.DirectionUp))
	})

	t.Run("8方向の移動", func(t *testing.T) {
		t.Parallel()

		directions := []struct {
			name      string
			direction gc.Direction
			expectedX int
			expectedY int
		}{
			{"北", gc.DirectionUp, 10, 9},
			{"南", gc.DirectionDown, 10, 11},
			{"東", gc.DirectionRight, 11, 10},
			{"西", gc.DirectionLeft, 9, 10},
			{"北東", gc.DirectionUpRight, 11, 9},
			{"北西", gc.DirectionUpLeft, 9, 9},
			{"南東", gc.DirectionDownRight, 11, 11},
			{"南西", gc.DirectionDownLeft, 9, 11},
		}

		for _, tt := range directions {
			t.Run(tt.name, func(t *testing.T) {
				t.Parallel()
				world := testutil.InitTestWorld(t)

				player := world.ECS.NewEntity()
				world.Components.Player.Add(player, &gc.Player{})
				world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})
				world.Components.TurnBased.Add(player, &gc.TurnBased{})

				require.NoError(t, activity.ExecuteMoveAction(world, tt.direction))

				gridAfter := world.Components.GridElement.Get(player)
				assert.Equal(t, tt.expectedX, int(gridAfter.X), "X座標が正しく移動するべき")
				assert.Equal(t, tt.expectedY, int(gridAfter.Y), "Y座標が正しく移動するべき")
			})
		}
	})

	t.Run("APがマイナスになっても移動は実行される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// プレイヤーを作成（AP.Current >= 0 なら行動可能）
		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})
		world.Components.TurnBased.Add(player, &gc.TurnBased{
			AP: gc.IntPool{Current: 50, Max: 50},
		})

		// 移動を実行（APがマイナスになる）
		err := activity.ExecuteMoveAction(world, gc.DirectionUp)
		require.NoError(t, err)

		// プレイヤーは移動している
		gridAfter := world.Components.GridElement.Get(player)
		assert.Equal(t, 10, int(gridAfter.X))
		assert.Equal(t, 9, int(gridAfter.Y))

		// APはマイナスになる
		turnBased := world.Components.TurnBased.Get(player)
		assert.Negative(t, turnBased.AP.Current, "移動コストでAPがマイナスになる")
	})
}

func TestExecuteWaitAction(t *testing.T) {
	t.Parallel()

	t.Run("待機アクションの実行", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.TurnBased.Add(player, &gc.TurnBased{})

		// 待機を実行
		require.NoError(t, activity.ExecuteWaitAction(world))

		// 検証
		result := activity.GetLastResult(player, world)
		require.NotNil(t, result)
		assert.Equal(t, gc.BehaviorWait, result.BehaviorName)
		assert.True(t, result.Success)
	})

	t.Run("プレイヤーが存在しない場合", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// プレイヤーなしで待機を試みる（エラーが返ることを確認）
		assert.Error(t, activity.ExecuteWaitAction(world))
	})
}

func TestExecuteMoveActionWithEnemy(t *testing.T) {
	t.Parallel()

	t.Run("敵がいる位置への移動は攻撃になる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		world.Resources.Config.RNG = rand.New(rand.NewPCG(42, 0))

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 10, Y: 9}, "fireball")
		require.NoError(t, err)
		enemyHP := world.Components.HP.Get(enemy)
		initialEnemyHP := enemyHP.Current

		// 移動（攻撃）を実行
		err = activity.ExecuteMoveAction(world, gc.DirectionUp)
		require.NoError(t, err)

		// 検証: Attackが実行される
		result := activity.GetLastResult(player, world)
		require.NotNil(t, result)
		assert.Equal(t, gc.BehaviorMelee, result.BehaviorName)
		assert.True(t, result.Success)
		gridAfter := world.Components.GridElement.Get(player)
		assert.Equal(t, 10, int(gridAfter.X))
		assert.Equal(t, 10, int(gridAfter.Y))
		assert.Less(t, enemyHP.Current, initialEnemyHP)
	})

	t.Run("冷えた状態でも攻撃が成立しAPを消費する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		world.Resources.Config.RNG = rand.New(rand.NewPCG(42, 0))

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		// 重度の低体温を設定
		hs := world.Components.HealthStatus.Get(player)
		hs.Parts[gc.BodyPartWholeBody].SetCondition(gc.HealthCondition{
			Type:     gc.ConditionType("hypothermia"),
			Severity: gc.SeveritySevere,
			Timer:    90,
		})

		// 上方向に攻撃対象を置く。ハンドルは使わないので捨てる
		_, err = lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 10, Y: 9}, "fireball")
		require.NoError(t, err)
		turnBased := world.Components.TurnBased.Get(player)
		initialAP := turnBased.AP.Current

		// 攻撃を実行
		err = activity.ExecuteMoveAction(world, gc.DirectionUp)
		require.NoError(t, err)

		// 検証: 冷えていても近接攻撃が成立し AP を消費する。命中は身体機能で下がるので当否は問わない
		result := activity.GetLastResult(player, world)
		require.NotNil(t, result)
		assert.Equal(t, gc.BehaviorMelee, result.BehaviorName)
		assert.True(t, result.Success)
		assert.Less(t, turnBased.AP.Current, initialAP)
	})
}

func TestDeadEnemyInteraction(t *testing.T) {
	t.Parallel()

	t.Run("死亡した敵への移動は攻撃にならない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		world.Resources.Config.RNG = rand.New(rand.NewPCG(42, 0))

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 10, Y: 9}, "fireball")
		require.NoError(t, err)
		world.Components.Dead.Add(enemy, &gc.Dead{})

		// 移動を実行
		err = activity.ExecuteMoveAction(world, gc.DirectionUp)
		require.NoError(t, err)

		// 検証
		result := activity.GetLastResult(player, world)
		require.NotNil(t, result)
		assert.Equal(t, gc.BehaviorMove, result.BehaviorName)
		assert.True(t, result.Success)
	})

	t.Run("敵を倒した後の再移動はMoveになる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		world.Resources.Config.RNG = rand.New(rand.NewPCG(42, 0))

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 10, Y: 9}, "fireball")
		require.NoError(t, err)
		enemyHP := world.Components.HP.Get(enemy)
		enemyHP.Current = 1

		// 1回目: 攻撃で敵を倒す
		err = activity.ExecuteMoveAction(world, gc.DirectionUp)
		require.NoError(t, err)
		assert.True(t, world.Components.Dead.Has(enemy))
		result := activity.GetLastResult(player, world)
		require.NotNil(t, result)
		assert.Equal(t, gc.BehaviorMelee, result.BehaviorName)

		// 2回目: 死亡した敵がいた場所への移動
		err = activity.ExecuteMoveAction(world, gc.DirectionUp)
		require.NoError(t, err)
		result = activity.GetLastResult(player, world)
		require.NotNil(t, result)
		assert.Equal(t, gc.BehaviorMove, result.BehaviorName)
		assert.True(t, result.Success)
	})
}

func TestGetInteractionActions_Prop(t *testing.T) {
	t.Parallel()

	t.Run("隣接の扉にだけ操作を出す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		door, err := lifecycle.SpawnDoor(world, "door", plane.Coord[consts.Tile]{X: 10, Y: 9}, gc.DoorOrientationHorizontal)
		require.NoError(t, err)
		_, err = lifecycle.SpawnProp(world, "wooden_crate", 10, 11)
		require.NoError(t, err)
		_, err = lifecycle.SpawnDecor(world, "grass", 11, 10)
		require.NoError(t, err)
		_, err = lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 9, Y: 10}, "fireball")
		require.NoError(t, err)
		_, err = lifecycle.SpawnFieldItem(world, "bread", 10, 10, 1)
		require.NoError(t, err)

		assert.Equal(t, []InteractionAction{
			{Label: "Open (up)", Target: door, Interaction: gc.InteractionDoor},
		}, GetInteractionActions(world))
	})

	t.Run("上り階段は前階へ転移するアクションを出す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})

		// 上り階段はプレイヤーと同じタイル。SameTile 発動
		stairs := world.ECS.NewEntity()
		world.Components.GridElement.Add(stairs, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})
		world.Components.Interactable.Add(stairs, &gc.Interactable{
			Interactions: []gc.InteractionKind{gc.InteractionPortalPrev},
		})

		actions := GetInteractionActions(world)
		require.Len(t, actions, 1)
		assert.Equal(t, "Warp (previous floor)", actions[0].Label)
	})

	t.Run("隣接では直上発動の拾得を出さず隣接発動の会話だけ出す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})

		// 拾得(SameTile)と会話(Adjacent)を併せ持つ実体を隣接タイルへ。発動範囲は相互作用ごとに
		// 判定するので、隣接では隣接発動の会話だけが出て、直上でしか発動しない拾得は出ない
		hybrid := world.ECS.NewEntity()
		world.Components.GridElement.Add(hybrid, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 11}})
		world.Components.LocationOnField.Add(hybrid, &gc.LocationOnField{})
		world.Components.Interactable.Add(hybrid, &gc.Interactable{
			Interactions: []gc.InteractionKind{gc.InteractionItem, gc.InteractionTalk},
		})
		world.Components.PropSource.Add(hybrid, &gc.PropSource{ID: "mystery_box"})
		world.Components.Name.Add(hybrid, &gc.Name{Name: "ふしぎな箱"})

		actions := GetInteractionActions(world)
		assert.Equal(t, []InteractionAction{
			{Label: "Talk (ふしぎな箱)", Target: hybrid, Interaction: gc.InteractionTalk},
		}, actions)
	})

	t.Run("方向キーでPropを自動攻撃しない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})
		world.Components.TurnBased.Add(player, &gc.TurnBased{})

		prop := world.ECS.NewEntity()
		world.Components.GridElement.Add(prop, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 9}})
		world.Components.Name.Add(prop, &gc.Name{Name: "木箱"})
		world.Components.Prop.Add(prop, &gc.Prop{})
		world.Components.Passage.Add(prop, &gc.Passage{})
		world.Components.Visibility.Add(prop, &gc.Visibility{})
		world.Components.HP.Add(prop, &gc.HP{Max: 30, Current: 30})
		world.Components.Interactable.Add(prop, &gc.Interactable{
			Interactions: []gc.InteractionKind{gc.InteractionMelee},
		})

		// 上に移動しようとする
		err := activity.ExecuteMoveAction(world, gc.DirectionUp)
		require.NoError(t, err)

		// 設置物に自動攻撃せず、移動もブロックされる
		grid := world.Components.GridElement.Get(player)
		assert.Equal(t, 10, int(grid.X))
		assert.Equal(t, 10, int(grid.Y))
		hp := world.Components.HP.Get(prop)
		assert.Equal(t, 30, hp.Current, "Propに自動攻撃しないのでHPは減らない")
	})
}

func TestGetSameTileManualActions(t *testing.T) {
	t.Parallel()

	t.Run("足元の手動の相互作用を出す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		_, err = lifecycle.SpawnFieldItem(world, "healing_potion", 10, 10, 1)
		require.NoError(t, err)
		portal := world.ECS.NewEntity()
		world.Components.GridElement.Add(portal, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})
		world.Components.Interactable.Add(portal, &gc.Interactable{
			Interactions: []gc.InteractionKind{gc.InteractionPortalNext},
		})

		assert.Equal(t, []InteractionAction{
			{Label: "Warp (next floor)", Target: portal, Interaction: gc.InteractionPortalNext},
		}, GetSameTileManualActions(world))
	})

	t.Run("別タイルのインタラクションは含まない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})

		portal := world.ECS.NewEntity()
		world.Components.GridElement.Add(portal, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 11, Y: 10}})
		world.Components.Interactable.Add(portal, &gc.Interactable{
			Interactions: []gc.InteractionKind{gc.InteractionPortalNext},
		})

		actions := GetSameTileManualActions(world)
		assert.Empty(t, actions)
	})

	t.Run("OnCollisionインタラクションは含まない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})

		// OnCollisionの扉（SameTileではなくAdjacentだが念のため）
		door := world.ECS.NewEntity()
		world.Components.GridElement.Add(door, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})
		world.Components.Interactable.Add(door, &gc.Interactable{
			Interactions: []gc.InteractionKind{gc.InteractionDoor},
		})
		world.Components.Door.Add(door, &gc.Door{})

		actions := GetSameTileManualActions(world)
		assert.Empty(t, actions, "OnCollisionのインタラクションは含まれない")
	})

	t.Run("プレイヤーが存在しない場合はnil", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		actions := GetSameTileManualActions(world)
		assert.Nil(t, actions)
	})
}

// TestGetInteractionActions_点け消し は、足元と隣に置いてあるスイッチを持つ物へ点け消しが出ることを確認する。
// 入れる・抜くは補充メニューが受け持つので、行動のメニューには出さない
func TestGetInteractionActions_点け消し(t *testing.T) {
	t.Parallel()

	type action struct {
		Kind   gc.InteractionKind
		Target ecs.Entity
	}
	kinds := func(actions []InteractionAction) []action {
		var got []action
		for _, a := range actions {
			if a.Interaction == gc.InteractionToggle {
				got = append(got, action{a.Interaction, a.Target})
			}
		}
		return got
	}
	setup := func(t *testing.T) w.World {
		t.Helper()
		world := testutil.InitTestWorld(t)
		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}})
		return world
	}

	t.Run("隣の炉には点けるが出て、点けると消すに替わる", func(t *testing.T) {
		t.Parallel()
		world := setup(t)
		hearth, err := lifecycle.SpawnProp(world, "brazier", 6, 5)
		require.NoError(t, err)

		actions := GetInteractionActions(world)
		assert.Equal(t, []action{{gc.InteractionToggle, hearth}}, kinds(actions))
		assert.Equal(t, query.T(world, "Switch on %s (%s)", "Brazier", query.T(world, "right")), actions[0].Label)

		world.Components.Switch.Get(hearth).On = true
		assert.Equal(t, query.T(world, "Switch off %s (%s)", "Brazier", query.T(world, "right")), GetInteractionActions(world)[0].Label)
	})

	t.Run("足元の物にも出す", func(t *testing.T) {
		t.Parallel()
		world := setup(t)
		hearth, err := lifecycle.SpawnProp(world, "hearth", 5, 5)
		require.NoError(t, err)
		assert.Equal(t, []action{{gc.InteractionToggle, hearth}}, kinds(GetInteractionActions(world)))
	})

	t.Run("2マス離れた物には出さない", func(t *testing.T) {
		t.Parallel()
		world := setup(t)
		_, err := lifecycle.SpawnProp(world, "brazier", 7, 5)
		require.NoError(t, err)
		assert.Empty(t, kinds(GetInteractionActions(world)))
	})

	t.Run("床に落ちた灯りにも出す", func(t *testing.T) {
		t.Parallel()
		world := setup(t)
		lantern, err := lifecycle.SpawnFieldItem(world, "hand_lantern", 6, 5, 1)
		require.NoError(t, err)
		assert.Equal(t, []action{{gc.InteractionToggle, lantern}}, kinds(GetInteractionActions(world)))
	})

	t.Run("同じマスに積んだ同じ物は1行にまとめ、点けた物と消えた物は分ける", func(t *testing.T) {
		t.Parallel()
		world := setup(t)
		torch, err := lifecycle.SpawnFieldItem(world, "torch", 6, 5, 3)
		require.NoError(t, err)
		assert.Len(t, kinds(GetInteractionActions(world)), 1)

		world.Components.Switch.Get(torch).On = true
		assert.Len(t, kinds(GetInteractionActions(world)), 2)
	})
}

// TestGetInteractionActions_運転している間も届く設備を使える は、運転している間も、操縦盤の隣の設備の点け消しと
// 運転をやめるが候補に出て、隣の収納を開けることを固定する。斜め隣に並べた停めたキューブのメニューは、その車体に立たないので出ない
func TestGetInteractionActions_運転している間も届く設備を使える(t *testing.T) {
	t.Parallel()
	at := func(x, y consts.Tile) plane.Coord[consts.Tile] { return plane.Coord[consts.Tile]{X: x, Y: y} }
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, at(10, 10), "ash")
	require.NoError(t, err)
	parked, err := lifecycle.SpawnCube(world, "cube", at(11, 9))
	require.NoError(t, err)
	lifecycle.TurnCube(world, parked, at(0, 1))
	driven, err := lifecycle.SpawnCube(world, "cube", at(10, 10))
	require.NoError(t, err)
	storageItem, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	storage, err := lifecycle.PlaceFacility(world, driven, storageItem, at(9, 10))
	require.NoError(t, err)
	lampItem, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	lamp, err := lifecycle.PlaceFacility(world, driven, lampItem, at(10, 11))
	require.NoError(t, err)
	lifecycle.StartDriving(world, driven)
	require.True(t, query.PlayerOnCubeControls(world, driven))

	type action struct {
		Kind   gc.InteractionKind
		Target ecs.Entity
	}
	actions := GetInteractionActions(world)
	got := make([]action, 0, len(actions))
	for _, a := range actions {
		got = append(got, action{a.Interaction, a.Target})
	}
	assert.ElementsMatch(t, []action{
		{gc.InteractionDrive, driven},
		{gc.InteractionToggle, lamp},
	}, got)

	assert.Equal(t, []InteractionAction{
		{Label: "Open Storage Chest (empty) (left)", Target: storage, Interaction: gc.InteractionStorage},
	}, nearbyPickupActions(world))
	result, err := activity.ExecuteInteraction(player, storage, gc.InteractionStorage, world)
	require.NoError(t, err)
	assert.Equal(t, []any{true, gc.BehaviorStorage}, []any{result.Success, result.ActivityName})
}

// actionKinds は InteractionAction の種別だけを取り出す
func actionKinds(actions []InteractionAction) []gc.InteractionKind {
	kinds := make([]gc.InteractionKind, 0, len(actions))
	for _, a := range actions {
		kinds = append(kinds, a.Interaction)
	}
	return kinds
}

// TestGetInteractionActions_隣接のキューブはメニューだけを出す は、隣接の space メニューにキューブ
// メニューが出て、歩き込みで発動する入れ替えは出ないことを固定する。
func TestGetInteractionActions_隣接のキューブはメニューだけを出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 6, Y: 5})
	require.NoError(t, err)

	assert.Equal(t, []gc.InteractionKind{gc.InteractionOpenCubeMenu}, actionKinds(GetInteractionActions(world)))
}

func TestGetInteractionActions_操縦盤を外した車体からもメニューを開ける(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 6, Y: 5})
	require.NoError(t, err)
	seat, ok := query.CubeControlsOf(world, cube)
	require.True(t, ok)
	require.NoError(t, lifecycle.RemoveFacility(world, seat, player))

	actions := GetInteractionActions(world)
	require.Equal(t, []InteractionAction{{Label: "Open cube menu", Target: cube, Interaction: gc.InteractionOpenCubeMenu}}, actions)
	_, err = activity.ExecuteInteraction(player, actions[0].Target, actions[0].Interaction, world)
	require.NoError(t, err)
}

func TestStartPickup(t *testing.T) {
	t.Parallel()

	t.Run("拾えるものが無ければ何もしない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		trans, err := startPickup(world)
		require.NoError(t, err)

		assert.Equal(t, es.TransNone, trans.Type)
		assert.Nil(t, activity.GetLastResult(player, world))
	})

	t.Run("足元のアイテム1つはそのまま拾う", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		item, err := lifecycle.SpawnFieldItem(world, "healing_potion", 10, 10, 1)
		require.NoError(t, err)

		trans, err := startPickup(world)
		require.NoError(t, err)

		assert.Equal(t, es.TransNone, trans.Type)
		assert.True(t, world.Components.LocationInBackpack.Has(item))
	})

	t.Run("収納は1つでも拾うメニューで選ばせる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		crate, err := lifecycle.SpawnProp(world, "wooden_crate", 9, 9)
		require.NoError(t, err)

		trans, err := startPickup(world)
		require.NoError(t, err)

		assert.Equal(t, es.TransPush, trans.Type)
		assert.Equal(t, []InteractionAction{
			{Label: "Search Wooden Crate (upper left)", Target: crate, Interaction: gc.InteractionStorage},
		}, nearbyPickupActions(world))
	})

	t.Run("複数あれば拾うメニューを開く", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		_, err = lifecycle.SpawnFieldItem(world, "healing_potion", 10, 10, 1)
		require.NoError(t, err)
		_, err = lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
		require.NoError(t, err)

		trans, err := startPickup(world)
		require.NoError(t, err)

		assert.Equal(t, es.TransPush, trans.Type)
		assert.Nil(t, activity.GetLastResult(player, world))
	})
}

func TestPickup(t *testing.T) {
	t.Parallel()

	t.Run("アイテムを拾っても残りがあれば閉じず、最後の1つで閉じる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		first, err := lifecycle.SpawnFieldItem(world, "healing_potion", 10, 10, 1)
		require.NoError(t, err)
		second, err := lifecycle.SpawnFieldItem(world, "bread", 10, 9, 1)
		require.NoError(t, err)

		rows := nearbyPickupActions(world)
		require.Len(t, rows, 2)
		trans, err := pickup(world, rows[0])
		require.NoError(t, err)
		assert.Equal(t, es.TransNone, trans.Type)

		rows = nearbyPickupActions(world)
		require.Len(t, rows, 1)
		trans, err = pickup(world, rows[0])
		require.NoError(t, err)
		assert.Equal(t, es.TransPop, trans.Type)

		assert.True(t, world.Components.LocationInBackpack.Has(first))
		assert.True(t, world.Components.LocationInBackpack.Has(second))
	})

	t.Run("探し終えた収納は選ぶとメニューを閉じ、収納を開く要求を出す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
		require.NoError(t, err)
		world.Components.Searched.Add(crate, &gc.Searched{})

		rows := nearbyPickupActions(world)
		require.Len(t, rows, 1)
		trans, err := pickup(world, rows[0])
		require.NoError(t, err)

		assert.Equal(t, es.TransPop, trans.Type)
		req := lifecycle.ConsumeStateChange(world)
		require.NotNil(t, req)
		assert.Equal(t, gc.OpenStorage{StorageEntity: crate}, req.Payload)
	})

	t.Run("まだ探していない収納は選ぶとメニューを閉じて探し始める", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)
		_, err = lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
		require.NoError(t, err)

		rows := nearbyPickupActions(world)
		require.Len(t, rows, 1)
		assert.Equal(t, "Search Wooden Crate (up)", rows[0].Label)
		trans, err := pickup(world, rows[0])
		require.NoError(t, err)

		assert.Equal(t, es.TransPop, trans.Type)
		assert.Equal(t, gc.BehaviorSearch, query.GetActivity(world, player).BehaviorName)
	})
}

func TestStorageLabel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		searched bool
		item     bool
		want     string
	}{
		{"まだ探していない収納は探す", false, true, "Search Wooden Crate (up)"},
		{"探し終えた空の収納は空と添える", true, false, "Open Wooden Crate (empty) (up)"},
		{"探し終えた中身のある収納は開く", true, true, "Open Wooden Crate (up)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
			require.NoError(t, err)
			if tt.searched {
				world.Components.Searched.Add(crate, &gc.Searched{})
			}
			if tt.item {
				_, err := lifecycle.SpawnStorageItem(world, "bread", 1, crate)
				require.NoError(t, err)
			}
			assert.Equal(t, tt.want, storageLabel(world, crate, "up"))
		})
	}
}

func TestStartPickup_周囲8タイルのアイテム1つはそのまま拾う(t *testing.T) {
	t.Parallel()
	for _, d := range []plane.Coord[consts.Tile]{
		{X: -1, Y: -1}, {X: 0, Y: -1}, {X: 1, Y: -1},
		{X: -1, Y: 0}, {X: 1, Y: 0},
		{X: -1, Y: 1}, {X: 0, Y: 1}, {X: 1, Y: 1},
	} {
		t.Run(fmt.Sprintf("dx=%d,dy=%d", d.X, d.Y), func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
			require.NoError(t, err)
			item, err := lifecycle.SpawnFieldItem(world, "healing_potion", 10+d.X, 10+d.Y, 1)
			require.NoError(t, err)

			trans, err := startPickup(world)
			require.NoError(t, err)

			assert.Equal(t, es.TransNone, trans.Type)
			assert.True(t, world.Components.LocationInBackpack.Has(item))
		})
	}
}

func TestNearbyPickupActions(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
	require.NoError(t, err)
	_, err = lifecycle.SpawnFieldItem(world, "bread", 10, 10, 3)
	require.NoError(t, err)
	east, err := lifecycle.SpawnFieldItem(world, "healing_potion", 11, 10, 1)
	require.NoError(t, err)
	southEast, err := lifecycle.SpawnFieldItem(world, "healing_potion", 11, 11, 1)
	require.NoError(t, err)
	_, err = lifecycle.SpawnFieldItem(world, "healing_potion", 12, 10, 1)
	require.NoError(t, err)

	type row struct {
		Label       string
		Interaction gc.InteractionKind
	}
	actions := nearbyPickupActions(world)
	rows := make([]row, len(actions))
	for i, a := range actions {
		rows[i] = row{Label: a.Label, Interaction: a.Interaction}
	}

	assert.Equal(t, []row{
		{Label: "Search Wooden Crate (up)", Interaction: gc.InteractionStorage},
		{Label: "Pick up 3 Bread (here)", Interaction: gc.InteractionItem},
		{Label: "Pick up Healing Potion (right)", Interaction: gc.InteractionItem},
		{Label: "Pick up Healing Potion (lower right)", Interaction: gc.InteractionItem},
	}, rows)
	assert.Equal(t, crate, actions[0].Target)
	assert.Equal(t, east, actions[2].Target)
	assert.Equal(t, southEast, actions[3].Target)
}

func TestNearbyPickupActions_乗った箱の収納を足元として出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 10, 10)
	require.NoError(t, err)

	actions := nearbyPickupActions(world)

	require.Len(t, actions, 1)
	assert.Equal(t, "Search Wooden Crate (here)", actions[0].Label)
	assert.Equal(t, crate, actions[0].Target)
}

func TestHandleStateChangeRequest_収納は拾うメニューの上に開く(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 3, 3)
	require.NoError(t, err)
	st := &DungeonState{}

	require.NoError(t, lifecycle.RequestStateChange(world, gc.OpenStorageEvent(crate)))
	trans, err := st.handleStateChangeRequest(world)
	require.NoError(t, err)
	require.Len(t, trans.NewStateFuncs, 2)
	pickup, err := trans.NewStateFuncs[0]()
	require.NoError(t, err)
	assert.IsType(t, &PickupMenuState{}, pickup)
	storage, err := trans.NewStateFuncs[1]()
	require.NoError(t, err)
	assert.IsType(t, &StorageMenuState{}, storage)
}

func TestPickup_敵が近くて探せない収納を選ぶと一覧に残る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnProp(world, "wooden_crate", 10, 9)
	require.NoError(t, err)
	_, err = lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "fireball")
	require.NoError(t, err)

	rows := nearbyPickupActions(world)
	require.Len(t, rows, 1)
	trans, err := pickup(world, rows[0])
	require.NoError(t, err)

	assert.Equal(t, es.TransNone, trans.Type)
	assert.Nil(t, query.GetActivity(world, player))
}

// TestGetInteractionActions_種類ごとの行 は、足元と隣に種類の違う相互作用を並べ、メニューに出る行を固定する。
// 拾得・収納・近接攻撃はメニューに出さない
func TestGetInteractionActions_種類ごとの行(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	warpNext, err := lifecycle.SpawnProp(world, "warp_next", 10, 10)
	require.NoError(t, err)
	warpPrev, err := lifecycle.SpawnProp(world, "warp_prev", 10, 10)
	require.NoError(t, err)
	entrance, err := lifecycle.SpawnDungeonEntrance(world, "dungeon_entrance", 10, 10, "森")
	require.NoError(t, err)
	_, err = lifecycle.SpawnFieldItem(world, "bread", 10, 10, 1)
	require.NoError(t, err)
	closed, err := lifecycle.SpawnDoor(world, "door", plane.Coord[consts.Tile]{X: 10, Y: 9}, gc.DoorOrientationHorizontal)
	require.NoError(t, err)
	opened, err := lifecycle.SpawnDoor(world, "door", plane.Coord[consts.Tile]{X: 10, Y: 11}, gc.DoorOrientationHorizontal)
	require.NoError(t, err)
	require.NoError(t, lifecycle.OpenDoor(world, opened))
	npc, err := lifecycle.SpawnNeutralNPC(world, plane.Coord[consts.Tile]{X: 9, Y: 10}, "merchant")
	require.NoError(t, err)
	_, err = lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "fireball")
	require.NoError(t, err)
	_, err = lifecycle.SpawnProp(world, "wooden_crate", 11, 11)
	require.NoError(t, err)

	assert.ElementsMatch(t, []InteractionAction{
		{Label: "Warp (next floor)", Target: warpNext, Interaction: gc.InteractionPortalNext},
		{Label: "Warp (previous floor)", Target: warpPrev, Interaction: gc.InteractionPortalPrev},
		{Label: "Enter ruins", Target: entrance, Interaction: gc.InteractionDungeonEnter},
		{Label: "Open (up)", Target: closed, Interaction: gc.InteractionDoor},
		{Label: "Close (down)", Target: opened, Interaction: gc.InteractionDoor},
		{Label: fmt.Sprintf("Talk (%s)", query.GetEntityName(npc, world)), Target: npc, Interaction: gc.InteractionTalk},
	}, GetInteractionActions(world))
	assert.ElementsMatch(t, []InteractionAction{
		{Label: "Warp (next floor)", Target: warpNext, Interaction: gc.InteractionPortalNext},
		{Label: "Warp (previous floor)", Target: warpPrev, Interaction: gc.InteractionPortalPrev},
		{Label: "Enter ruins", Target: entrance, Interaction: gc.InteractionDungeonEnter},
	}, GetSameTileManualActions(world))
}
