package lifecycle

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// SpawnerAddEvery はスポナーが敵を1体足す間合いのターン数。時間帯ごとに1体足す
const SpawnerAddEvery consts.Turn = gc.TurnsPerTimeOfDay

// enemySpawnerSpread は縄張りの半径に足して巣の範囲にする余白。縄張りから少し出た巣の敵も襲撃に拾う
const enemySpawnerSpread consts.Tile = 2

// scheduleEnemySpawner は経過ターン appear に現れたスポナーの範囲と、次に敵を足す時と最初の襲撃の時を決める
func scheduleEnemySpawner(sp *gc.EnemySpawner, appear consts.Turn) {
	sp.Radius = consts.TerritorialRadius + enemySpawnerSpread
	sp.NextSpawn = appear + SpawnerAddEvery
	sp.NextRaid = query.FirstRaidTurn(appear)
}

// SpawnNestEnemy はスポナーの巣の敵 name を pos に湧かせる。縄張りの中心はスポナーのマスにする
func SpawnNestEnemy(world w.World, spawner ecs.Entity, pos plane.Coord[consts.Tile], name rawschema.MemberId) (ecs.Entity, error) {
	enemy, err := SpawnEnemy(world, pos, name)
	if err != nil {
		return gc.InvalidEntity, err
	}
	solo := world.Components.SoloAI.Get(enemy)
	solo.Movement = rawschema.Territorial
	solo.Origin = world.Components.GridElement.Get(spawner).Coord
	return enemy, nil
}
