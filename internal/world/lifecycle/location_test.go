package lifecycle

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/formula"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/kijimaD/ruins/internal/world/stage"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// putOwnerBackpackStack は owner のバックパックへ id を count 個置き、代表を返す。
func putOwnerBackpackStack(world w.World, owner ecs.Entity, id string, count int) ecs.Entity {
	var rep ecs.Entity
	for range count {
		e, err := spawnItemBase(world, rawschema.ItemId(id))
		if err != nil {
			panic(err)
		}
		world.Components.LocationInBackpack.Add(e, &gc.LocationInBackpack{Owner: owner})
		rep = e
	}
	return rep
}

// ownerBackpackCount は owner のバックパックにある scrap_iron の個数を数える。
func ownerBackpackCount(world w.World, owner ecs.Entity) int {
	n := 0
	q := ecs.NewFilter1[gc.LocationInBackpack](world.ECS).Query()
	for q.Next() {
		e := q.Entity()
		if world.Components.LocationInBackpack.Get(e).Owner == owner && world.Components.ItemSource.Get(e).ID == "scrap_iron" {
			n++
		}
	}
	return n
}

// TestMoveToField_所有者からの移送で現ステージへ束縛する は、背包などからフィールドへ置いた物が
// 即座に現ステージへ束縛されることを検証する。次の swap を待つ遅延束縛で、置いた物が退場するまで
// 現ステージへ現れない不具合の回帰。
func TestMoveToField_所有者からの移送で現ステージへ束縛する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	stageKey := gc.NewDungeonStage("テスト階", 1)
	query.SetDungeon(world, &gc.Dungeon{CurrentStage: stageKey})

	owner := world.ECS.NewEntity()
	_, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)

	item, err := SpawnBackpackItem(world, "iron", 1)
	require.NoError(t, err)

	MoveToField(world, item, &owner)

	require.True(t, world.Components.StageBound.Has(item), "床へ移すと現ステージへ束縛される")
	assert.Equal(t, stageKey, world.Components.StageBound.Get(item).Key, "束縛先は現ステージ")
}

func TestMovePlayerToPosition(t *testing.T) {
	t.Parallel()

	t.Run("正常にプレイヤーの位置を更新できる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
		require.NoError(t, err)

		// プレイヤーを移動
		err = MovePlayerToPosition(world, plane.Coord[consts.Tile]{X: 10, Y: 15})
		require.NoError(t, err)

		// 位置が更新されていることを確認
		gridElement := world.Components.GridElement.Get(player)
		assert.Equal(t, consts.Tile(10), gridElement.X)
		assert.Equal(t, consts.Tile(15), gridElement.Y)
	})

	t.Run("プレイヤーが存在しない場合はエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// プレイヤーなしで実行
		err := MovePlayerToPosition(world, plane.Coord[consts.Tile]{X: 10, Y: 15})
		require.ErrorIs(t, err, errPlayerNotPlaceable)
	})

	t.Run("必須コンポーネントが欠けている場合はエラー", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// 必須コンポーネントの欠落を作るため GridElement を外す
		player, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
		require.NoError(t, err)
		ensureRemoved(world.Components.GridElement, player)

		err = MovePlayerToPosition(world, plane.Coord[consts.Tile]{X: 10, Y: 15})
		require.ErrorIs(t, err, errPlayerNotPlaceable)
	})
}

