package activity

import (
	"math/rand/v2"
	"testing"

	"github.com/kijimaD/ruins/internal/i18n"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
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
	entrance, err := lifecycle.SpawnDungeonEntrance(world, 5, 5, "森")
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

// TestExecuteInteraction_Ignite_隣接タイルの燃焼物を残ターン数へ畳み着火する は、着火が対象タイルの
// 燃焼物をすべて残ターン数へ畳み込んで消費し、隣接タイルに火を立てることを確認する。
func TestExecuteInteraction_Ignite_隣接タイルの燃焼物を残ターン数へ畳み着火する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	tile := consts.Coord[consts.Tile]{X: 6, Y: 5}
	// 熱量は保持せず材質×重量から導く。wood は 200/kg なので heat*5000 mg で狙った熱量になる
	addFieldFuel := func(name string, heat int) ecs.Entity {
		e := world.ECS.NewEntity()
		world.Components.Name.Add(e, &gc.Name{Name: i18n.Msgid(name)})
		world.Components.Material.Add(e, &gc.Material{Kind: "wood"})
		world.Components.Weight.Add(e, &gc.Weight{Milligram: consts.Milligram(heat * 5000)})
		world.Components.GridElement.Add(e, &gc.GridElement{Coord: tile})
		world.Components.LocationOnField.Add(e, &gc.LocationOnField{})
		return e
	}
	// タイルの燃焼物はすべて残ターン数へ畳まれて消費される
	first := addFieldFuel("a_wood", 10)
	second := addFieldFuel("b_wood", 10)

	actor := world.ECS.NewEntity()
	starter := world.ECS.NewEntity()
	world.Components.FireStarter.Add(starter, &gc.FireStarter{})
	world.Components.LocationInBackpack.Add(starter, &gc.LocationInBackpack{Owner: actor})
	res, err := ExecuteInteraction(actor, first, gc.InteractionIgnite, world)
	require.NoError(t, err)
	require.True(t, res.Success)

	// 隣接タイルに火が立ち Burning と HeatSource を持つ
	var fire ecs.Entity
	found := false
	fireQuery := query.ActiveFilter2[gc.Burning, gc.GridElement](world).Query()
	for fireQuery.Next() {
		if world.Components.GridElement.Get(fireQuery.Entity()).Coord == tile {
			fire = fireQuery.Entity()
			found = true
		}
	}
	require.True(t, found, "隣接タイルに火が立つ")
	assert.True(t, world.Components.HeatSource.Has(fire), "火は熱源を持つ")

	// タイルの熱量10の燃料2つが、効率50%で5分ずつ燃える残りの時間へ畳まれる
	assert.Equal(t, 10*consts.Minute, world.Components.Burning.Get(fire).Remaining)
	assert.False(t, world.ECS.Alive(first), "くべた燃料は消費される")
	assert.False(t, world.ECS.Alive(second), "くべた燃料は消費される")
}

// TestExecuteInteraction_Ignite_退避中ステージの燃焼物は消費しない は、同じローカル座標を使う
// 退避中ステージの燃焼物が着火に巻き込まれて消えないことを確認する。
func TestExecuteInteraction_Ignite_退避中ステージの燃焼物は消費しない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	tile := consts.Coord[consts.Tile]{X: 6, Y: 5}
	addFieldFuel := func() ecs.Entity {
		e := world.ECS.NewEntity()
		world.Components.Material.Add(e, &gc.Material{Kind: "wood"})
		world.Components.Weight.Add(e, &gc.Weight{Milligram: consts.Milligram(50000)})
		world.Components.GridElement.Add(e, &gc.GridElement{Coord: tile})
		world.Components.LocationOnField.Add(e, &gc.LocationOnField{})
		return e
	}
	active := addFieldFuel()
	suspended := addFieldFuel()
	world.Components.Suspended.Add(suspended, &gc.Suspended{})

	actor := world.ECS.NewEntity()
	starter := world.ECS.NewEntity()
	world.Components.FireStarter.Add(starter, &gc.FireStarter{})
	world.Components.LocationInBackpack.Add(starter, &gc.LocationInBackpack{Owner: actor})
	res, err := ExecuteInteraction(actor, active, gc.InteractionIgnite, world)
	require.NoError(t, err)
	require.True(t, res.Success)

	assert.False(t, world.ECS.Alive(active), "現ステージの燃料は消費される")
	assert.True(t, world.ECS.Alive(suspended), "退避中ステージの燃料は残る")
}

