package activity

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// DriveBehavior は運転しているキューブを1歩動かす。時間と AP は歩きの1歩と同じにする
type DriveBehavior struct{}

// Info はBehaviorの実装
func (db *DriveBehavior) Info() Info {
	return Info{
		Name:            "Drive",
		Description:     "Drive the cube one tile",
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

// NewDriveActivity は cube を dir へ1歩動かす運転のアクティビティを組む
func NewDriveActivity(cube ecs.Entity, dir consts.Coord[consts.Tile]) *gc.Activity {
	comp := NewActivity(gc.BehaviorDrive, 0)
	comp.Params = &gc.DriveParams{Cube: cube, Dir: dir}
	return comp
}

// Validate はBehaviorの実装。車体が動けて、燃料が足りるときだけ通す
func (db *DriveBehavior) Validate(comp *gc.Activity, _ ecs.Entity, world w.World) error {
	p, ok := comp.Params.(*gc.DriveParams)
	if !ok {
		return ErrParamsTypeMismatch
	}
	return checkDrive(world, p)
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
	if !DriveCube(world, p.Cube, p.Dir) {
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

// checkDrive は運転の1歩ができるかを確かめる。できなければ、プレイヤーに理由を見せる UserError を返す
func checkDrive(world w.World, p *gc.DriveParams) error {
	if !world.ECS.Alive(p.Cube) || !world.Components.Cube.Has(p.Cube) {
		return ErrMoveTargetInvalid
	}
	if !playerOnSeat(world, p.Cube) {
		return ErrMoveTargetInvalid
	}
	center := world.Components.GridElement.Get(p.Cube).Coord
	if !query.BodySpaceFree(world, p.Cube, center, query.CubeBodyRange(world, p.Cube), p.Dir) {
		return &UserError{Msg: query.T(world, "The cube cannot move that way.")}
	}
	if query.CubeFuelTotal(world, p.Cube) < query.DriveFuelCost(query.CubeWeight(world, p.Cube)) {
		return &UserError{Msg: query.T(world, "The cube is out of fuel.")}
	}
	return nil
}

// playerOnSeat はプレイヤーが cube の運転席の上にいるかを返す。運転の1歩はプレイヤーを車体と同じだけ動かすので、
// 運転席から外れていると、検査していないマスへプレイヤーを移してしまう
func playerOnSeat(world w.World, cube ecs.Entity) bool {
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

// DriveCube は運転しているキューブを1歩 dir へ動かす。動けなければ、または燃料が足りなければ動かず false を返す。
// 動いたら車体の設備とプレイヤーも同じだけ動かす
func DriveCube(world w.World, cube ecs.Entity, dir consts.Coord[consts.Tile]) bool {
	p := &gc.DriveParams{Cube: cube, Dir: dir}
	if checkDrive(world, p) != nil {
		return false
	}
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return false
	}
	if !lifecycle.ConsumeCubeFuel(world, cube, query.DriveFuelCost(query.CubeWeight(world, cube))) {
		return false
	}
	grid := world.Components.GridElement.Get(player)
	old := grid.Coord
	grid.Coord = old.Add(dir)
	query.UpdateCharacterPositionInIndex(world, player, old, grid.Coord)
	lifecycle.ShiftCube(world, cube, dir)
	return true
}

// bodyPassCost は cube の車体のマスのうち、一番大きい移動コストを返す
func bodyPassCost(world w.World, cube ecs.Entity) int {
	if !world.Components.GridElement.Has(cube) {
		return 0
	}
	center := world.Components.GridElement.Get(cube).Coord
	r := query.CubeBodyRange(world, cube)
	most := 0
	for dy := -r; dy <= r; dy++ {
		for dx := -r; dx <= r; dx++ {
			most = max(most, query.PassCostAt(world, center.Add(consts.Coord[consts.Tile]{X: dx, Y: dy})))
		}
	}
	return most
}
