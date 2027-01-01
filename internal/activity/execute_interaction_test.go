package activity

import (
	"math/rand/v2"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestExecuteInteraction_DungeonEnter_進入先の遺跡名を要求に載せる は、遺跡入口の相互作用が
// 入口プロップの DungeonEntrance から進入先の遺跡名を読み、WarpDungeonEnter 要求へ載せることを確認する。
// 入口ごとに進入先が違うため、名前を要求に載せて運ぶ。
func TestExecuteInteraction_DungeonEnter_進入先の遺跡名を要求に載せる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	actor := world.ECS.NewEntity()
	entrance, err := lifecycle.SpawnDungeonEntrance(world, "dungeon_entrance", 5, 5, "森")
	require.NoError(t, err)

	_, err = ExecuteInteraction(actor, entrance, gc.InteractionDungeonEnter, world)
	require.NoError(t, err)

	req := lifecycle.ConsumeStateChange(world)
	require.NotNil(t, req, "状態変更要求が積まれる")
	payload, ok := req.Payload.(gc.WarpDungeonEnter)
	require.True(t, ok, "WarpDungeonEnter が要求される")
	assert.Equal(t, "森", payload.DefinitionName, "進入先の遺跡名が要求に載る")
}

// TestExecuteInteraction_DungeonEnter_進入先定義が無ければエラー は、遺跡入口の相互作用が
// DungeonEntrance コンポーネントを持たない対象では進入先が分からずエラーになることを確認する。
func TestExecuteInteraction_DungeonEnter_進入先定義が無ければエラー(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	actor := world.ECS.NewEntity()
	// DungeonEntrance を持たないので進入先が分からない
	entrance := world.ECS.NewEntity()

	_, err := ExecuteInteraction(actor, entrance, gc.InteractionDungeonEnter, world)

	require.ErrorIs(t, err, errNoDungeonDestination)
}

// TestExecuteInteraction_UnknownKind は未知の種類が無効なConfigとして弾かれることを確認。
// 平坦化により未知の種類はゼロ値（無効）のConfigを返すため、発動前の検証で拒否される
func TestExecuteInteraction_UnknownKind(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	player := world.ECS.NewEntity()
	triggerEntity := world.ECS.NewEntity()
	unknown := gc.InteractionKind("UNKNOWN")
	world.Components.Interactable.Add(triggerEntity, &gc.Interactable{
		Interactions: []gc.InteractionKind{unknown},
	})

	_, err := ExecuteInteraction(player, triggerEntity, unknown, world)
	require.ErrorIs(t, err, gc.ErrInvalidEnumType)
}

// TestExecuteInteraction_Door は扉相互作用の動作を確認
func TestExecuteInteraction_Door(t *testing.T) {
	t.Parallel()

	t.Run("閉じた扉を開く", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		doorEntity, err := lifecycle.SpawnDoor(world, "door", plane.Coord[consts.Tile]{X: 11, Y: 10}, gc.DoorOrientationHorizontal)
		require.NoError(t, err)

		// ExecuteInteractionを実行
		result, err := ExecuteInteraction(player, doorEntity, gc.InteractionDoor, world)

		require.NoError(t, err)
		require.NotNil(t, result)
		assert.True(t, result.Success, "扉相互作用が成功するべき")

		// 扉が開いていることを確認
		doorComp := world.Components.Door.Get(doorEntity)
		assert.True(t, doorComp.IsOpen, "扉が開いているべき")
	})

	t.Run("開いた扉を閉じる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		doorEntity, err := lifecycle.SpawnDoor(world, "door", plane.Coord[consts.Tile]{X: 11, Y: 10}, gc.DoorOrientationHorizontal)
		require.NoError(t, err)
		world.Components.Door.Get(doorEntity).IsOpen = true

		// ExecuteInteractionを実行
		result, err := ExecuteInteraction(player, doorEntity, gc.InteractionDoor, world)

		require.NoError(t, err)
		require.NotNil(t, result)
		assert.True(t, result.Success, "扉相互作用が成功するべき")

		// 扉が閉じていることを確認
		doorComp := world.Components.Door.Get(doorEntity)
		assert.False(t, doorComp.IsOpen, "扉が閉じているべき")
	})
}

