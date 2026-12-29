package systems

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// PerishSystem は一定のターンごとに、今のステージの食料の劣化をそれまでの速さで書き込み、置き場所の気温から速さを決め直す。
// 持ち物と収納の中身は、置き場所をたどった先が現ステージにあるかで決め直すかを決める。
// 退避中のステージの食料は、最後に決めた速さのまま劣化が進む
type PerishSystem struct{}

// String はシステム名を返す
func (sys PerishSystem) String() string {
	return "PerishSystem"
}

// perishUpdateInterval は劣化の速さを決め直す間隔。置き場所や気温が変わってから速さに効くまで、最大でこれだけ遅れる。
// 書き込むたびに劣化量をターンに丸めるので、間隔を短くするほど丸めのずれが積もる。間隔 × 速さが 0.5 未満なら劣化が進まない。
// 決め直すのは総ターン数が間隔で割り切れるターンだけなので、ターンをまとめて進める経路では、そのあいだ前の速さで進む
const perishUpdateInterval consts.Turn = 30 * consts.Minute

// Update は間隔のターンに当たれば、今のステージの食料の劣化の速さを決め直す
func (sys *PerishSystem) Update(world w.World) error {
	if query.GetDungeon(world) == nil {
		return nil
	}
	now := query.GetGameTime(world).TotalTurns
	if now%perishUpdateInterval != 0 {
		return nil
	}
	var entities []ecs.Entity
	q := ecs.NewFilter1[gc.Perishable](world.ECS).Query()
	for q.Next() {
		if query.InActiveStage(world, q.Entity()) {
			entities = append(entities, q.Entity())
		}
	}
	for _, entity := range entities {
		rate, ok := query.PerishRate(world, entity)
		if !ok {
			continue
		}
		rot := query.EffectiveRot(world, entity, now)
		p := world.Components.Perishable.Get(entity)
		p.RotAccrued = rot
		p.RotUpdatedTurn = now
		p.Rate = rate
	}
	return nil
}
