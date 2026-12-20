package components

import (
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
)

// DistanceMapObstacleCost は、壊せる置物やキャラクターのいるマスへ入る重み。空いたマスの重み1より大きいので、下る者は
// 近い回り道があればそちらを通り、無ければそのマスの手前で待つ
const DistanceMapObstacleCost = 5

// RaidDistanceMap は襲撃の的から現ステージの各マスへの距離の地図を保持するシングルトン
type RaidDistanceMap struct {
	plane.DistanceMap[consts.Tile]

	// Built は今の手番の地図を作ったか。偽なら次に引いたときに作る
	Built bool
}

// NewRaidDistanceMap は未構築の空の地図を作る
func NewRaidDistanceMap() *RaidDistanceMap {
	return &RaidDistanceMap{}
}