// TestExecuteInteraction_Talk は会話相互作用の動作を確認
func TestExecuteInteraction_Talk(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)

	// 商人は Dialog と FactionNeutral を持つ
	npcEntity, err := lifecycle.SpawnNeutralNPC(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "merchant")
	require.NoError(t, err)

	// ExecuteInteractionを実行
	result, err := ExecuteInteraction(player, npcEntity, gc.InteractionTalk, world)

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.Success, "会話相互作用が成功するべき")
}

// TestExecuteInteraction_Item はアイテム相互作用の動作を確認
func TestExecuteInteraction_Item(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	// SpawnPlayer は初期装備とバックパックを備えるため、インベントリを持たない状態を作るには
	// 素のエンティティを使う
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})

	// アイテムを作成
	itemEntity := world.ECS.NewEntity()
	world.Components.GridElement.Add(itemEntity, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})
	world.Components.Interactable.Add(itemEntity, &gc.Interactable{
		Interactions: []gc.InteractionKind{gc.InteractionItem},
	})
	world.Components.Name.Add(itemEntity, &gc.Name{Name: "テストアイテム"})
	world.Components.Consumable.Add(itemEntity, &gc.Consumable{})

	result, err := ExecuteInteraction(player, itemEntity, gc.InteractionItem, world)

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.False(t, result.Success)
}

// TestExecuteInteraction_Melee は近接攻撃相互作用の動作を確認
func TestExecuteInteraction_Melee(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	// プレイヤーを作成（攻撃手段なし）
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})

	enemyEntity, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 11, Y: 10}, "fireball")
	require.NoError(t, err)

	// 攻撃能力を欠くのは不変条件違反なのでシステムエラーとして伝播する
	_, err = ExecuteInteraction(player, enemyEntity, gc.InteractionMelee, world)

	require.Error(t, err)
}

// TestExecuteInteraction_Melee_BareHands は武器がない場合の素手攻撃を確認
func TestExecuteInteraction_Melee_BareHands(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	world.Resources.Config.RNG = rand.New(rand.NewPCG(42, 0))

	// プレイヤーを作成（武器なし、素手で攻撃）
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	world.Components.TurnBased.Add(player, &gc.TurnBased{})
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})
	world.Components.Abilities.Add(player, &gc.Abilities{
		Strength:  gc.Ability{Base: 5},
		Dexterity: gc.Ability{Base: 5},
		Agility:   gc.Ability{Base: 5},
		Defense:   gc.Ability{Base: 0},
	})

	// 敵を作成
	enemyEntity := world.ECS.NewEntity()
	world.Components.GridElement.Add(enemyEntity, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 11, Y: 10}})
	world.Components.Interactable.Add(enemyEntity, &gc.Interactable{
		Interactions: []gc.InteractionKind{gc.InteractionMelee},
	})
	world.Components.Name.Add(enemyEntity, &gc.Name{Name: "テスト敵"})
	world.Components.Abilities.Add(enemyEntity, &gc.Abilities{
		Strength:  gc.Ability{Base: 1},
		Dexterity: gc.Ability{Base: 1},
		Agility:   gc.Ability{Base: 1},
		Defense:   gc.Ability{Base: 0},
	})
	world.Components.HP.Add(enemyEntity, &gc.HP{Max: 10, Current: 10})

	// 手持ち欄1を選択
	query.GetHandSelection(world).Slot = gc.SlotHand1

	result, err := ExecuteInteraction(player, enemyEntity, gc.InteractionMelee, world)
	require.NoError(t, err)
	require.NotNil(t, result)

	hp := world.Components.HP.Get(enemyEntity)
	assert.Less(t, hp.Current, 10, "素手攻撃でダメージが入るべき")
}