func TestMoveUnitsToBackpack(t *testing.T) {
	t.Parallel()

	t.Run("束の数より少なければ指定数だけrecipientへ移す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		owner := world.ECS.NewEntity()
		recipient := world.ECS.NewEntity()
		item := putOwnerBackpackStack(world, owner, "scrap_iron", 5)

		moved, err := MoveUnitsToBackpack(world, item, 2, recipient)
		require.NoError(t, err)

		// 1個1エンティティなので、同一スタックのうち2個だけ recipient へ移り、残り3個は owner に残る
		assert.Equal(t, 2, moved)
		assert.Equal(t, 3, ownerBackpackCount(world, owner), "owner に残る")
		assert.Equal(t, 2, ownerBackpackCount(world, recipient), "recipient へ移る")
	})

	t.Run("束の数を超えれば束を丸ごとrecipientへ移す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		owner := world.ECS.NewEntity()
		recipient := world.ECS.NewEntity()
		item := putOwnerBackpackStack(world, owner, "scrap_iron", 5)

		moved, err := MoveUnitsToBackpack(world, item, 10, recipient)
		require.NoError(t, err)

		assert.Equal(t, 5, moved)
		assert.Equal(t, 0, ownerBackpackCount(world, owner))
		assert.Equal(t, 5, ownerBackpackCount(world, recipient))
	})
}

func TestMoveToEquip(t *testing.T) {
	t.Parallel()

	t.Run("フィールドから装備する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		owner := world.ECS.NewEntity()

		// 移動前はフィールドに置かれ、座標を持つ状態にする
		item, err := SpawnFieldItem(world, "wooden_sword", 3, 4, 1)
		require.NoError(t, err)

		MoveToEquip(world, item, owner, gc.SlotHand1)

		require.True(t, world.Components.LocationEquipped.Has(item), "装備状態になる")
		loc := world.Components.LocationEquipped.Get(item)
		assert.Equal(t, owner, loc.Owner)
		assert.Equal(t, gc.SlotHand1, loc.EquipmentSlot)

		assert.False(t, world.Components.LocationOnField.Has(item), "フィールドの位置情報は排他的に外れる")
		assert.False(t, world.Components.GridElement.Has(item), "装備するとGridElementは外れる")

		assert.Equal(t, query.GetEntityWeight(world, item), query.CarriedWeight(world, owner), "所有者の重さに数える")
	})

	t.Run("灯りは置き場所で照らすかが決まる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		owner := world.ECS.NewEntity()

		torch, err := SpawnFieldItem(world, "torch", 3, 4, 1)
		require.NoError(t, err)
		world.Components.Switch.Get(torch).On = true
		assert.True(t, query.LightLit(world, torch), "床では照らす")

		MoveToEquip(world, torch, owner, gc.SlotHand1)
		assert.True(t, query.LightLit(world, torch), "手持ち欄では照らす")

		require.NoError(t, MoveToBackpack(world, torch, owner))
		assert.True(t, query.LightLit(world, torch), "背負っても照らす")

		MoveUnitsToField(world, torch, 1, plane.Coord[consts.Tile]{X: 3, Y: 4}, owner)
		assert.True(t, query.LightLit(world, torch), "床に戻すとまた照らす")
	})

	t.Run("バックパックから別の持ち主が装備すると重さが移る", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		prevOwner := world.ECS.NewEntity()
		newOwner := world.ECS.NewEntity()

		// 移動前は元オーナーのバックパックに入っている状態にする
		item, err := spawnItemBase(world, "wooden_sword")
		require.NoError(t, err)
		world.Components.LocationInBackpack.Add(item, &gc.LocationInBackpack{Owner: prevOwner})

		MoveToEquip(world, item, newOwner, gc.SlotHand1)

		require.True(t, world.Components.LocationEquipped.Has(item), "装備状態になる")
		loc := world.Components.LocationEquipped.Get(item)
		assert.Equal(t, newOwner, loc.Owner)

		assert.False(t, world.Components.LocationInBackpack.Has(item), "バックパックの位置情報は排他的に外れる")
		assert.Equal(t, []consts.Milligram{0, query.GetEntityWeight(world, item)}, []consts.Milligram{query.CarriedWeight(world, prevOwner), query.CarriedWeight(world, newOwner)})
	})
}

