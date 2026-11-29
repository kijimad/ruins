package lifecycle

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// enemySpawnerProp はスポナーの置物の raw の行
const enemySpawnerProp = "enemy_spawner"

// SpawnerAddEvery はスポナーが敵を1体足す間合いのターン数。1時間帯にあたる
const SpawnerAddEvery consts.Turn = 250

// enemySpawnerSpread は、縄張りの半径に足して巣の範囲にする広がり。縄張りの端で湧いた敵と、縄張りの外から戻る途中の敵も
// 範囲に入れる
const enemySpawnerSpread consts.Tile = 2

// SpawnEnemySpawner は経過ターン appear に現れるスポナーを pos に置く。敵は足さない
func SpawnEnemySpawner(world w.World, pos consts.Coord[consts.Tile], appear consts.Turn) (ecs.Entity, error) {
	e, err := SpawnProp(world, enemySpawnerProp, pos.X, pos.Y)
	if err != nil {
		return gc.InvalidEntity, err
	}
	AttachEnemySpawner(world, e, appear)
	return e, nil
}

// AttachEnemySpawner は置いてあるスポナーの置物 e を、経過ターン appear に現れたスポナーにする。最初の襲撃の時は暦から決め、
// 次に足す時は現れてから SpawnerAddEvery 後にする。巣の建物の絵の中に置いた置物にも使う
func AttachEnemySpawner(world w.World, e ecs.Entity, appear consts.Turn) {
	world.Components.EnemySpawner.Add(e, &gc.EnemySpawner{
		Radius:    consts.TerritorialRadius + enemySpawnerSpread,
		NextSpawn: appear + SpawnerAddEvery,
		NextRaid:  query.FirstRaidTurn(appear),
	})
}

// SpawnNestEnemy はスポナー spawner の巣の敵 name を pos に湧かせ、累計に数える。縄張りの中心をスポナーのマスにするので、
// 巣の敵はスポナーの周りを歩き、見失えばスポナーへ戻る
func SpawnNestEnemy(world w.World, spawner ecs.Entity, pos consts.Coord[consts.Tile], name string) (ecs.Entity, error) {
	enemy, err := SpawnEnemy(world, pos, name)
	if err != nil {
		return gc.InvalidEntity, err
	}
	solo := world.Components.SoloAI.Get(enemy)
	solo.Movement = rawschema.Territorial
	solo.Origin = world.Components.GridElement.Get(spawner).Coord
	world.Components.EnemySpawner.Get(spawner).Spawned++
	return enemy, nil
}
