package systems

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/kijimaD/ruins/internal/world/stage"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnergyUseSystem_車体の暖房はキューブから引く(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		on       bool
		fuel     gc.EnergyAmount
		wantFuel gc.EnergyAmount
		wantOn   bool
	}{
		{"点けている暖房は1分に3使う", true, 100, 97, true},
		{"ちょうど足りる燃料なら使って尽きて消える", true, 3, 0, false},
		{"足りなければ残りを使い切って消える", true, 2, 0, false},
		{"消えている暖房は使わない", false, 100, 100, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
			require.NoError(t, err)
			heater, err := lifecycle.SpawnBackpackItem(world, "deployable_heater", 1)
			require.NoError(t, err)
			_, err = lifecycle.PlaceFacility(world, cube, heater, plane.Coord[consts.Tile]{X: 9, Y: 11})
			require.NoError(t, err)
			world.Components.Switch.Get(heater).On = tt.on
			world.Components.EnergyStore.Get(cube).Amount = tt.fuel

			require.NoError(t, (&EnergyUseSystem{}).Update(world))
			assert.Equal(t, []any{tt.wantFuel, tt.wantOn}, []any{world.Components.EnergyStore.Get(cube).Amount, query.IsSwitchedOn(world, heater)})
		})
	}
}

func TestEnergyUseSystem_分の切れ目のターンにだけ引く(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		turn consts.Turn
		want gc.EnergyAmount
	}{
		{"分の切れ目のターンは引く", consts.Minute, 1499},
		{"分の途中のターンは引かない", consts.Minute + 1, 1500},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			lantern, err := lifecycle.SpawnFieldItem(world, "hand_lantern", 3, 4, 1)
			require.NoError(t, err)
			world.Components.Switch.Get(lantern).On = true
			query.GetGameTime(world).TotalTurns = tt.turn

			require.NoError(t, (&EnergyUseSystem{}).Update(world))
			assert.Equal(t, tt.want, world.Components.EnergyStore.Get(lantern).Amount)
		})
	}
}

func TestEnergyUseSystem_持ち物と床の物と炉が同じ決まりで引く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	carriedOn, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	world.Components.Switch.Get(carriedOn).On = true
	carriedOff, err := lifecycle.SpawnBackpackItem(world, "flashlight", 1)
	require.NoError(t, err)
	floorOn, err := lifecycle.SpawnFieldItem(world, "torch", 3, 4, 1)
	require.NoError(t, err)
	world.Components.Switch.Get(floorOn).On = true
	hearth, err := lifecycle.SpawnProp(world, "fireplace", 8, 8)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(hearth).Amount = 10
	world.Components.Switch.Get(hearth).On = true
	require.True(t, query.CarriedBy(world, carriedOn, player))

	require.NoError(t, (&EnergyUseSystem{}).Update(world))
	assert.Equal(t, []gc.EnergyAmount{1499, 1000, 599, 9}, []gc.EnergyAmount{
		world.Components.EnergyStore.Get(carriedOn).Amount,
		world.Components.EnergyStore.Get(carriedOff).Amount,
		world.Components.EnergyStore.Get(floorOn).Amount,
		world.Components.EnergyStore.Get(hearth).Amount,
	}, "点けた物だけが自分から毎分1引く")
}

func TestEnergyUseSystem_収納の中の物は引かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	storage, err := lifecycle.SpawnProp(world, "wood_chest", 3, 3)
	require.NoError(t, err)
	lantern, err := lifecycle.SpawnStorageItem(world, "hand_lantern", 1, storage)
	require.NoError(t, err)
	world.Components.Switch.Get(lantern).On = true

	require.NoError(t, (&EnergyUseSystem{}).Update(world))
	assert.Equal(t, []any{gc.EnergyAmount(1500), true, false}, []any{
		world.Components.EnergyStore.Get(lantern).Amount,
		query.IsSwitchedOn(world, lantern),
		query.IsWorking(world, lantern),
	}, "収納の中では点いたまま働かず、取り出すとまた働く")
}

func TestEnergyUseSystem_持っている灯りが尽きるとスイッチが切れて空で残る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	world.Components.Switch.Get(lantern).On = true
	world.Components.EnergyStore.Get(lantern).Amount = 1

	require.NoError(t, (&EnergyUseSystem{}).Update(world))
	assert.Equal(t, []any{true, gc.EnergyAmount(0), false}, []any{
		world.ECS.Alive(lantern),
		world.Components.EnergyStore.Get(lantern).Amount,
		query.IsSwitchedOn(world, lantern),
	})
	assert.Equal(t, []string{query.T(world, "%s ran out.", "Hand Lantern")}, query.GetGameLog(world).GetHistory())
}

func TestEnergyUseSystem_炉は尽きてもスイッチが切れて残る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	hearth, err := lifecycle.SpawnProp(world, "brazier", 4, 4)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(hearth).Amount = 1
	world.Components.Switch.Get(hearth).On = true

	require.NoError(t, (&EnergyUseSystem{}).Update(world))
	assert.Equal(t, []any{true, false}, []any{world.ECS.Alive(hearth), query.IsSwitchedOn(world, hearth)})
	assert.Empty(t, query.GetGameLog(world).GetHistory(), "置いてある炉が尽きてもログを出さない")
}

