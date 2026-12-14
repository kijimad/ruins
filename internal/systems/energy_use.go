package systems

import (
	"cmp"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/i18n"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// EnergyUseSystem は分の切れ目のターンに、働いている EnergyConsumer ごとに引き先から PerMinute を引く。
// 足りなければ残りを全部引き、引き終えてから引き先が空の物をすべて切る。キューブを分け合う設備は、
// 先に引き終えた物も一緒に切れる。止まる物がクエリの順で変わらないよう、エンティティの ID の順に引く。
// 退避中のステージの物は減らない
type EnergyUseSystem struct{}

// String はシステム名を返す
func (sys *EnergyUseSystem) String() string {
	return "EnergyUseSystem"
}

// energyUse は引いた物と、その引き先の組
type energyUse struct {
	consumer ecs.Entity
	source   ecs.Entity
}

// Update は点いている物を集めてから引く。引き先のキューブを導くのに別のクエリを回すので、走査の外で引く
func (sys *EnergyUseSystem) Update(world w.World) error {
	if query.GetGameTime(world).TotalTurns%consts.Minute != 0 {
		return nil
	}
	var on []ecs.Entity
	q := query.ActiveFilter2[gc.EnergyConsumer, gc.Switch](world).Query()
	for q.Next() {
		if world.Components.Switch.Get(q.Entity()).On {
			on = append(on, q.Entity())
		}
	}
	slices.SortFunc(on, func(a, b ecs.Entity) int { return cmp.Compare(a.ID(), b.ID()) })
	used := make([]energyUse, 0, len(on))
	for _, consumer := range on {
		if !world.Components.GridElement.Has(consumer) {
			if _, carried := query.Carrier(world, consumer); !carried {
				continue
			}
		}
		source, ok := query.EnergySourceOf(world, consumer)
		if !ok {
			switchOffWithLog(world, consumer, "%s went out because it is off the cube body.")
			continue
		}
		lifecycle.DrainEnergy(world, source, world.Components.EnergyConsumer.Get(consumer).PerMinute)
		used = append(used, energyUse{consumer: consumer, source: source})
	}
	for _, u := range used {
		switch {
		case world.Components.EnergyStore.Get(u.source).Amount > 0:
		case u.source != u.consumer:
			switchOffWithLog(world, u.consumer, "%s went out because the cube is out of fuel.")
		default:
			switchOffWithLog(world, u.consumer, "%s ran out.")
		}
	}
	return nil
}

// switchOffWithLog は consumer のスイッチを切り、プレイヤーが持つ物か車体の設備なら理由をログに出す
func switchOffWithLog(world w.World, consumer ecs.Entity, msgid i18n.Msgid) {
	lifecycle.SwitchOff(world, consumer)
	owner, carried := query.Carrier(world, consumer)
	if (carried && world.Components.Player.Has(owner)) || world.Components.Deployable.Has(consumer) {
		name := gamelog.Tag("item", query.GetEntityName(consumer, world))
		gamelog.New(query.GetGameLog(world)).Markup(query.T(world, msgid, name)).Log()
	}
}