func TestExecuteInteraction_Ignite_続けて着火しても使いかけの火種は1本に集まる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	require.NoError(t, lifecycle.UnequipAll(world, player))
	_, err = lifecycle.SpawnBackpackItem(world, "torch", 2)
	require.NoError(t, err)
	ignite := func() {
		fuel := world.ECS.NewEntity()
		world.Components.Material.Add(fuel, &gc.Material{Kind: "wood"})
		world.Components.Weight.Add(fuel, &gc.Weight{Milligram: consts.Milligram(50000)})
		world.Components.GridElement.Add(fuel, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 6, Y: 5}})
		world.Components.LocationOnField.Add(fuel, &gc.LocationOnField{})
		_, err := ExecuteInteraction(player, fuel, gc.InteractionIgnite, world)
		require.NoError(t, err)
	}

	ignite()
	ignite()

	var charges []int
	q := ecs.NewFilter2[gc.LocationInBackpack, gc.FireStarter](world.ECS).Query()
	for q.Next() {
		charges = append(charges, world.Components.Charge.Get(q.Entity()).Current)
	}
	assert.ElementsMatch(t, []int{540, 600, 600}, charges, "減るのは1本だけで、ほかは新品のまま")
}

func TestExecuteInteraction_Ignite_火種の残量を減らし尽きれば燃え尽きる(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		charge    int
		wantAlive bool
		want      int
	}{
		{name: "残量が足りれば30減る", charge: 600, wantAlive: true, want: 570},
		{name: "30以下なら燃え尽きる", charge: 30, wantAlive: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			torch, ok := query.FireStarterOf(world, player)
			require.True(t, ok, "初期装備の松明を火種に使う")
			world.Components.Charge.Get(torch).Current = tt.charge
			fuel := world.ECS.NewEntity()
			world.Components.Material.Add(fuel, &gc.Material{Kind: "wood"})
			world.Components.Weight.Add(fuel, &gc.Weight{Milligram: consts.Milligram(50000)})
			world.Components.GridElement.Add(fuel, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 6, Y: 5}})
			world.Components.LocationOnField.Add(fuel, &gc.LocationOnField{})

			_, err = ExecuteInteraction(player, fuel, gc.InteractionIgnite, world)
			require.NoError(t, err)

			require.Equal(t, tt.wantAlive, world.ECS.Alive(torch))
			if tt.wantAlive {
				assert.Equal(t, tt.want, world.Components.Charge.Get(torch).Current)
			}
		})
	}
}

func TestExecuteInteraction_Ignite_火種が無ければ火を立てない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	tile := consts.Coord[consts.Tile]{X: 6, Y: 5}
	fuel := world.ECS.NewEntity()
	world.Components.Material.Add(fuel, &gc.Material{Kind: "wood"})
	world.Components.Weight.Add(fuel, &gc.Weight{Milligram: consts.Milligram(50000)})
	world.Components.GridElement.Add(fuel, &gc.GridElement{Coord: tile})
	world.Components.LocationOnField.Add(fuel, &gc.LocationOnField{})

	_, err := ExecuteInteraction(world.ECS.NewEntity(), fuel, gc.InteractionIgnite, world)

	require.Error(t, err)
	assert.True(t, world.ECS.Alive(fuel), "燃料は残る")
	fires := ecs.NewFilter1[gc.Burning](world.ECS).Query()
	assert.Zero(t, fires.Count(), "火は立たない")
	fires.Close()
}

// TestExecuteInteraction_Ignite_対象が位置を持たない場合はエラー は、着火対象が GridElement を
// 持たず座標が定まらないときに火を立てられずエラーになることを確認する。
func TestExecuteInteraction_Ignite_対象が位置を持たない場合はエラー(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	actor := world.ECS.NewEntity()
	starter := world.ECS.NewEntity()
	world.Components.FireStarter.Add(starter, &gc.FireStarter{})
	world.Components.LocationInBackpack.Add(starter, &gc.LocationInBackpack{Owner: actor})

	// GridElement を持たないので座標が定まらない
	target := world.ECS.NewEntity()

	_, err := ExecuteInteraction(actor, target, gc.InteractionIgnite, world)

	require.ErrorIs(t, err, errIgniteNoPosition)
}

