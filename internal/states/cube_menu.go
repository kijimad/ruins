package states

import (
	es "github.com/kijimaD/ruins/internal/engine/states"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// NewCubeMenuState はキューブのメニューを作る。運転席から開く。出す項目はプレイヤーの立ち位置と運転の状態で絞る。
// 運転している間は「運転をやめる」だけを出し、運転席を移したり車体の大きさを変えたりしてプレイヤーが運転席から外れるのを防ぐ
func NewCubeMenuState(cube ecs.Entity) (es.State[w.World], error) {
	return NewChoiceMenu(func(world w.World) (string, []Choice) {
		closeChoice := Choice{Label: query.T(world, "Close"), Run: func(_ w.World) (es.Transition[w.World], error) {
			return es.Transition[w.World]{Type: es.TransPop}, nil
		}}
		if !world.Components.Deployed.Has(cube) {
			return query.T(world, "Cube"), []Choice{
				{Label: query.T(world, "Stop driving"), Run: func(world w.World) (es.Transition[w.World], error) {
					lifecycle.StopDriving(world, cube)
					return es.Transition[w.World]{Type: es.TransPop}, nil
				}},
				closeChoice,
			}
		}
		var choices []Choice
		if canStartDriving(world, cube) {
			choices = append(choices, Choice{Label: query.T(world, "Drive"), Run: func(world w.World) (es.Transition[w.World], error) {
				lifecycle.StartDriving(world, cube)
				return es.Transition[w.World]{Type: es.TransPop}, nil
			}})
		}
		choices = append(choices,
			Choice{Label: query.T(world, "Fuel"), Run: pushChoice(func() (es.State[w.World], error) {
				return NewFeedFuelMenuState(CubeFuelSink(cube))
			})},
			Choice{Label: query.T(world, "Module"), Run: pushChoice(func() (es.State[w.World], error) {
				return NewCubeModuleMenuState(cube)
			})},
			Choice{Label: query.T(world, "Facility"), Run: pushChoice(func() (es.State[w.World], error) {
				return NewCubeFacilityMenuState(cube)
			})},
			Choice{Label: query.T(world, "Info"), Run: pushChoice(func() (es.State[w.World], error) {
				return NewCubeInfoState(cube)
			})},
			closeChoice,
		)
		return query.T(world, "Cube"), choices
	}), nil
}

// canStartDriving は「運転する」を出すかを返す。プレイヤーが cube の運転席の上にいて、どのキューブも運転していないときだけ出す。
// そのため、Deployed が無いキューブではプレイヤーが運転席の上にいる、という決まりが崩れない
func canStartDriving(world w.World, cube ecs.Entity) bool {
	if _, driven := query.DrivenCube(world); driven {
		return false
	}
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return false
	}
	at := world.Components.GridElement.Get(player).Coord
	for _, f := range query.BodyFacilities(world, cube) {
		if world.Components.DriverSeat.Has(f) && world.Components.GridElement.Get(f).Coord == at {
			return true
		}
	}
	return false
}
