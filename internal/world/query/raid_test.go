package query_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dayTurn は1から数える日付 day のその日の中のターン offset を、経過ターンにする
func dayTurn(day int, offset consts.Turn) consts.Turn {
	return consts.Turn(day-1)*gc.TurnsPerDay + offset
}

// night はその日の中の夜の始まりのターン
const night = consts.Turn(gc.TimeNight) * gc.TurnsPerTimeOfDay

func TestSpawnerAppearsAt(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		turn consts.Turn
		want bool
	}{
		{"5日目の夜明け", dayTurn(5, 0), true},
		{"10日目の夜明け", dayTurn(10, 0), true},
		{"5日目の夜明けの次のターン", dayTurn(5, 1), false},
		{"4日目の夜明け", dayTurn(4, 0), false},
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
		{"1日目からは5日目の夜明け", 0, dayTurn(5, 0)},
		{"4日目の夜からは5日目の夜明け", dayTurn(4, gc.TurnsPerDay-1), dayTurn(5, 0)},
		{"5日目の夜明けちょうどからは10日目の夜明け", dayTurn(5, 0), dayTurn(10, 0)},
		{"5日目の昼からは10日目の夜明け", dayTurn(5, 2*gc.TurnsPerTimeOfDay), dayTurn(10, 0)},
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
	assert.Equal(t, dayTurn(7, night), query.FirstRaidTurn(dayTurn(5, 0)), "5日目に現れたら7日目の夜")
	assert.Equal(t, dayTurn(12, night), query.FirstRaidTurn(dayTurn(10, 0)), "10日目に現れたら12日目の夜")
	assert.Equal(t, dayTurn(12, night), query.FirstRaidTurn(dayTurn(5, 0))+query.SpawnerRaidEvery, "2回目の襲撃も5で割って2余る日の夜になる")
}

func TestSameDay(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		a, b consts.Turn
		want bool
	}{
		{"同じ日の夜明けと夜", dayTurn(7, 0), dayTurn(7, night), true},
		{"前の日の最後のターンと夜明け", dayTurn(6, gc.TurnsPerDay-1), dayTurn(7, 0), false},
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
		query.GetGameTime(world).TotalTurns = dayTurn(10, 0)
		_, err := lifecycle.SpawnProp(world, "enemy_spawner", 5, 5)
		require.NoError(t, err)
		query.GetGameTime(world).TotalTurns = dayTurn(5, 0)
		_, err = lifecycle.SpawnProp(world, "enemy_spawner", 9, 9)
		require.NoError(t, err)
		next, ok := query.NextRaidTurn(world, 0)
		require.True(t, ok)
		assert.Equal(t, dayTurn(7, night), next)
	})

	t.Run("次の襲撃の時が過ぎていれば今より後の周期の時を返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		query.GetGameTime(world).TotalTurns = dayTurn(5, 0)
		_, err := lifecycle.SpawnProp(world, "enemy_spawner", 5, 5)
		require.NoError(t, err)
		next, ok := query.NextRaidTurn(world, dayTurn(8, 0))
		require.True(t, ok)
		assert.Equal(t, dayTurn(12, night), next)
	})

	t.Run("スポナーが無ければ偽", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, ok := query.NextRaidTurn(world, 0)
		assert.False(t, ok)
	})
}

func TestSpawnerTiles(t *testing.T) {
	t.Parallel()
	at := func(x, y int) consts.Coord[consts.Tile] {
		return consts.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}
	}

	t.Run("壊れていないスポナーの位置を返し、壊れたスポナーは除く", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnProp(world, "enemy_spawner", 5, 5)
		require.NoError(t, err)
		broken, err := lifecycle.SpawnProp(world, "enemy_spawner", 9, 9)
		require.NoError(t, err)
		world.Components.Dead.Add(broken, &gc.Dead{})

		got := query.SpawnerTiles(world)

		assert.Equal(t, []consts.Coord[consts.Tile]{at(5, 5)}, got)
	})

	t.Run("退避中のステージのスポナーは除く", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnProp(world, "enemy_spawner", 5, 5)
		require.NoError(t, err)
		suspended, err := lifecycle.SpawnProp(world, "enemy_spawner", 9, 9)
		require.NoError(t, err)
		world.Components.Suspended.Add(suspended, &gc.Suspended{})

		assert.Equal(t, []consts.Coord[consts.Tile]{at(5, 5)}, query.SpawnerTiles(world))
	})

	t.Run("スポナーが無ければ空", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		assert.Empty(t, query.SpawnerTiles(world))
	})
}

func TestRaidTargets(t *testing.T) {
	t.Parallel()
	at := func(x, y int) consts.Coord[consts.Tile] {
		return consts.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}
	}

	t.Run("キューブは畳んでいても的にする", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
		require.NoError(t, err)
		_, err = lifecycle.SpawnCube(world, at(10, 10))
		require.NoError(t, err)
		assert.Equal(t, []consts.Coord[consts.Tile]{at(10, 10)}, query.RaidTargets(world))
	})

	t.Run("キューブが無ければプレイヤーを的にする", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, at(5, 5), "ash")
		require.NoError(t, err)
		assert.Equal(t, []consts.Coord[consts.Tile]{at(5, 5)}, query.RaidTargets(world))
	})

	t.Run("どちらも無ければ空", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		assert.Empty(t, query.RaidTargets(world))
	})
}