func TestUnequipAll(t *testing.T) {
	t.Parallel()

	t.Run("装備中のアイテムが全てバックパックに移動する", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
		require.NoError(t, err)

		// 実アイテムをスポーンし、実経路で装備する
		item1, err := SpawnBackpackItem(world, "claymore", 1)
		require.NoError(t, err)
		MoveToEquip(world, item1, player, gc.SlotHand1)

		item2, err := SpawnBackpackItem(world, "western_armor", 1)
		require.NoError(t, err)
		MoveToEquip(world, item2, player, gc.SlotTorso)

		err = UnequipAll(world, player)
		require.NoError(t, err)

		// 装備が外れている
		assert.False(t, world.Components.LocationEquipped.Has(item1))
		assert.False(t, world.Components.LocationEquipped.Has(item2))

		// バックパックに移動している
		assert.True(t, world.Components.LocationInBackpack.Has(item1))
		assert.True(t, world.Components.LocationInBackpack.Has(item2))
	})

	t.Run("装備なしでもエラーにならない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// UnequipAll は装備ゼロのプレイヤーでも安全に動くべきだが、SpawnPlayer は初期装備の
		// 松明を必ず装備するため装備ゼロの状態を作れない。ここは装備が一切ないという作為的状態を
		// 検証する目的なので、素のオーナーエンティティを使う
		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})

		err := UnequipAll(world, player)
		require.NoError(t, err)
	})

	t.Run("他の所有者の装備は影響を受けない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		player, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
		require.NoError(t, err)
		// プレイヤーは1体という不変条件があるため、別の所有者は素のエンティティで表す。
		// UnequipAll の関心は所有者の分離で、所有者がプレイヤーである必要はない
		other := world.ECS.NewEntity()

		item, err := SpawnBackpackItem(world, "claymore", 1)
		require.NoError(t, err)
		MoveToEquip(world, item, other, gc.SlotHand1)

		// プレイヤーの装備解除
		err = UnequipAll(world, player)
		require.NoError(t, err)

		// 別所有者の装備は残っている
		assert.True(t, world.Components.LocationEquipped.Has(item))
	})
}

func TestMoveToInstalled(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle := world.ECS.NewEntity()
	player := world.ECS.NewEntity()

	item, err := spawnItemBase(world, "wooden_sword")
	require.NoError(t, err)
	world.Components.VehicleModule.Add(item, &gc.VehicleModule{FuelCapacityBonus: 100})
	// 排他と GridElement 除去を確かめるため、バックパックと座標を持たせてから装着する
	require.NoError(t, MoveToBackpack(world, item, player))
	world.Components.GridElement.Add(item, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 3}})

	MoveToInstalled(world, item, vehicle, 2)

	require.True(t, world.Components.LocationInstalled.Has(item), "装着ロケーションが付く")
	assert.Equal(t, vehicle, world.Components.LocationInstalled.Get(item).Owner, "所有はこの乗り物")
	assert.Equal(t, 2, world.Components.LocationInstalled.Get(item).Slot, "指定スロットが入る")
	assert.False(t, world.Components.LocationInBackpack.Has(item), "他ロケーションと排他")
	assert.False(t, world.Components.GridElement.Has(item), "GridElement は外れる")
	assert.Equal(t, consts.Milligram(0), query.CarriedWeight(world, vehicle), "装着した設備の重さは数えない")
}

func TestClearLocation_装備とモジュールを外すと移動先に依らず元の持ち主を合わせ直す(t *testing.T) {
	t.Parallel()

	t.Run("装備品を収納へ移す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		owner := world.ECS.NewEntity()
		world.Components.Abilities.Add(owner, &gc.Abilities{Vitality: gc.Ability{Base: 10}})
		world.Components.HP.Add(owner, &gc.HP{})
		storage := world.ECS.NewEntity()
		armor := world.ECS.NewEntity()
		world.Components.Wearable.Add(armor, &gc.Wearable{EquipBonus: gc.EquipBonus{Vitality: 10}})
		MoveToEquip(world, armor, owner, gc.SlotTorso)

		require.NoError(t, MoveToStorage(world, armor, storage))

		assert.Equal(t, formula.CalcHP(10, 0, 0), world.Components.HP.Get(owner).Max)
	})

	t.Run("モジュールを地面へ移す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		vehicle, err := SpawnVehicle(world, "cube", plane.Coord[consts.Tile]{X: 5, Y: 5})
		require.NoError(t, err)
		item, err := spawnItemBase(world, "cube_fuel_module")
		require.NoError(t, err)
		MoveToInstalled(world, item, vehicle, 0)
		capacity, _ := query.EnergyCapacity(world, vehicle)
		world.Components.EnergyStore.Get(vehicle).Amount = capacity

		MoveToField(world, item, nil)

		assert.Equal(t, gc.EnergyAmount(consts.VehicleFuelCapacityBase), world.Components.EnergyStore.Get(vehicle).Amount)
	})
}

