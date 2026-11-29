package lifecycle_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpawnEnemySpawner_暦から次に足す時と最初の襲撃の時を決める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	appear := 4 * gc.TurnsPerDay

	spawner, err := lifecycle.SpawnEnemySpawner(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, appear)

	require.NoError(t, err)
	assert.Equal(t, gc.EnemySpawner{
		Radius:    consts.TerritorialRadius + 2,
		NextSpawn: appear + lifecycle.SpawnerAddEvery,
		NextRaid:  query.FirstRaidTurn(appear),
	}, *world.Components.EnemySpawner.Get(spawner))
}

func TestSpawnNestEnemy_縄張りの中心をスポナーのマスにして累計に数える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	at := consts.Coord[consts.Tile]{X: 5, Y: 5}
	spawner, err := lifecycle.SpawnEnemySpawner(world, at, 0)
	require.NoError(t, err)

	enemy, err := lifecycle.SpawnNestEnemy(world, spawner, consts.Coord[consts.Tile]{X: 8, Y: 5}, "stray_dog")

	require.NoError(t, err)
	solo := world.Components.SoloAI.Get(enemy)
	assert.Equal(t, rawschema.Territorial, solo.Movement)
	assert.Equal(t, at, solo.Origin)
	assert.Equal(t, 1, world.Components.EnemySpawner.Get(spawner).Spawned)
}
