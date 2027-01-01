package activity

import (
	"fmt"
	"strings"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// DriveBehavior は運転している乗り物を1歩動かすか、その場で90度向き直る。向き直りも1歩と同じ AP と燃料を使う
type DriveBehavior struct{}

// Info はBehaviorの実装
func (db *DriveBehavior) Info() Info {
	return Info{
		Name:            "Drive",
		Description:     "Drive the vehicle one tile",
		Interruptible:   false,
		Resumable:       false,
		ActionPointCost: consts.StandardActionCost,
		TotalRequiredAP: 0,
	}
}

// Name はBehaviorの実装
func (db *DriveBehavior) Name() gc.BehaviorName {
	return gc.BehaviorDrive
}

// NewDriveActivity は矢印の入力 input を運転の1手に組む。斜めなら ok=false
func NewDriveActivity(world w.World, vehicle ecs.Entity, input gc.Direction) (*gc.Activity, bool) {
	params, ok := driveParamsFor(world, vehicle, input)
	if !ok {
		return nil, false
	}
	comp := NewActivity(gc.BehaviorDrive, 0)
	comp.Params = params
	return comp, true
}

// driveParamsFor は矢印の入力を、車体から見た前後の1歩か左右への90度の向き直りに写す
func driveParamsFor(world w.World, vehicle ecs.Entity, input gc.Direction) (*gc.DriveParams, bool) {
	f := query.VehicleFacing(world, vehicle)
	switch input {
	case gc.DirectionUp:
		return &gc.DriveParams{Vehicle: vehicle, Dir: f}, true
	case gc.DirectionDown:
		return &gc.DriveParams{Vehicle: vehicle, Dir: plane.Coord[consts.Tile]{X: -f.X, Y: -f.Y}}, true
	case gc.DirectionLeft:
		return &gc.DriveParams{Vehicle: vehicle, Dir: plane.Coord[consts.Tile]{X: f.Y, Y: -f.X}, Turn: true}, true
	case gc.DirectionRight:
		return &gc.DriveParams{Vehicle: vehicle, Dir: plane.Coord[consts.Tile]{X: -f.Y, Y: f.X}, Turn: true}, true
	case gc.DirectionNone, gc.DirectionUpLeft, gc.DirectionUpRight, gc.DirectionDownLeft, gc.DirectionDownRight:
		return nil, false
	}
	return nil, false
}

// Validate はBehaviorの実装
func (db *DriveBehavior) Validate(comp *gc.Activity, _ ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.DriveParams)
	if !ok {
		return ErrParamsTypeMismatch
	}
	_, err := checkDrive(world, p)
	return err
}

// Start はBehaviorの実装
func (db *DriveBehavior) Start(_ *gc.Activity, _ ecs.Entity, _ w.World) error {
	return nil
}

// DoTurn はBehaviorの実装
func (db *DriveBehavior) DoTurn(comp *gc.Activity, _ ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.DriveParams)
	if !ok {
		return ErrParamsTypeMismatch
	}
	var moved bool
	if p.Turn {
		moved = turnDrivenVehicle(world, p.Vehicle, p.Dir)
	} else {
		moved = driveVehicle(world, p.Vehicle, p.Dir)
	}
	if !moved {
		return ErrMoveTargetInvalid
	}
	Complete(comp)
	return nil
}

// Finish はBehaviorの実装
func (db *DriveBehavior) Finish(_ *gc.Activity, _ ecs.Entity, _ w.World) error {
	return nil
}

// Canceled はBehaviorの実装
func (db *DriveBehavior) Canceled(_ *gc.Activity, _ ecs.Entity, _ w.World) error {
	return nil
}

// checkDrive は運転の1手ができるかを確かめ、使う燃料を返す。できなければ UserError を返す。
// 運転はプレイヤーを車体と同じだけ動かすので、車体から外れていれば検査していないマスへ移さないよう動かさない
func checkDrive(world w.World, p *gc.DriveParams) (consts.Heat, error) {
	if !world.ECS.Alive(p.Vehicle) || !world.Components.Vehicle.Has(p.Vehicle) || world.Components.Deployed.Has(p.Vehicle) {
		return 0, ErrMoveTargetInvalid
	}
	if !query.PlayerOnVehicleBody(world, p.Vehicle) {
		return 0, ErrMoveTargetInvalid
	}
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return 0, ErrMoveTargetInvalid
	}
	if short := query.DriveShortfall(world, p.Vehicle, query.RiderWeight(world, player)); len(short) > 0 {
		lines := make([]string, len(short))
		for i, s := range short {
			lines[i] = fmt.Sprintf("%s %d/%d", query.T(world, raw.VehicleStatName(world.Resources.RawMaster, s.Stat)), s.Have, s.Need)
		}
		return 0, &UserError{Msg: query.T(world, "The vehicle lacks strength for its weight: %s", strings.Join(lines, ", "))}
	}
	tiles := query.BodyTiles(world, p.Vehicle)
	dir := p.Dir
	if p.Turn {
		tiles = query.TurnSweep(world, p.Vehicle, p.Dir)
		dir = plane.Coord[consts.Tile]{}
	}
	if !query.BodySpaceFree(world, p.Vehicle, tiles, dir) {
		return 0, &UserError{Msg: query.T(world, "The vehicle cannot move that way.")}
	}
	if !world.Components.EnergyStore.Has(p.Vehicle) {
		return 0, nil
	}
	cost := query.DriveFuelCost(query.VehicleWeight(world, p.Vehicle))
	if query.VehicleFuelTotal(world, p.Vehicle) < cost {
		return 0, &UserError{Msg: query.T(world, "The vehicle is out of fuel.")}
	}
	return cost, nil
}

// driveVehicle は運転している乗り物と車体の設備とプレイヤーを1歩 dir へ動かす。動けなければ false を返す
func driveVehicle(world w.World, vehicle ecs.Entity, dir plane.Coord[consts.Tile]) bool {
	cost, err := checkDrive(world, &gc.DriveParams{Vehicle: vehicle, Dir: dir})
	if err != nil {
		return false
	}
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return false
	}
	if cost > 0 && !lifecycle.ConsumeEnergy(world, vehicle, gc.EnergyAmount(cost)) {
		return false
	}
	grid := world.Components.GridElement.Get(player)
	old := grid.Coord
	grid.Coord = old.Add(dir)
	query.UpdateCharacterPositionInIndex(world, player, old, grid.Coord)
	lifecycle.ShiftVehicle(world, vehicle, dir)
	return true
}

// turnDrivenVehicle は運転している乗り物を、運転する者の立つマスを中心に向き to へ90度向き直らせる。回る途中か回った先が塞がって
// いれば、または燃料が足りなければ回らず false を返す
func turnDrivenVehicle(world w.World, vehicle ecs.Entity, to plane.Coord[consts.Tile]) bool {
	cost, err := checkDrive(world, &gc.DriveParams{Vehicle: vehicle, Dir: to, Turn: true})
	if err != nil || (cost > 0 && !lifecycle.ConsumeEnergy(world, vehicle, gc.EnergyAmount(cost))) {
		return false
	}
	lifecycle.TurnVehicle(world, vehicle, to)
	return true
}

// bodyPassCost は vehicle の車体のマスのうち、一番大きい移動コストを返す
func bodyPassCost(world w.World, vehicle ecs.Entity) int {
	most := 0
	for _, t := range query.BodyTiles(world, vehicle) {
		most = max(most, query.PassCostAt(world, t))
	}
	return most
}
