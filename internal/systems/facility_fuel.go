package systems

import (
	"cmp"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/gamelog"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// FacilityFuelSystem は点けている車体の設備ごとに、載せたキューブの燃料を1分ごとに使う。足りなければ消す
type FacilityFuelSystem struct{}

// String はシステム名を返す
func (sys *FacilityFuelSystem) String() string {
	return "FacilityFuelSystem"
}

// Update は分の切れ目のターンにだけ、点けている設備を集めてから燃料を使う。キューブを引くのに別のクエリを回すので走査の外で使う。
// 燃料が足りないときに消える設備がクエリの順で変わらないよう、エンティティの ID の順に使う
func (sys *FacilityFuelSystem) Update(world w.World) error {
	if query.GetGameTime(world).TotalTurns%consts.Minute != 0 {
		return nil
	}
	var on []ecs.Entity
	q := query.ActiveFilter3[gc.FacilityFuel, gc.GridElement, gc.Prop](world).Query()
	for q.Next() {
		if query.IsSwitchedOn(world, q.Entity()) {
			on = append(on, q.Entity())
		}
	}
	slices.SortFunc(on, func(a, b ecs.Entity) int { return cmp.Compare(a.ID(), b.ID()) })
	for _, facility := range on {
		name := gamelog.Tag("item", query.GetEntityName(facility, world))
		var msg string
		cube, ok := query.FacilityCube(world, facility)
		switch {
		case !ok:
			msg = query.T(world, "%s went out because it is off the cube body.", name)
		case lifecycle.ConsumeCubeFuel(world, cube, world.Components.FacilityFuel.Get(facility).PerMinute):
			continue
		default:
			msg = query.T(world, "%s went out because the cube is out of fuel.", name)
		}
		world.Components.FacilitySwitch.Get(facility).On = false
		gamelog.New(query.GetGameLog(world)).Markup(msg).Log()
		if world.Components.LightSource.Has(facility) {
			query.GetVisionState(world).RequestUpdate()
		}
	}
	return nil
}