// TestExecuteInteraction_Ignite_タイルに燃焼物が無ければ火が立たない は、対象タイルに燃焼物が
// 無いときに火を立てず後始末してエラーになることを確認する。
func TestExecuteInteraction_Ignite_タイルに燃焼物が無ければ火が立たない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	tile := consts.Coord[consts.Tile]{X: 6, Y: 5}
	actor := world.ECS.NewEntity()
	starter := world.ECS.NewEntity()
	world.Components.FireStarter.Add(starter, &gc.FireStarter{})
	world.Components.LocationInBackpack.Add(starter, &gc.LocationInBackpack{Owner: actor})

	// タイル上に位置はあるが燃焼物を持たない対象
	target := world.ECS.NewEntity()
	world.Components.GridElement.Add(target, &gc.GridElement{Coord: tile})

	_, err := ExecuteInteraction(actor, target, gc.InteractionIgnite, world)

	require.ErrorIs(t, err, errNoFuelToIgnite)
	fires := ecs.NewFilter1[gc.Burning](world.ECS).Query()
	assert.Zero(t, fires.Count(), "燃料が無ければ火は残らない")
	fires.Close()
	// Burning を外すだけでなく置物自体が消えたことを、置物専有のコンポーネントで確かめる
	lightSources := ecs.NewFilter1[gc.LightSource](world.ECS).Query()
	assert.Zero(t, lightSources.Count(), "火の置物エンティティ自体が削除される")
	lightSources.Close()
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

		player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		doorEntity, err := lifecycle.SpawnDoor(world, consts.Coord[consts.Tile]{X: 11, Y: 10}, gc.DoorOrientationHorizontal)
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

		player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
		require.NoError(t, err)

		doorEntity, err := lifecycle.SpawnDoor(world, consts.Coord[consts.Tile]{X: 11, Y: 10}, gc.DoorOrientationHorizontal)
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

	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)

	// 商人は Dialog と FactionNeutral を持つ
	npcEntity, err := lifecycle.SpawnNeutralNPC(world, consts.Coord[consts.Tile]{X: 11, Y: 10}, "merchant")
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
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 10, Y: 10}})

	// アイテムを作成
	itemEntity := world.ECS.NewEntity()
	world.Components.GridElement.Add(itemEntity, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 10, Y: 10}})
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
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 10, Y: 10}})

	enemyEntity, err := lifecycle.SpawnEnemy(world, consts.Coord[consts.Tile]{X: 11, Y: 10}, "fireball")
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
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 10, Y: 10}})
	world.Components.Abilities.Add(player, &gc.Abilities{
		Strength:  gc.Ability{Base: 5, Total: 5},
		Dexterity: gc.Ability{Base: 5, Total: 5},
		Agility:   gc.Ability{Base: 5, Total: 5},
		Defense:   gc.Ability{Base: 0, Total: 0},
	})

	// 敵を作成
	enemyEntity := world.ECS.NewEntity()
	world.Components.GridElement.Add(enemyEntity, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 11, Y: 10}})
	world.Components.Interactable.Add(enemyEntity, &gc.Interactable{
		Interactions: []gc.InteractionKind{gc.InteractionMelee},
	})
	world.Components.Name.Add(enemyEntity, &gc.Name{Name: "テスト敵"})
	world.Components.Abilities.Add(enemyEntity, &gc.Abilities{
		Strength:  gc.Ability{Base: 1, Total: 1},
		Dexterity: gc.Ability{Base: 1, Total: 1},
		Agility:   gc.Ability{Base: 1, Total: 1},
		Defense:   gc.Ability{Base: 0, Total: 0},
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

	t.Run("次階への転移", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})

		portalEntity := world.ECS.NewEntity()
		world.Components.Interactable.Add(portalEntity, &gc.Interactable{
			Interactions: []gc.InteractionKind{gc.InteractionPortalNext},
		})

		result, err := ExecuteInteraction(player, portalEntity, gc.InteractionPortalNext, world)

		require.NoError(t, err)
		require.NotNil(t, result)
		assert.True(t, result.Success, "ポータル相互作用が成功するべき")
		assert.Equal(t, gc.BehaviorPortal, result.ActivityName)
	})

}

// TestExecuteInteraction_Door_NoDoorComponent はDoorコンポーネントがない場合のエラーを確認
func TestExecuteInteraction_Door_NoDoorComponent(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 10, Y: 10}})

	// DoorInteractionを持つがDoorコンポーネントがないエンティティ
	doorEntity := world.ECS.NewEntity()
	world.Components.GridElement.Add(doorEntity, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 11, Y: 10}})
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
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 10, Y: 10}})

	// TalkInteractionを持つがDialogコンポーネントがないエンティティ
	npcEntity := world.ECS.NewEntity()
	world.Components.GridElement.Add(npcEntity, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 11, Y: 10}})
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

	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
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
		world.Components.GridElement.Add(player, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 10, Y: 10}})
		world.Components.Abilities.Add(player, &gc.Abilities{
			Strength:  gc.Ability{Base: 5, Total: 5},
			Dexterity: gc.Ability{Base: 5, Total: 5},
		})
		world.Components.TurnBased.Add(player, &gc.TurnBased{})

		prop := world.ECS.NewEntity()
		world.Components.GridElement.Add(prop, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 11, Y: 10}})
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
		world.Components.GridElement.Add(player, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 10, Y: 10}})
		world.Components.Abilities.Add(player, &gc.Abilities{
			Strength:  gc.Ability{Base: 5, Total: 5},
			Dexterity: gc.Ability{Base: 5, Total: 5},
		})

		prop := world.ECS.NewEntity()
		world.Components.GridElement.Add(prop, &gc.GridElement{Coord: consts.Coord[consts.Tile]{X: 11, Y: 10}})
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

