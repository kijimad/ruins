package activity

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestToggleBehavior_持っている物のスイッチを点け消しする(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	world.Components.StatsChanged.Remove(player)

	_, err = Execute(NewToggleActivity(lantern), player, world)
	require.NoError(t, err)
	assert.Equal(t, []bool{true, true}, []bool{query.IsSwitchedOn(world, lantern), world.Components.StatsChanged.Has(player)}, "点けると持ち主に灯りを写し直させる")

	_, err = Execute(NewToggleActivity(lantern), player, world)
	require.NoError(t, err)
	assert.False(t, query.IsSwitchedOn(world, lantern))
	assert.Equal(t, []string{
		query.T(world, "You switched on %s.", "Hand Lantern"),
		query.T(world, "You switched off %s.", "Hand Lantern"),
	}, query.GetGameLog(world).GetHistory())
}

func TestToggleBehavior_Validate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		spawn   func(world w.World) (ecs.Entity, error)
		wantErr error
	}{
		{"自分が持っている灯り", func(world w.World) (ecs.Entity, error) {
			return lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
		}, nil},
		{"隣の炉", func(world w.World) (ecs.Entity, error) {
			return lifecycle.SpawnProp(world, "brazier", 6, 6)
		}, nil},
		{"足元の灯り", func(world w.World) (ecs.Entity, error) {
			return lifecycle.SpawnFieldItem(world, "hand_lantern", 5, 5, 1)
		}, nil},
		{"ほかの人が持っている灯り", func(world w.World) (ecs.Entity, error) {
			lantern, err := lifecycle.SpawnFieldItem(world, "hand_lantern", 20, 20, 1)
			if err != nil {
				return lantern, err
			}
			return lantern, lifecycle.MoveToBackpack(world, lantern, world.ECS.NewEntity())
		}, errToggleOutOfReach},
		{"2マス離れた炉", func(world w.World) (ecs.Entity, error) {
			return lifecycle.SpawnProp(world, "brazier", 7, 5)
		}, errToggleOutOfReach},
		{"スイッチの無い置物", func(world w.World) (ecs.Entity, error) {
			return lifecycle.SpawnProp(world, "burning_wreck", 4, 4)
		}, errToggleNoSwitch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			target, err := tt.spawn(world)
			require.NoError(t, err)

			assert.ErrorIs(t, (&ToggleBehavior{}).Validate(NewToggleActivity(target), player, world), tt.wantErr)
		})
	}
}

func TestToggleBehavior_残りが無ければ点かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	lantern, err := lifecycle.SpawnBackpackItem(world, "hand_lantern", 1)
	require.NoError(t, err)
	world.Components.EnergyStore.Get(lantern).Amount = 0

	_, err = Execute(NewToggleActivity(lantern), player, world)
	require.NoError(t, err)
	assert.False(t, query.IsSwitchedOn(world, lantern))
	assert.Equal(t, []string{query.T(world, "%s has no fuel.", "Hand Lantern")}, query.GetGameLog(world).GetHistory())
}

func TestToggleBehavior_火種の要る炉は火種を使って点ける(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		starter  string
		count    int
		wantOn   bool
		wantLog  i18n.Msgid
		wantLeft int
	}{
		{name: "火種が無ければ点かない", wantOn: false, wantLog: "You need a fire starter to light %s."},
		{name: "マッチは1本使う", starter: "matches", count: 2, wantOn: true, wantLog: "You switched on %s.", wantLeft: 1},
		{name: "ライターは着火の量の油を使う", starter: "lighter", count: 1, wantOn: true, wantLog: "You switched on %s.", wantLeft: 300 - int(query.IgniteEnergyCost)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t, testutil.WithUI())
			player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			for _, stack := range query.BackpackStacks(world, player) {
				if world.Components.FireStarter.Has(stack.Rep) {
					lifecycle.MoveUnitsToField(world, stack.Rep, stack.Count, consts.Coord[consts.Tile]{X: 30, Y: 30}, player)
				}
			}
			hearth, err := lifecycle.SpawnProp(world, "brazier", 6, 5)
			require.NoError(t, err)
			world.Components.EnergyStore.Get(hearth).Amount = 10
			var starter ecs.Entity
			if tt.starter != "" {
				starter, err = lifecycle.SpawnBackpackItem(world, tt.starter, tt.count)
				require.NoError(t, err)
			}

			_, err = Execute(NewToggleActivity(hearth), player, world)
			require.NoError(t, err)
			assert.Equal(t, tt.wantOn, query.IsSwitchedOn(world, hearth))
			assert.Equal(t, []string{query.T(world, tt.wantLog, "Brazier")}, query.GetGameLog(world).GetHistory())
			switch tt.starter {
			case "matches":
				assert.Equal(t, tt.wantLeft, query.GetEntityCount(world, query.StackMembers(world, starter)[0]))
			case "lighter":
				assert.Equal(t, tt.wantLeft, int(world.Components.EnergyStore.Get(starter).Amount))
			}
		})
	}
}

func TestToggleBehavior_車体に置いた設備は隣から点け消しし持ち物の設備はキューブから引けない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	placed, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, placed, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	carried, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)

	_, err = Execute(NewToggleActivity(placed), player, world)
	require.NoError(t, err)
	_, err = Execute(NewToggleActivity(carried), player, world)
	require.NoError(t, err)
	assert.Equal(t, []bool{true, false}, []bool{query.IsSwitchedOn(world, placed), query.IsSwitchedOn(world, carried)})
	assert.Equal(t, query.T(world, "%s is not on a cube body.", "Work Lamp"), query.GetGameLog(world).GetRecentEntries(1)[0].Text())
}

func TestExecuteInteraction_Toggle_運転中は設備を点け消しできない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 10, Y: 10}, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, consts.Coord[consts.Tile]{X: 10, Y: 10})
	require.NoError(t, err)
	lamp, err := lifecycle.SpawnBackpackItem(world, "deployable_lamp", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, cube, lamp, consts.Coord[consts.Tile]{X: 9, Y: 11})
	require.NoError(t, err)
	lifecycle.StartDriving(world, cube)

	res, err := ExecuteInteraction(player, lamp, gc.InteractionToggle, world)
	require.NoError(t, err)
	assert.Equal(t, []bool{false, false}, []bool{res.Success, query.IsSwitchedOn(world, lamp)})
	assert.Equal(t, query.T(world, "You cannot use facilities while driving."), query.GetGameLog(world).GetRecentEntries(1)[0].Text())
}
