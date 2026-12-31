package states

import (
	es "github.com/kijimaD/ruins/internal/engine/states"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// NewVehicleMenuState は乗り物のメニューを作る。停めた乗り物の車体のマスから開く。見出しは乗り物の名前にする。
// 運転は車体の上の space で始めるので、ここには出さない
func NewVehicleMenuState(vehicle ecs.Entity) (es.State[w.World], error) {
	return NewChoiceMenu(func(world w.World) (string, []Choice) {
		return query.GetEntityName(vehicle, world), []Choice{
			{Label: query.T(world, "Module"), Run: pushChoice(func() (es.State[w.World], error) {
				return NewVehicleModuleMenuState(vehicle)
			})},
			{Label: query.T(world, "Facility"), Run: pushChoice(func() (es.State[w.World], error) {
				return NewVehicleFacilityMenuState(vehicle)
			})},
			{Label: query.T(world, "Info"), Run: pushChoice(func() (es.State[w.World], error) {
				return NewVehicleInfoState(vehicle)
			})},
			{Label: query.T(world, "Close"), Run: func(_ w.World) (es.Transition[w.World], error) {
				return es.Transition[w.World]{Type: es.TransPop}, nil
			}},
		}
	}), nil
}
