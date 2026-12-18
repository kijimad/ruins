package systems

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/formula"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStatsChangedSystem_APClamp(t *testing.T) {
	t.Parallel()

	t.Run("現在APが最大APを超えている場合は切り詰められる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// プレイヤーを作成
		player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
		require.NoError(t, err)

		// 現在APを非常に高い値に設定（通常ではありえない値）
		turnBased := world.Components.TurnBased.Get(player)
		turnBased.AP.Current = 9999
		turnBased.AP.Max = 9999

		// StatsChangedフラグを立てる
		// SpawnPlayer が初期装備でStatsChangedを立てるので、冪等に設定する
		require.NoError(t, gc.Upsert(world.ECS, world.Components.StatsChanged, player, &gc.StatsChanged{}))

		// システム実行
		sys := &StatsChangedSystem{}
		require.NoError(t, sys.Update(world))

		// APが正しく切り詰められていることを確認
		turnBased = world.Components.TurnBased.Get(player)
		assert.Equal(t, turnBased.AP.Max, turnBased.AP.Current, "現在APは最大APに切り詰められるべき")
		assert.Less(t, turnBased.AP.Current, 9999, "APが正しく再計算されるべき")
	})
}

// TestStatsChangedSystem_持っている光源をプレイヤーへ転写する は携行光源の中核を固定する。
// 持っている点いた松明の半径がプレイヤーの LightSource に写り、消すか手放すと消灯する。
func TestStatsChangedSystem_持っている光源をプレイヤーへ転写する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	sys := &StatsChangedSystem{}

	// 最初の松明は点いて渡るので照らす
	require.NoError(t, sys.Update(world))
	require.True(t, world.Components.LightSource.Has(player))
	ls := world.Components.LightSource.Get(player)
	assert.Equal(t, []any{true, 6}, []any{ls.Enabled, int(ls.Radius)}, "点いた松明の半径がプレイヤーへ写る")

	var torch ecs.Entity
	for _, stack := range query.BackpackStacks(world, player) {
		if world.Components.LightSource.Has(stack.Rep) {
			torch = stack.Rep
		}
	}
	require.NotEqual(t, ecs.Entity{}, torch)
	lifecycle.SwitchOff(world, torch)
	require.NoError(t, sys.Update(world))
	assert.False(t, world.Components.LightSource.Get(player).Enabled, "消すと消灯する")

	world.Components.Switch.Get(torch).On = true
	lifecycle.MoveUnitsToField(world, torch, 1, plane.Coord[consts.Tile]{X: 5, Y: 5}, player)
	require.NoError(t, sys.Update(world))
	assert.False(t, world.Components.LightSource.Get(player).Enabled, "点いたまま手放しても消灯する")
}

func TestStatsChangedSystem_装備が無ければスポーン時と同じHP上限になる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "fireball")
	require.NoError(t, err)
	var equipped []ecs.Entity
	eq := ecs.NewFilter1[gc.LocationEquipped](world.ECS).Query()
	for eq.Next() {
		if eq.Get().Owner == enemy {
			equipped = append(equipped, eq.Entity())
		}
	}
	require.Empty(t, equipped)
	abils := world.Components.Abilities.Get(enemy)
	require.Positive(t, abils.Vitality.Total)
	require.Positive(t, abils.Strength.Total)
	require.Positive(t, abils.Sensation.Total)
	spawned := world.Components.HP.Get(enemy).Max

	require.NoError(t, gc.Upsert(world.ECS, world.Components.StatsChanged, enemy, &gc.StatsChanged{}))
	sys := &StatsChangedSystem{}
	require.NoError(t, sys.Update(world))

	assert.Equal(t, spawned, world.Components.HP.Get(enemy).Max)
}

