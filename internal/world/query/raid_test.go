package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpawnerAppearsAt(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		turn consts.Turn
		want bool
	}{
		{"5日目の夜明け", gc.StartTurnAt(5, gc.TimeDawn), true},
		{"10日目の夜明け", gc.StartTurnAt(10, gc.TimeDawn), true},
		{"5日目の夜明けの次のターン", gc.StartTurnAt(5, gc.TimeDawn) + 1, false},
		{"4日目の夜明け", gc.StartTurnAt(4, gc.TimeDawn), false},
		{"1日目の夜明け", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, query.SpawnerAppearsAt(tt.turn))
		})
	}
}

func TestNextSpawnerAppearTurn(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		turn consts.Turn
		want consts.Turn
	}{
		{"1日目からは5日目の夜明け", 0, gc.StartTurnAt(5, gc.TimeDawn)},
		{"4日目の夜からは5日目の夜明け", gc.StartTurnAt(5, gc.TimeDawn) - 1, gc.StartTurnAt(5, gc.TimeDawn)},
		{"5日目の夜明けちょうどからは10日目の夜明け", gc.StartTurnAt(5, gc.TimeDawn), gc.StartTurnAt(10, gc.TimeDawn)},
		{"5日目の昼からは10日目の夜明け", gc.StartTurnAt(5, gc.TimeDay), gc.StartTurnAt(10, gc.TimeDawn)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := query.NextSpawnerAppearTurn(tt.turn)
			assert.Equal(t, tt.want, got)
			assert.True(t, query.SpawnerAppearsAt(got), "返すターンでスポナーが現れる")
		})
	}
}

func TestFirstRaidTurn(t *testing.T) {
	t.Parallel()
	assert.Equal(t, gc.StartTurnAt(7, gc.TimeNight), query.FirstRaidTurn(gc.StartTurnAt(5, gc.TimeDawn)), "5日目に現れたら7日目の夜")
	assert.Equal(t, gc.StartTurnAt(12, gc.TimeNight), query.FirstRaidTurn(gc.StartTurnAt(10, gc.TimeDawn)), "10日目に現れたら12日目の夜")
	assert.Equal(t, gc.StartTurnAt(12, gc.TimeNight), query.FirstRaidTurn(gc.StartTurnAt(5, gc.TimeDawn))+query.SpawnerRaidEvery, "2回目の襲撃も5で割って2余る日の夜になる")
}

func TestSameDay(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		a, b consts.Turn
		want bool
	}{
		{"同じ日の夜明けと夜", gc.StartTurnAt(7, gc.TimeDawn), gc.StartTurnAt(7, gc.TimeNight), true},
		{"前の日の最後のターンと夜明け", gc.StartTurnAt(7, gc.TimeDawn) - 1, gc.StartTurnAt(7, gc.TimeDawn), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, query.SameDay(tt.a, tt.b))
		})
	}
}

func TestNextRaidTurn(t *testing.T) {
	t.Parallel()

	t.Run("一番近いスポナーの襲撃の時を返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		query.GetGameTime(world).TotalTurns = gc.StartTurnAt(10, gc.TimeDawn)
		_, err := lifecycle.SpawnProp(world, "enemy_spawner", 5, 5)
		require.NoError(t, err)
		query.GetGameTime(world).TotalTurns = gc.StartTurnAt(5, gc.TimeDawn)
		_, err = lifecycle.SpawnProp(world, "enemy_spawner", 9, 9)
		require.NoError(t, err)
		next, ok := query.NextRaidTurn(world, 0)
		require.True(t, ok)
		assert.Equal(t, gc.StartTurnAt(7, gc.TimeNight), next)
	})

	t.Run("次の襲撃の時が過ぎていれば今より後の周期の時を返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		query.GetGameTime(world).TotalTurns = gc.StartTurnAt(5, gc.TimeDawn)
		_, err := lifecycle.SpawnProp(world, "enemy_spawner", 5, 5)
		require.NoError(t, err)
		next, ok := query.NextRaidTurn(world, gc.StartTurnAt(8, gc.TimeDawn))
		require.True(t, ok)
		assert.Equal(t, gc.StartTurnAt(12, gc.TimeNight), next)
	})

	t.Run("スポナーが無ければ偽", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, ok := query.NextRaidTurn(world, 0)
		assert.False(t, ok)
	})
}

func TestNests(t *testing.T) {
	t.Parallel()
	at := func(x, y int) plane.Coord[consts.Tile] {
		return plane.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}
	}

	t.Run("壊れていないスポナーの位置を返し、壊れたスポナーは除く", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnProp(world, "enemy_spawner", 5, 5)
		require.NoError(t, err)
		broken, err := lifecycle.SpawnProp(world, "enemy_spawner", 9, 9)
		require.NoError(t, err)
		world.Components.Dead.Add(broken, &gc.Dead{})

		got := query.Nests(world)

		assert.Equal(t, []query.Nest{{Tile: at(5, 5), Facility: "nest"}}, got)
	})

	t.Run("退避中のステージのスポナーは除く", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnProp(world, "enemy_spawner", 5, 5)
		require.NoError(t, err)
		suspended, err := lifecycle.SpawnProp(world, "enemy_spawner", 9, 9)
		require.NoError(t, err)
		world.Components.Suspended.Add(suspended, &gc.Suspended{})

		assert.Equal(t, []query.Nest{{Tile: at(5, 5), Facility: "nest"}}, query.Nests(world))
	})

	t.Run("スポナーが無ければ空", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		assert.Empty(t, query.Nests(world))
	})
}

func TestRaidTargets(t *testing.T) {
	t.Parallel()
	at := func(x, y int) plane.Coord[consts.Tile] {
		return plane.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}
	}

	t.Run("乗り物があってもプレイヤーを的にする", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
		require.NoError(t, err)
		_, err = lifecycle.SpawnVehicle(world, "test_van", at(10, 10))
		require.NoError(t, err)
		assert.Equal(t, []plane.Coord[consts.Tile]{at(5, 5)}, query.RaidTargets(world))
	})

	t.Run("プレイヤーがいなければ空", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		assert.Empty(t, query.RaidTargets(world))
	})
}
