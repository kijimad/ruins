package states

import (
	"testing"

	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// cubeMenuLabels はキューブメニューに今並ぶ項目のラベルを返す
func cubeMenuLabels(t *testing.T, world w.World, cube ecs.Entity) []string {
	t.Helper()
	st, err := NewCubeMenuState(cube)
	require.NoError(t, err)
	menu, ok := st.(*ChoiceMenuState)
	require.True(t, ok, "キューブメニューは ChoiceMenu ベース")
	_, choices := menu.provide(world)
	labels := make([]string, len(choices))
	for i, c := range choices {
		labels[i] = c.Label
	}
	return labels
}

func TestNewCubeMenuState_モジュールと設備と情報を並べ運転は出さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	_, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, "cube", center)
	require.NoError(t, err)

	assert.Equal(t, []string{
		query.T(world, "Module"),
		query.T(world, "Facility"),
		query.T(world, "Info"),
		query.T(world, "Close"),
	}, cubeMenuLabels(t, world, cube))
}

func TestGetInteractionActions_車体からメニューを操縦盤から運転を出す(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	labels := func(world w.World) []string {
		actions := GetInteractionActions(world)
		out := make([]string, 0, len(actions))
		for _, a := range actions {
			out = append(out, a.Label)
		}
		return out
	}
	tests := []struct {
		name  string
		at    plane.Coord[consts.Tile]
		setup func(world w.World, cube ecs.Entity)
		want  []string
	}{
		{name: "操縦盤の上ならメニューと運転するを出す", at: center, setup: func(w.World, ecs.Entity) {}, want: []string{"Open cube menu", "Drive"}},
		{name: "操縦盤でない車体のマスならメニューだけを出す", at: center.Add(plane.Coord[consts.Tile]{X: -2, Y: 3}), setup: func(w.World, ecs.Entity) {}, want: []string{"Open cube menu"}},
		{name: "車体の外の隣からは出さない", at: center.Add(plane.Coord[consts.Tile]{X: 1}), setup: func(w.World, ecs.Entity) {}, want: []string{}},
		{name: "運転している間は運転をやめるだけを出す", at: center, setup: func(world w.World, cube ecs.Entity) {
			lifecycle.StartDriving(world, cube)
		}, want: []string{"Stop driving"}},
		{name: "他のキューブを運転している間は運転するを出さない", at: center, setup: func(world w.World, _ ecs.Entity) {
			other, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 30, Y: 10})
			require.NoError(t, err)
			lifecycle.StartDriving(world, other)
		}, want: []string{"Open cube menu"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, tt.at, "ash")
			require.NoError(t, err)
			cube, err := lifecycle.SpawnCube(world, "cube", center)
			require.NoError(t, err)
			tt.setup(world, cube)

			assert.Equal(t, tt.want, labels(world))
		})
	}
}

func TestExecuteInteraction_運転するとやめるで停めた印を付け外しする(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	player, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, "cube", center)
	require.NoError(t, err)

	parked := make([]bool, 0, 2)
	for range 2 {
		_, err := activity.ExecuteInteraction(player, cube, gc.InteractionDrive, world)
		require.NoError(t, err)
		parked = append(parked, world.Components.Deployed.Has(cube))
	}

	assert.Equal(t, []bool{false, true}, parked)
	assert.Equal(t, center, world.Components.GridElement.Get(cube).Coord, "始めてもやめても車体は動かない")
}
