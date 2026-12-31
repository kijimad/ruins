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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// vanFuelCapacity は testutil.TestVan の燃料タンクの容量
const vanFuelCapacity consts.Heat = 3000

func TestMoveToBackpack_装備を外した直後にAPを上限で切り詰める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	world.Components.Abilities.Add(player, &gc.Abilities{Agility: gc.Ability{Base: 5}, Dexterity: gc.Ability{Base: 5}})
	world.Components.TurnBased.Add(player, &gc.TurnBased{})
	ring := world.ECS.NewEntity()
	world.Components.Wearable.Add(ring, &gc.Wearable{EquipmentCategory: rawschema.EquipmentCategoryJEWELRY, EquipBonus: gc.EquipBonus{Agility: 10}})
	MoveToEquip(world, ring, player, gc.SlotJewelry)
	ap := &world.Components.TurnBased.Get(player).AP
	ap.Current = ap.Max

	require.NoError(t, MoveToBackpack(world, ring, player))

	// AP = 100 + 素早さ5*3 + 器用さ5 = 120
	assert.Equal(t, gc.IntPool{Current: 120, Max: 120}, world.Components.TurnBased.Get(player).AP)
}

func TestMoveToEquip_装備の出し入れでAPの上限を作り直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	world.Components.Abilities.Add(player, &gc.Abilities{
		Vitality:  gc.Ability{Base: 10},
		Strength:  gc.Ability{Base: 5},
		Sensation: gc.Ability{Base: 5},
		Dexterity: gc.Ability{Base: 5},
		Agility:   gc.Ability{Base: 5},
	})
	initialAP := query.CalculateMaxActionPoints(world, player)
	world.Components.TurnBased.Add(player, &gc.TurnBased{AP: gc.IntPool{Current: initialAP, Max: initialAP}})
	ring := world.ECS.NewEntity()
	world.Components.Wearable.Add(ring, &gc.Wearable{EquipmentCategory: rawschema.EquipmentCategoryJEWELRY, EquipBonus: gc.EquipBonus{Agility: 10}})

	MoveToEquip(world, ring, player, gc.SlotJewelry)
	assert.Greater(t, world.Components.TurnBased.Get(player).AP.Max, initialAP, "装備追加でAP.Maxが増加する")

	require.NoError(t, MoveToBackpack(world, ring, player))
	assert.Equal(t, initialAP, world.Components.TurnBased.Get(player).AP.Max, "装備を外すとAP.Maxが元に戻る")
}

func TestMoveToBackpack_装備を外した直後にHPの上限が下がる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	world.Components.Abilities.Add(player, &gc.Abilities{Vitality: gc.Ability{Base: 10}, Strength: gc.Ability{Base: 5}, Sensation: gc.Ability{Base: 5}})
	world.Components.HP.Add(player, &gc.HP{})
	armor := world.ECS.NewEntity()
	world.Components.Wearable.Add(armor, &gc.Wearable{EquipmentCategory: rawschema.EquipmentCategoryTORSO, EquipBonus: gc.EquipBonus{Vitality: 10}})

	MoveToEquip(world, armor, player, gc.SlotTorso)
	hp := world.Components.HP.Get(player)
	hp.Current = hp.Max
	assert.Equal(t, formula.CalcHP(20, 5, 5), hp.Max, "装備追加でHP.Maxが増加する")

	require.NoError(t, MoveToBackpack(world, armor, player))
	assert.Equal(t, gc.HP{Current: formula.CalcHP(10, 5, 5), Max: formula.CalcHP(10, 5, 5)}, *world.Components.HP.Get(player))
}

func TestRemoveItem_装備した物を消した直後にHPの上限が下がる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player := world.ECS.NewEntity()
	world.Components.Abilities.Add(player, &gc.Abilities{Vitality: gc.Ability{Base: 10}, Strength: gc.Ability{Base: 5}, Sensation: gc.Ability{Base: 5}})
	world.Components.HP.Add(player, &gc.HP{})
	armor := world.ECS.NewEntity()
	world.Components.Wearable.Add(armor, &gc.Wearable{EquipmentCategory: rawschema.EquipmentCategoryTORSO, EquipBonus: gc.EquipBonus{Vitality: 10}})
	MoveToEquip(world, armor, player, gc.SlotTorso)
	hp := world.Components.HP.Get(player)
	hp.Current = hp.Max

	RemoveItem(world, armor)

	assert.False(t, world.ECS.Alive(armor))
	assert.Equal(t, gc.HP{Current: formula.CalcHP(10, 5, 5), Max: formula.CalcHP(10, 5, 5)}, *world.Components.HP.Get(player))
}

