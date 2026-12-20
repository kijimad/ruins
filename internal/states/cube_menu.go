package states

import (
	es "github.com/kijimaD/ruins/internal/engine/states"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// NewCubeMenuState はキューブのメニューを作る。停めたキューブの車体のマスから開く。運転は操縦盤の上の space で始めるので、ここには出さない
func NewCubeMenuState(cube ecs.Entity) (es.State[w.World], error) {
	return NewChoiceMenu(func(world w.World) (string, []Choice) {
		return query.T(world, "Cube"), []Choice{
			{Label: query.T(world, "Module"), Run: pushChoice(func() (es.State[w.World], error) {
				return NewCubeModuleMenuState(cube)
			})},
			{Label: query.T(world, "Facility"), Run: pushChoice(func() (es.State[w.World], error) {
				return NewCubeFacilityMenuState(cube)
			})},
			{Label: query.T(world, "Info"), Run: pushChoice(func() (es.State[w.World], error) {
				return NewCubeInfoState(cube)
			})},
			{Label: query.T(world, "Close"), Run: func(_ w.World) (es.Transition[w.World], error) {
				return es.Transition[w.World]{Type: es.TransPop}, nil
			}},
		}
	}), nil
}