func TestStatsChangedAPRecalculation(t *testing.T) {
	t.Parallel()

	t.Run("装備変更でAPが再計算される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// プレイヤーを作成
		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		world.Components.Abilities.Add(player, &gc.Abilities{
			Vitality:  gc.Ability{Base: 10, Total: 10},
			Strength:  gc.Ability{Base: 5, Total: 5},
			Sensation: gc.Ability{Base: 5, Total: 5},
			Dexterity: gc.Ability{Base: 5, Total: 5},
			Agility:   gc.Ability{Base: 5, Total: 5},
			Defense:   gc.Ability{Base: 0, Total: 0},
		})

		// 初期APを計算
		// AP = 100 + (素早さ * 3) + (器用さ * 1) = 100 + (5*3) + 5 = 120
		initialAP := query.CalculateMaxActionPoints(world, player)

		world.Components.HP.Add(player, &gc.HP{Current: 100, Max: 100})
		world.Components.WeightCapacity.Add(player, &gc.WeightCapacity{})
		world.Components.TurnBased.Add(player, &gc.TurnBased{
			AP: gc.IntPool{Current: initialAP, Max: initialAP},
		})

		// 素早さを上げる装備を作成
		equipment := world.ECS.NewEntity()
		world.Components.Name.Add(equipment, &gc.Name{Name: "素早さの指輪"})
		world.Components.Wearable.Add(equipment, &gc.Wearable{
			EquipmentCategory: rawschema.EquipmentCategoryJEWELRY,
			EquipBonus: gc.EquipBonus{
				Agility: 10, // 素早さ+10
			},
		})

		// 装備を装着（StatsChangedフラグが立つ）
		lifecycle.MoveToEquip(world, equipment, player, gc.SlotJewelry)

		// StatsChangedSystemを実行
		sys := &StatsChangedSystem{}
		require.NoError(t, sys.Update(world))

		// APが再計算されていることを確認
		turnBased := world.Components.TurnBased.Get(player)
		assert.Greater(t, turnBased.AP.Max, initialAP, "装備追加でAP.Maxが増加するべき")

		// 装備を外す（StatsChangedフラグが再度立つ）
		require.NoError(t, lifecycle.MoveToBackpack(world, equipment, player))

		// StatsChangedフラグが立っているか確認
		require.True(t, world.Components.StatsChanged.Has(player), "装備を外した後、StatsChangedフラグが立っているべき")

		// StatsChangedSystemを実行
		require.NoError(t, sys.Update(world))

		// StatsChangedフラグが削除されたか確認
		assert.False(t, world.Components.StatsChanged.Has(player), "StatsChangedSystemの実行後、フラグが削除されるべき")

		// APが元に戻っていることを確認
		turnBased = world.Components.TurnBased.Get(player)
		abils := world.Components.Abilities.Get(player)
		t.Logf("装備削除後: Agility.Total=%d, AP.Max=%d, 期待AP=%d", abils.Agility.Total, turnBased.AP.Max, initialAP)
		assert.Equal(t, initialAP, turnBased.AP.Max, "装備削除でAP.Maxが元に戻るべき")
	})

	t.Run("装備変更でHPも再計算される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		// プレイヤーを作成
		player := world.ECS.NewEntity()
		world.Components.Player.Add(player, &gc.Player{})
		abils := &gc.Abilities{
			Vitality:  gc.Ability{Base: 10, Total: 10},
			Strength:  gc.Ability{Base: 5, Total: 5},
			Sensation: gc.Ability{Base: 5, Total: 5},
			Dexterity: gc.Ability{Base: 5, Total: 5},
			Agility:   gc.Ability{Base: 5, Total: 5},
			Defense:   gc.Ability{Base: 0, Total: 0},
		}
		world.Components.Abilities.Add(player, abils)

		initialHP := formula.CalcHP(abils.Vitality.Total, abils.Strength.Total, abils.Sensation.Total)

		world.Components.HP.Add(player, &gc.HP{Current: initialHP, Max: initialHP})
		world.Components.WeightCapacity.Add(player, &gc.WeightCapacity{})
		world.Components.TurnBased.Add(player, &gc.TurnBased{
			AP: gc.IntPool{Current: 100, Max: 100},
		})

		// 体力を上げる装備を作成
		equipment := world.ECS.NewEntity()
		world.Components.Name.Add(equipment, &gc.Name{Name: "体力の鎧"})
		world.Components.Wearable.Add(equipment, &gc.Wearable{
			EquipmentCategory: rawschema.EquipmentCategoryTORSO,
			EquipBonus: gc.EquipBonus{
				Vitality: 10, // 体力+10
			},
		})

		// 装備を装着
		lifecycle.MoveToEquip(world, equipment, player, gc.SlotTorso)

		// StatsChangedSystemを実行
		sys := &StatsChangedSystem{}
		err := sys.Update(world)
		require.NoError(t, err)

		hp := world.Components.HP.Get(player)
		assert.Greater(t, hp.Max, initialHP, "装備追加でHP.Maxが増加するべき")
	})

}