func TestEnergyUseSystem_キューブが尽きると分け合う設備がすべて消える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	lamp, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	heater, err := lifecycle.SpawnBackpackItem(world, "deployable_heater", 1)
	require.NoError(t, err)
	require.Less(t, lamp.ID(), heater.ID())
	_, err = lifecycle.PlaceFacility(world, cube, heater, plane.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, lamp, plane.Coord[consts.Tile]{X: 8, Y: 12})
	require.NoError(t, err)
	world.Components.Switch.Get(lamp).On = true
	world.Components.Switch.Get(heater).On = true
	world.Components.EnergyStore.Get(cube).Amount = 3

	require.NoError(t, (&EnergyUseSystem{}).Update(world))
	assert.Equal(t, []any{gc.EnergyAmount(0), false, false}, []any{
		world.Components.EnergyStore.Get(cube).Amount,
		query.IsSwitchedOn(world, lamp),
		query.IsSwitchedOn(world, heater),
	}, "作業灯が1使い、ストーブが残りの2を使い切る")
	assert.Equal(t, []string{
		query.T(world, "%s went out because the cube is out of fuel.", "Work Lamp"),
		query.T(world, "%s went out because the cube is out of fuel.", "Space Heater"),
	}, query.GetGameLog(world).GetHistory())
}

func TestEnergyUseSystem_車体から外れた設備は消して外れたとログに出す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	lamp, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, lamp, plane.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	world.Components.Switch.Get(lamp).On = true
	world.Components.GridElement.Get(lamp).Coord = plane.Coord[consts.Tile]{X: 30, Y: 30}

	require.NoError(t, (&EnergyUseSystem{}).Update(world))
	assert.False(t, query.IsSwitchedOn(world, lamp))
	assert.Equal(t, []string{query.T(world, "%s went out because it is off the cube body.", "Work Lamp")}, query.GetGameLog(world).GetHistory())
}

func TestPassTurnEnd_EnergyUseSystemが点けた物から引く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	lamp, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, lamp, plane.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	world.Components.Switch.Get(lamp).On = true
	before := world.Components.EnergyStore.Get(cube).Amount

	world.Schedule, world.Drawing, err = NewSchedule(world)
	require.NoError(t, err)

	require.NoError(t, world.Schedule.Run(world, w.PassTurnEnd))
	assert.Equal(t, before-1, world.Components.EnergyStore.Get(cube).Amount)
}

func TestCollectLitLights_車体の作業灯は点けている間だけ照らす(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	for _, stack := range query.BackpackStacks(world, player) {
		lifecycle.SwitchOff(world, stack.Rep)
	}
	cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	lamp, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, lamp, plane.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)

	assert.Empty(t, collectLitLights(world), "消えている間は照らさない")
	world.Components.Switch.Get(lamp).On = true
	lights := collectLitLights(world)
	require.Len(t, lights, 1)
	assert.Equal(t, []any{plane.Coord[consts.Tile]{X: 9, Y: 11}, consts.Tile(4)}, []any{lights[0].pos.Coord, lights[0].light.Radius})
}

func TestCollectLitLights_車体のマスに落ちたアイテムの設備は点けてもキューブから引かず照らさない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	for _, stack := range query.BackpackStacks(world, player) {
		lifecycle.SwitchOff(world, stack.Rep)
	}
	cube, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	lamp, err := lifecycle.SpawnFieldItem(world, "deployable_lamp", 9, 11, 1)
	require.NoError(t, err)
	world.Components.Switch.Get(lamp).On = true
	before := world.Components.EnergyStore.Get(cube).Amount

	require.NoError(t, (&EnergyUseSystem{}).Update(world))
	assert.Equal(t, before, world.Components.EnergyStore.Get(cube).Amount)
	assert.Empty(t, collectLitLights(world))
}

func TestEnergyUseSystem_拾った灯りは拾ったステージを離れても持ち主のもとで減る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	first, second := gc.NewDungeonStage("テスト遺跡", 1), gc.NewDungeonStage("テスト遺跡", 2)
	query.GetDungeon(world).CurrentStage = first
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 3, Y: 3}, "ash")
	require.NoError(t, err)
	carried, err := lifecycle.SpawnFieldItem(world, "hand_lantern", 3, 3, 1)
	require.NoError(t, err)
	left, err := lifecycle.SpawnFieldItem(world, "hand_lantern", 4, 3, 1)
	require.NoError(t, err)
	stage.Bind(world, first)
	require.NoError(t, lifecycle.MoveToBackpack(world, carried, player))
	require.NoError(t, stage.SwapTo(world, second, func(w.World, gc.StageKey) error { return nil }))
	require.True(t, world.Components.Suspended.Has(carried), "持ち物が拾ったステージと一緒に退避された状態で確かめる")
	for _, e := range []ecs.Entity{carried, left} {
		require.True(t, world.Components.Switch.Has(e))
		world.Components.Switch.Get(e).On = true
		require.True(t, world.Components.EnergyStore.Has(e))
	}
	require.True(t, world.Components.EnergyConsumer.Has(carried))
	perMinute := world.Components.EnergyConsumer.Get(carried).PerMinute
	before := world.Components.EnergyStore.Get(carried).Amount
	require.Greater(t, before, perMinute, "1分で尽きない量から減らす")
	require.Equal(t, before, world.Components.EnergyStore.Get(left).Amount, "2つが同じ量から始まる状態で比べる")
	query.GetGameTime(world).TotalTurns = consts.Minute

	require.NoError(t, (&EnergyUseSystem{}).Update(world))
	assert.Equal(t, []gc.EnergyAmount{before - perMinute, before}, []gc.EnergyAmount{
		world.Components.EnergyStore.Get(carried).Amount,
		world.Components.EnergyStore.Get(left).Amount,
	}, "持っている灯りは1分の分だけ減り、前のステージの床に残した灯りは減らない")
}
