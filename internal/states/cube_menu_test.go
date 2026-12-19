package states

import (
	"testing"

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

func TestNewCubeMenuState_立ち位置と運転の状態で項目を絞る(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	parkedTail := func(world w.World) []string {
		return []string{
			query.T(world, "Module"),
			query.T(world, "Facility"),
			query.T(world, "Info"),
			query.T(world, "Close"),
		}
	}

	t.Run("操縦盤の上なら運転するを出す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, center, "ash")
		require.NoError(t, err)
		cube, err := lifecycle.SpawnCube(world, "cube", center)
		require.NoError(t, err)

		assert.Equal(t, append([]string{query.T(world, "Drive")}, parkedTail(world)...), cubeMenuLabels(t, world, cube))
	})

	t.Run("操縦盤の隣からは運転するを出さない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, center.Add(plane.Coord[consts.Tile]{X: 1}), "ash")
		require.NoError(t, err)
		cube, err := lifecycle.SpawnCube(world, "cube", center)
		require.NoError(t, err)

		assert.Equal(t, parkedTail(world), cubeMenuLabels(t, world, cube))
	})

	t.Run("他のキューブを運転している間は運転するを出さない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, center, "ash")
		require.NoError(t, err)
		cube, err := lifecycle.SpawnCube(world, "cube", center)
		require.NoError(t, err)
		other, err := lifecycle.SpawnCube(world, "cube", plane.Coord[consts.Tile]{X: 20, Y: 10})
		require.NoError(t, err)
		lifecycle.StartDriving(world, other)

		assert.Equal(t, parkedTail(world), cubeMenuLabels(t, world, cube))
	})

	t.Run("運転している間は運転をやめるだけを出す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, center, "ash")
		require.NoError(t, err)
		cube, err := lifecycle.SpawnCube(world, "cube", center)
		require.NoError(t, err)
		lifecycle.StartDriving(world, cube)

		assert.Equal(t, []string{query.T(world, "Stop driving"), query.T(world, "Close")}, cubeMenuLabels(t, world, cube))
	})
}

func TestNewCubeMenuState_運転するとやめるで停めた印を付け外しし閉じる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	_, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	cube, err := lifecycle.SpawnCube(world, "cube", center)
	require.NoError(t, err)
	run := func(label string) es.TransType {
		st, err := NewCubeMenuState(cube)
		require.NoError(t, err)
		menu, ok := st.(*ChoiceMenuState)
		require.True(t, ok)
		_, choices := menu.provide(world)
		for _, c := range choices {
			if c.Label == label {
				trans, err := c.Run(world)
				require.NoError(t, err)
				return trans.Type
			}
		}
		require.Failf(t, "項目が無い", "%s", label)
		return es.TransNone
	}

	trans := make([]es.TransType, 0, 2)
	parked := make([]bool, 0, 2)
	trans = append(trans, run(query.T(world, "Drive")))
	parked = append(parked, world.Components.Deployed.Has(cube))
	trans = append(trans, run(query.T(world, "Stop driving")))
	parked = append(parked, world.Components.Deployed.Has(cube))

	assert.Equal(t, []bool{false, true}, parked)
	assert.Equal(t, []es.TransType{es.TransPop, es.TransPop}, trans, "どちらもメニューを閉じる")
	assert.Equal(t, center, world.Components.GridElement.Get(cube).Coord, "始めてもやめても車体は動かない")
}