func TestDestroy(t *testing.T) {
	t.Parallel()

	t.Run("空の指定では何も消さない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		storage := world.ECS.NewEntity()
		item, err := SpawnStorageItem(world, "wooden_sword", 1, storage)
		require.NoError(t, err)

		Destroy(world, nil)

		assert.Equal(t, []bool{true, true}, []bool{world.ECS.Alive(storage), world.ECS.Alive(item)})
	})

	t.Run("指定した持ち主と収納の中身を消し、ほかの持ち主の物は残す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		storageA := world.ECS.NewEntity()
		storageB := world.ECS.NewEntity()
		itemA, err := SpawnStorageItem(world, "wooden_sword", 1, storageA)
		require.NoError(t, err)
		itemB, err := SpawnStorageItem(world, "wooden_sword", 1, storageB)
		require.NoError(t, err)

		Destroy(world, []ecs.Entity{storageA})

		assert.Equal(t,
			[]bool{false, false, true, true},
			[]bool{world.ECS.Alive(storageA), world.ECS.Alive(itemA), world.ECS.Alive(storageB), world.ECS.Alive(itemB)})
	})

	t.Run("収納の中身・装着したモジュール・バックパックの中身・装備を消す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		owner := world.ECS.NewEntity()
		fuel, err := SpawnStorageItem(world, "wooden_sword", 1, owner)
		require.NoError(t, err)
		module, err := spawnItemBase(world, "wooden_sword")
		require.NoError(t, err)
		MoveToInstalled(world, module, owner, 0)
		carried, err := SpawnItemInBackpack(world, "torch", 1, owner)
		require.NoError(t, err)
		worn, err := spawnItemBase(world, "wooden_sword")
		require.NoError(t, err)
		MoveToEquip(world, worn, owner, gc.SlotHand1)

		Destroy(world, []ecs.Entity{owner})

		assert.Equal(t,
			[]bool{false, false, false, false, false},
			[]bool{world.ECS.Alive(owner), world.ECS.Alive(fuel), world.ECS.Alive(module), world.ECS.Alive(carried), world.ECS.Alive(worn)})
	})

	t.Run("持つ物がさらに持つ物もたどって消す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		vehicle := world.ECS.NewEntity()
		module, err := spawnItemBase(world, "wooden_sword")
		require.NoError(t, err)
		MoveToInstalled(world, module, vehicle, 0)
		inner, err := SpawnStorageItem(world, "torch", 1, module)
		require.NoError(t, err)

		Destroy(world, []ecs.Entity{vehicle})

		assert.Equal(t, []bool{false, false, false}, []bool{world.ECS.Alive(vehicle), world.ECS.Alive(module), world.ECS.Alive(inner)})
	})

	t.Run("同じ実体を2度渡しても消せる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		e := world.ECS.NewEntity()

		require.NotPanics(t, func() { Destroy(world, []ecs.Entity{e, e}) })
		assert.False(t, world.ECS.Alive(e))
	})
}

func TestEnsureMarker_死亡エンティティには何もしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	e := world.ECS.NewEntity()
	world.ECS.RemoveEntity(e)

	require.NotPanics(t, func() {
		EnsureMarker(world, world.Components.Searched, e, &gc.Searched{})
	}, "死亡エンティティへの問い合わせはArkがパニックするため早期returnで吸収する")
}

