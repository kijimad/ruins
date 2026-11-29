package components

import "github.com/kijimaD/ruins/internal/consts"

// EnemySpawner は敵を足し続ける置物に付く。壊されるか帯の外へ流れるまで Radius の中に敵を足し、NextRaid ごとに
// Radius の中の敵を襲撃に出す。スポナーと周りの敵と報酬をまとめて巣と呼ぶ
type EnemySpawner struct {
	// Radius はスポナーを中心とする巣の範囲のチェビシェフ距離
	Radius consts.Tile
	// NextSpawn は次に敵を足す経過ターン
	NextSpawn consts.Turn
	// NextRaid は次に襲撃に来る経過ターン
	NextRaid consts.Turn
	// Spawned は現れてから、または襲撃してから足した敵の数の累計。現れる時に置く最初の敵も数える。深さで決まる上限に
	// 達したら足さない。範囲の中の数で判断すると、敵を範囲の外へ引き出すたびに足し直され、上限が効かなくなる
	Spawned int
}