func TestStatsChangedSystem_同アーキタイプ複数体でHPを取り違えない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// 同一コンポーネント構成のエンティティを並べる。WeightCapacity を持つので Update が
	// WeightDirty を Add し、アーキタイプ移動の構造変更が起きる。構造変更後に
	// abils を読むと別エンティティの値を拾いうるため、各自の Vitality で HP が
	// 決まることを固定する
	mk := func(vit int) ecs.Entity {
		e := world.ECS.NewEntity()
		world.Components.Abilities.Add(e, &gc.Abilities{Vitality: gc.Ability{Base: vit, Total: vit}})
		world.Components.Skills.Add(e, gc.NewSkills())
		world.Components.HP.Add(e, &gc.HP{Current: 1, Max: 1})
		world.Components.WeightCapacity.Add(e, &gc.WeightCapacity{})
		world.Components.StatsChanged.Add(e, &gc.StatsChanged{})
		return e
	}
	e1 := mk(10)
	e2 := mk(20)

	sys := &StatsChangedSystem{}
	require.NoError(t, sys.Update(world))

	assert.Equal(t, formula.CalcHP(10, 0, 0), world.Components.HP.Get(e1).Max, "e1 は自分の Vitality で HP が決まる")
	assert.Equal(t, formula.CalcHP(20, 0, 0), world.Components.HP.Get(e2).Max, "e2 は自分の Vitality で HP が決まる")
}

func TestStatsChangedSystem_モジュールの着脱でキューブの燃料タンクの上限を計算し直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, plane.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)
	module, err := lifecycle.SpawnBackpackItem(world, "cube_fuel_module", 1)
	require.NoError(t, err)
	sys := &StatsChangedSystem{}

	// 装着で上限が伸びる。満タンだった現在値はそのまま
	lifecycle.MoveToInstalled(world, module, cube, 0)
	require.NoError(t, sys.Update(world))
	capacity, _ := query.EnergyCapacity(world, cube)
	assert.Equal(t, []gc.EnergyAmount{gc.EnergyAmount(consts.CubeFuelCapacityBase + 1500), gc.EnergyAmount(consts.CubeFuelCapacityBase)}, []gc.EnergyAmount{capacity, world.Components.EnergyStore.Get(cube).Amount})
	assert.False(t, world.Components.StatsChanged.Has(cube), "処理後は印を外す")

	// 上限まで給油してから外すと、下がった上限まで切り詰める
	world.Components.EnergyStore.Get(cube).Amount = gc.EnergyAmount(consts.CubeFuelCapacityBase + 1500)
	require.NoError(t, lifecycle.MoveToBackpack(world, module, player))
	require.NoError(t, sys.Update(world))
	assert.Equal(t, gc.EnergyAmount(consts.CubeFuelCapacityBase), world.Components.EnergyStore.Get(cube).Amount)
}

func TestStatsChangedSystem_能力値と燃料タンクを両方持つ実体はどちらも計算し直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	cube, err := lifecycle.SpawnCube(world, plane.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)
	world.Components.Abilities.Add(cube, &gc.Abilities{Agility: gc.Ability{Base: 5}})
	world.Components.EnergyStore.Get(cube).Amount = gc.EnergyAmount(consts.CubeFuelCapacityBase) + 100
	world.Components.StatsChanged.Add(cube, &gc.StatsChanged{})

	require.NoError(t, (&StatsChangedSystem{}).Update(world))

	assert.Equal(t, 5, world.Components.Abilities.Get(cube).Agility.Total)
	assert.Equal(t, gc.EnergyAmount(consts.CubeFuelCapacityBase), world.Components.EnergyStore.Get(cube).Amount, "上限で切り詰める")
	assert.False(t, world.Components.StatsChanged.Has(cube))
}
