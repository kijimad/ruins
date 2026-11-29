package components

import "github.com/kijimaD/ruins/internal/consts"

// EnemySpawner は巣のスポナー。Radius の中に敵を足し、NextRaid に Radius の中の巣の敵を襲撃に出す
type EnemySpawner struct {
	// Radius はスポナーを中心とする巣の範囲のチェビシェフ距離
	Radius consts.Tile
	// NextSpawn は次に敵を足す経過ターン
	NextSpawn consts.Turn
	// NextRaid は次に襲撃に来る経過ターン
	NextRaid consts.Turn
	// Spawned は現れてから、または襲撃してから足した敵の数の累計。上限に達したら足さない
	Spawned int
}