// TestExecuteInteraction_Portal はポータル相互作用の動作を確認
func TestExecuteInteraction_Portal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		kind gc.InteractionKind
		want gc.StateChangeRequest
	}{
		{"次階への転移は下りを要求する", gc.InteractionPortalNext, gc.WarpDescendEvent()},
		{"前階への転移は上りを要求する", gc.InteractionPortalPrev, gc.WarpAscendEvent()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)

			player := world.ECS.NewEntity()
			world.Components.Player.Add(player, &gc.Player{})

			portalEntity := world.ECS.NewEntity()
			world.Components.Interactable.Add(portalEntity, &gc.Interactable{
				Interactions: []gc.InteractionKind{tt.kind},
			})

			result, err := ExecuteInteraction(player, portalEntity, tt.kind, world)

			require.NoError(t, err)
			assert.Equal(t, &ActionResult{Success: true, ActivityName: gc.BehaviorPortal, Message: "portal move"}, result)
			req := lifecycle.ConsumeStateChange(world)
			require.NotNil(t, req)
			assert.Equal(t, tt.want, *req)
		})
	}
}

// TestExecuteInteraction_Door_NoDoorComponent はDoorコンポーネントがない場合のエラーを確認
func TestExecuteInteraction_Door_NoDoorComponent(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})

	// DoorInteractionを持つがDoorコンポーネントがないエンティティ
	doorEntity := world.ECS.NewEntity()
	world.Components.GridElement.Add(doorEntity, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 11, Y: 10}})
	world.Components.Interactable.Add(doorEntity, &gc.Interactable{
		Interactions: []gc.InteractionKind{gc.InteractionDoor},
	})

	_, err := ExecuteInteraction(player, doorEntity, gc.InteractionDoor, world)

	require.ErrorIs(t, err, errDoorInteractionNoDoor)
}

// TestExecuteInteraction_Talk_NoDialogComponent はDialogコンポーネントがない場合のエラーを確認
func TestExecuteInteraction_Talk_NoDialogComponent(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})

	// TalkInteractionを持つがDialogコンポーネントがないエンティティ
	npcEntity := world.ECS.NewEntity()
	world.Components.GridElement.Add(npcEntity, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 11, Y: 10}})
	world.Components.Interactable.Add(npcEntity, &gc.Interactable{
		Interactions: []gc.InteractionKind{gc.InteractionTalk},
	})
	world.Components.Name.Add(npcEntity, &gc.Name{Name: "テストNPC"})

	_, err := ExecuteInteraction(player, npcEntity, gc.InteractionTalk, world)

	require.ErrorIs(t, err, errTalkInteractionNoDialog)
}

// TestExecuteInteraction_Storage は収納相互作用がストレージメニューの状態変更要求を積むことを確認する
func TestExecuteInteraction_Storage(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})

	storageEntity := world.ECS.NewEntity()
	world.Components.Interactable.Add(storageEntity, &gc.Interactable{
		Interactions: []gc.InteractionKind{gc.InteractionStorage},
	})
	world.Components.Searched.Add(storageEntity, &gc.Searched{})

	result, err := ExecuteInteraction(player, storageEntity, gc.InteractionStorage, world)

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.Success, "収納相互作用が成功するべき")
	assert.Equal(t, gc.BehaviorStorage, result.ActivityName)

	req := lifecycle.ConsumeStateChange(world)
	require.NotNil(t, req, "状態変更要求が積まれる")
	payload, ok := req.Payload.(gc.OpenStorage)
	require.True(t, ok, "OpenStorageが要求される")
	assert.Equal(t, storageEntity, payload.StorageEntity, "対象の収納エンティティが要求に載る")
}