// TestExecuteInteraction_FeedFuel_給油メニューを開くイベントを積む は、給油の相互作用が
// くべる先の火を載せた OpenFeedFuel リクエストを積むことを確認する。
func TestExecuteInteraction_FeedFuel_給油メニューを開くイベントを積む(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	fire := world.ECS.NewEntity()
	world.Components.Burning.Add(fire, &gc.Burning{Remaining: 5})

	actor := world.ECS.NewEntity()
	res, err := ExecuteInteraction(actor, fire, gc.InteractionFeedFuel, world)
	require.NoError(t, err)
	require.True(t, res.Success)

	req := lifecycle.ConsumeStateChange(world)
	require.NotNil(t, req, "給油メニューを開くリクエストが積まれる")
	payload, ok := req.Payload.(gc.OpenFeedFuel)
	require.True(t, ok, "OpenFeedFuel が要求される")
	assert.Equal(t, fire, payload.FireEntity, "くべる先の火が載る")
}

func TestExecuteInteraction_Ignite_炉なら火を入れずに給油メニューを開く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	hearth, err := lifecycle.SpawnProp(world, "fireplace", 6, 5)
	require.NoError(t, err)

	_, err = ExecuteInteraction(player, hearth, gc.InteractionIgnite, world)
	require.NoError(t, err)

	req := lifecycle.ConsumeStateChange(world)
	require.NotNil(t, req)
	assert.Equal(t, gc.OpenFeedFuelEvent(hearth).Payload, req.Payload)
	assert.False(t, world.Components.Burning.Has(hearth))
}

func TestLightHearth_火種を使い炉の効率で燃焼ターンを足す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	torch, ok := query.FireStarterOf(world, player)
	require.True(t, ok)
	world.Components.Charge.Get(torch).Current = 600
	hearth, err := lifecycle.SpawnProp(world, "fireplace", 6, 5)
	require.NoError(t, err)
	fuel := world.ECS.NewEntity()
	// 熱量は材質×重量から導く。wood 200/kg × 200g = 40
	world.Components.Material.Add(fuel, &gc.Material{Kind: "wood"})
	world.Components.Weight.Add(fuel, &gc.Weight{Milligram: 200 * consts.MilligramPerGram})

	require.NoError(t, LightHearth(world, player, hearth, fuel))

	// 熱量40が暖炉の効率150%で60分燃える。地面直の50%なら20分
	assert.Equal(t, 60*consts.Minute, world.Components.Burning.Get(hearth).Remaining)
	assert.Equal(t, 570, world.Components.Charge.Get(torch).Current)
	assert.False(t, world.ECS.Alive(fuel))
}

func TestLightHearth_火種が無ければ火を入れない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	hearth, err := lifecycle.SpawnProp(world, "fireplace", 6, 5)
	require.NoError(t, err)
	fuel := world.ECS.NewEntity()
	world.Components.Material.Add(fuel, &gc.Material{Kind: "wood"})
	world.Components.Weight.Add(fuel, &gc.Weight{Milligram: 200 * consts.MilligramPerGram})

	require.ErrorIs(t, LightHearth(world, player, hearth, fuel), errNoFireStarter)
	assert.False(t, world.Components.Burning.Has(hearth))
	assert.True(t, world.ECS.Alive(fuel))
}

func TestExecuteInteraction_Ignite_火種が無ければ炉の給油メニューを開かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	hearth, err := lifecycle.SpawnProp(world, "fireplace", 6, 5)
	require.NoError(t, err)

	_, err = ExecuteInteraction(player, hearth, gc.InteractionIgnite, world)
	require.ErrorIs(t, err, errNoFireStarter)
	assert.Nil(t, lifecycle.ConsumeStateChange(world))
}

func TestLightHearth_火の入っている炉には火を入れ直さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	torch, ok := query.FireStarterOf(world, player)
	require.True(t, ok)
	world.Components.Charge.Get(torch).Current = 600
	hearth, err := lifecycle.SpawnProp(world, "fireplace", 6, 5)
	require.NoError(t, err)
	world.Components.Burning.Add(hearth, &gc.Burning{Remaining: 5})
	fuel := world.ECS.NewEntity()
	world.Components.Material.Add(fuel, &gc.Material{Kind: "wood"})
	world.Components.Weight.Add(fuel, &gc.Weight{Milligram: 200 * consts.MilligramPerGram})

	require.ErrorIs(t, LightHearth(world, player, hearth, fuel), errHearthNotUnlit)
	assert.Equal(t, consts.Turn(5), world.Components.Burning.Get(hearth).Remaining)
	assert.Equal(t, 600, world.Components.Charge.Get(torch).Current)
	assert.True(t, world.ECS.Alive(fuel))
}