func TestRemoveItem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		place func(world w.World, item, owner ecs.Entity)
	}{
		{name: "装備した物は持ち主の重さから外れる", place: func(world w.World, item, owner ecs.Entity) {
			MoveToEquip(world, item, owner, gc.SlotHand1)
		}},
		{name: "背負った物は持ち主の重さから外れる", place: func(world w.World, item, owner ecs.Entity) {
			require.NoError(t, MoveToBackpack(world, item, owner))
		}},
		{name: "床の物はそのまま消える", place: func(w.World, ecs.Entity, ecs.Entity) {}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			owner := world.ECS.NewEntity()
			item, err := SpawnFieldItem(world, "torch", 3, 4, 1)
			require.NoError(t, err)
			tt.place(world, item, owner)

			RemoveItem(world, item)

			assert.False(t, world.ECS.Alive(item))
			assert.Equal(t, consts.Milligram(0), query.CarriedWeight(world, owner))
		})
	}
}

func TestMoveTo_持ち主か収納へ移すと地面の座標とステージの所属を外す(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		move func(t *testing.T, world w.World, item, holder ecs.Entity)
	}{
		{"バックパック", func(t *testing.T, world w.World, item, holder ecs.Entity) {
			t.Helper()
			require.NoError(t, MoveToBackpack(world, item, holder))
		}},
		{"装備", func(t *testing.T, world w.World, item, holder ecs.Entity) {
			t.Helper()
			MoveToEquip(world, item, holder, gc.SlotHand1)
		}},
		{"収納", func(t *testing.T, world w.World, item, holder ecs.Entity) {
			t.Helper()
			require.NoError(t, MoveToStorage(world, item, holder))
		}},
		{"装着", func(t *testing.T, world w.World, item, holder ecs.Entity) {
			t.Helper()
			MoveToInstalled(world, item, holder, 0)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			holder := world.ECS.NewEntity()
			item, err := SpawnFieldItem(world, "wooden_sword", 3, 3, 1)
			require.NoError(t, err)
			world.Components.StageBound.Add(item, &gc.StageBound{Key: gc.NewDungeonStage("テスト遺跡", 1)})
			require.True(t, world.Components.GridElement.Has(item), "移す前は地面のマスにある")

			tt.move(t, world, item, holder)

			assert.False(t, world.Components.GridElement.Has(item), "地面の座標を外す")
			assert.False(t, world.Components.StageBound.Has(item), "ステージの所属を外す")
		})
	}
}

func TestMoveToField_持ち物を落とすと今のステージに束縛され次の切り替えで退避する(t *testing.T) {
	t.Parallel()
	first, second := gc.NewDungeonStage("テスト遺跡", 1), gc.NewDungeonStage("テスト遺跡", 2)
	world := testutil.InitTestWorld(t, testutil.WithCurrentStage(first))
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	item, err := SpawnFieldItem(world, "wooden_sword", 3, 3, 1)
	require.NoError(t, err)
	stage.Bind(world, first)
	require.NoError(t, MoveToBackpack(world, item, player))
	require.False(t, world.Components.StageBound.Has(item), "持っている間は所属を持たない")
	require.NoError(t, stage.SwapTo(world, second, func(w.World, gc.StageKey) error { return nil }))

	MoveMembersToField(world, []ecs.Entity{item}, plane.Coord[consts.Tile]{X: 4, Y: 4}, player)
	require.True(t, world.Components.StageBound.Has(item))
	assert.Equal(t, second, world.Components.StageBound.Get(item).Key, "落としたステージに束縛する")

	require.NoError(t, stage.SwapTo(world, first, func(w.World, gc.StageKey) error { return nil }))
	assert.True(t, world.Components.Suspended.Has(item), "落としたステージを離れると退避する")

	require.NoError(t, stage.SwapTo(world, second, func(w.World, gc.StageKey) error { return nil }))
	assert.False(t, world.Components.Suspended.Has(item), "落としたステージへ戻ると再稼働する")
}