// TestExecuteInteraction_Storage_未探索の収納は探索アクティビティを開始する は、収納相互作用が
// 探索済みマーカーの無い収納では収納画面を開かず、まず探索アクティビティを始めることを確認する。
func TestExecuteInteraction_Storage_未探索の収納は探索アクティビティを開始する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)

	storageEntity := world.ECS.NewEntity()
	world.Components.Interactable.Add(storageEntity, &gc.Interactable{
		Interactions: []gc.InteractionKind{gc.InteractionStorage},
	})
	// Searched を持たないため未探索

	result, err := ExecuteInteraction(player, storageEntity, gc.InteractionStorage, world)

	require.NoError(t, err)
	require.NotNil(t, result)
	assert.True(t, result.Success, "探索アクティビティの開始自体は成功するべき")
	assert.Equal(t, gc.BehaviorSearch, result.ActivityName, "収納画面でなく探索が始まるべき")
	assert.True(t, world.Components.Searched.Has(storageEntity), "探索を終えたら探索済みになる")

	// 探索を終えたら収納画面を開くリクエストが積まれる
	req := lifecycle.ConsumeStateChange(world)
	require.NotNil(t, req, "探索完了で収納画面の状態変更要求が積まれる")
	payload, ok := req.Payload.(gc.OpenStorage)
	require.True(t, ok, "OpenStorageが要求される")
	assert.Equal(t, storageEntity, payload.StorageEntity, "対象の収納エンティティが要求に載る")
}

// TestExecuteInteraction_Prop は設置物へのMeleeInteractionの動作を確認する
func TestExecuteInteraction_Prop(t *testing.T) {
	t.Parallel()

	t.Run("Propを攻撃できる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		world.Resources.Config.RNG = rand.New(rand.NewPCG(42, 0))

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})
		world.Components.Abilities.Add(player, &gc.Abilities{
			Strength:  gc.Ability{Base: 5},
			Dexterity: gc.Ability{Base: 5},
		})
		world.Components.TurnBased.Add(player, &gc.TurnBased{})

		prop := world.ECS.NewEntity()
		world.Components.GridElement.Add(prop, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 11, Y: 10}})
		world.Components.Name.Add(prop, &gc.Name{Name: "木箱"})
		world.Components.Prop.Add(prop, &gc.Prop{})
		world.Components.Passage.Add(prop, &gc.Passage{})
		world.Components.Visibility.Add(prop, &gc.Visibility{})
		world.Components.HP.Add(prop, &gc.HP{Max: 30, Current: 30})
		world.Components.Interactable.Add(prop, &gc.Interactable{
			Interactions: []gc.InteractionKind{gc.InteractionMelee},
		})

		query.GetHandSelection(world).Slot = gc.SlotHand1

		result, err := ExecuteInteraction(player, prop, gc.InteractionMelee, world)
		require.NoError(t, err)
		require.NotNil(t, result)
		assert.True(t, result.Success)
		assert.Equal(t, gc.BehaviorMelee, result.ActivityName)

		hp := world.Components.HP.Get(prop)
		assert.Less(t, hp.Current, 30, "攻撃でダメージが入るべき")
	})

	t.Run("Dead済みのPropは攻撃できない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})
		world.Components.Abilities.Add(player, &gc.Abilities{
			Strength:  gc.Ability{Base: 5},
			Dexterity: gc.Ability{Base: 5},
		})

		prop := world.ECS.NewEntity()
		world.Components.GridElement.Add(prop, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 11, Y: 10}})
		world.Components.Name.Add(prop, &gc.Name{Name: "壊れた木箱"})
		world.Components.Prop.Add(prop, &gc.Prop{})
		world.Components.Passage.Add(prop, &gc.Passage{})
		world.Components.Visibility.Add(prop, &gc.Visibility{})
		world.Components.HP.Add(prop, &gc.HP{Max: 30, Current: 0})
		world.Components.Dead.Add(prop, &gc.Dead{})
		world.Components.Interactable.Add(prop, &gc.Interactable{
			Interactions: []gc.InteractionKind{gc.InteractionMelee},
		})

		// 対象選択が死亡を除外するため、Dead 対象への攻撃は不変条件違反でシステムエラーになる
		_, err := ExecuteInteraction(player, prop, gc.InteractionMelee, world)

		require.Error(t, err)
	})
}