func TestRefitOwner_装備が無ければスポーン時と同じHP上限になる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	enemy, err := SpawnEnemy(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "fireball")
	require.NoError(t, err)
	spawned := world.Components.HP.Get(enemy).Max

	refitOwner(world, enemy)

	assert.Equal(t, spawned, world.Components.HP.Get(enemy).Max)
}

func TestMoveToInstalled_モジュールの着脱で乗り物の燃料を上限で切り詰める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	vehicle, err := SpawnVehicle(world, "test_van", plane.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)
	module, err := SpawnBackpackItem(world, testutil.TestFuelModule, 1)
	require.NoError(t, err)

	// 装着で上限が伸びる。満タンだった現在値はそのまま
	MoveToInstalled(world, module, vehicle, 0)
	capacity, _ := query.EnergyCapacity(world, vehicle)
	assert.Equal(t, []gc.EnergyAmount{gc.EnergyAmount(vanFuelCapacity + 1500), gc.EnergyAmount(vanFuelCapacity)}, []gc.EnergyAmount{capacity, world.Components.EnergyStore.Get(vehicle).Amount})

	// 上限まで給油してから外すと、下がった上限まで切り詰める
	world.Components.EnergyStore.Get(vehicle).Amount = gc.EnergyAmount(vanFuelCapacity + 1500)
	require.NoError(t, MoveToBackpack(world, module, player))
	assert.Equal(t, gc.EnergyAmount(vanFuelCapacity), world.Components.EnergyStore.Get(vehicle).Amount)
}

func TestRefitOwner_能力値と燃料タンクを両方持つ実体はどちらも合わせ直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	vehicle, err := SpawnVehicle(world, "test_van", plane.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)
	world.Components.Abilities.Add(vehicle, &gc.Abilities{Agility: gc.Ability{Base: 5}})
	world.Components.TurnBased.Add(vehicle, &gc.TurnBased{AP: gc.IntPool{Current: 999, Max: 999}})
	world.Components.EnergyStore.Get(vehicle).Amount = gc.EnergyAmount(vanFuelCapacity) + 100

	refitOwner(world, vehicle)

	assert.Equal(t, gc.IntPool{Current: 115, Max: 115}, world.Components.TurnBased.Get(vehicle).AP)
	assert.Equal(t, gc.EnergyAmount(vanFuelCapacity), world.Components.EnergyStore.Get(vehicle).Amount, "上限で切り詰める")
}

func TestRemoveItem_持ち主が先に消えた物も消せる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	owner := world.ECS.NewEntity()
	world.Components.Abilities.Add(owner, &gc.Abilities{})
	armor := world.ECS.NewEntity()
	world.Components.Wearable.Add(armor, &gc.Wearable{EquipmentCategory: rawschema.EquipmentCategoryTORSO})
	MoveToEquip(world, armor, owner, gc.SlotTorso)
	world.ECS.RemoveEntity(owner)

	RemoveItem(world, armor)

	assert.Equal(t, []bool{false, false}, []bool{world.ECS.Alive(owner), world.ECS.Alive(armor)})
}

func TestAbilitiesOf_拾ったステージを離れても装備の補正を数える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	first, second := gc.NewDungeonStage("テスト遺跡", 1), gc.NewDungeonStage("テスト遺跡", 2)
	query.GetDungeon(world).CurrentStage = first
	player := world.ECS.NewEntity()
	world.Components.Abilities.Add(player, &gc.Abilities{Agility: gc.Ability{Base: 5}})
	ring := world.ECS.NewEntity()
	world.Components.GridElement.Add(ring, &gc.GridElement{})
	world.Components.LocationOnField.Add(ring, &gc.LocationOnField{})
	world.Components.Wearable.Add(ring, &gc.Wearable{EquipmentCategory: rawschema.EquipmentCategoryJEWELRY, EquipBonus: gc.EquipBonus{Agility: 10}})
	stage.Bind(world, first)
	MoveToEquip(world, ring, player, gc.SlotJewelry)

	require.NoError(t, stage.SwapTo(world, second, func(w.World, gc.StageKey) error { return nil }))

	abils, _ := query.AbilitiesOf(world, player)
	assert.Equal(t, gc.AbilityValue{Base: 5, Modifier: 10}, abils.Agility)
}
