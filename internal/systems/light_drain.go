package systems

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/gameaction"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// lightDrainInterval は照らしている灯りの残量が1減る間隔
const lightDrainInterval = consts.Minute

// LightDrainSystem は照らしている灯りの残量を lightDrainInterval ごとに1減らす。退避中のステージの物は減らない
type LightDrainSystem struct{}

// String はシステム名を返す
func (sys *LightDrainSystem) String() string {
	return "LightDrainSystem"
}

// Update は減らす切れ目のターンにだけ、照らしている灯りを集めてから残量を減らす。尽きた物を消すので走査の外で減らす
func (sys *LightDrainSystem) Update(world w.World) error {
	if query.GetGameTime(world).TotalTurns%lightDrainInterval != 0 {
		return nil
	}
	// プレイヤーがいなくても床の物は減らす
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		player = gc.InvalidEntity
	}
	var lit []ecs.Entity
	q := query.ActiveFilter2[gc.Charge, gc.LightSource](world).Query()
	for q.Next() {
		e := q.Entity()
		if query.LightLit(world, player, e) {
			lit = append(lit, e)
		}
	}
	for _, item := range lit {
		gameaction.ConsumeCharge(world, item, 1)
	}
	return nil
}