func TestExecuteInteraction_Drive_車体の上で運転を始めてやめる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)

	parked := make([]bool, 0, 2)
	for range 2 {
		_, err := ExecuteInteraction(player, vehicle, gc.InteractionDrive, world)
		require.NoError(t, err)
		parked = append(parked, world.Components.Deployed.Has(vehicle))
	}

	assert.Equal(t, []bool{false, true}, parked)
}

func TestExecuteInteraction_Drive_やめるのは車体の外からでもできる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center.Add(plane.Coord[consts.Tile]{X: 1}), "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)
	lifecycle.StartDriving(world, vehicle)

	_, err = ExecuteInteraction(player, vehicle, gc.InteractionDrive, world)
	require.NoError(t, err)
	assert.True(t, world.Components.Deployed.Has(vehicle))
}

func TestExecuteInteraction_Drive_運転の決まりを破る呼び出しは弾く(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	tests := []struct {
		name    string
		at      plane.Coord[consts.Tile]
		setup   func(t *testing.T, world w.World)
		target  func(vehicle ecs.Entity, player ecs.Entity) ecs.Entity
		wantErr error
	}{
		{name: "乗り物でない対象", at: center, setup: func(*testing.T, w.World) {}, target: func(_, player ecs.Entity) ecs.Entity { return player }, wantErr: errTargetNotVehicle},
		{name: "車体の上にいない", at: center.Add(plane.Coord[consts.Tile]{X: 1}), setup: func(*testing.T, w.World) {}, target: func(vehicle, _ ecs.Entity) ecs.Entity { return vehicle }, wantErr: query.ErrNotOnVehicleBody},
		{name: "ほかの乗り物を運転している", at: center, setup: func(t *testing.T, world w.World) {
			t.Helper()
			other, err := lifecycle.SpawnVehicle(world, "test_van", plane.Coord[consts.Tile]{X: 30, Y: 10})
			require.NoError(t, err)
			lifecycle.StartDriving(world, other)
		}, target: func(vehicle, _ ecs.Entity) ecs.Entity { return vehicle }, wantErr: query.ErrAnotherVehicleDriven},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, tt.at, "ash")
			require.NoError(t, err)
			vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
			require.NoError(t, err)
			tt.setup(t, world)

			_, err = ExecuteInteraction(player, tt.target(vehicle, player), gc.InteractionDrive, world)
			require.ErrorIs(t, err, tt.wantErr)
			assert.True(t, world.Components.Deployed.Has(vehicle), "停めたまま")
		})
	}
}

func TestExecuteInteraction_OpenVehicleMenu_停めた乗り物だけメニューを開く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)

	_, err = ExecuteInteraction(player, vehicle, gc.InteractionOpenVehicleMenu, world)
	require.NoError(t, err)
	req := lifecycle.ConsumeStateChange(world)
	require.NotNil(t, req)
	assert.Equal(t, gc.OpenVehicleMenuEvent(vehicle).Payload, req.Payload)

	lifecycle.StartDriving(world, vehicle)
	_, err = ExecuteInteraction(player, vehicle, gc.InteractionOpenVehicleMenu, world)
	require.ErrorIs(t, err, query.ErrVehicleDriving)
}

func TestExecuteInteraction_OpenVehicleMenu_車体の外からは開かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center.Add(plane.Coord[consts.Tile]{X: 1}), "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)

	_, err = ExecuteInteraction(player, vehicle, gc.InteractionOpenVehicleMenu, world)
	require.ErrorIs(t, err, query.ErrNotOnVehicleBody)
	assert.Nil(t, lifecycle.ConsumeStateChange(world), "メニューを開く要求を出さない")
}
