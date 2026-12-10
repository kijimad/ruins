package activity

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// DriveBehavior は運転しているキューブを1歩動かす。時間と AP は歩きの1歩と同じにする。運転している間は運転席のほかに
// 触れないので、歩きの1歩と違い、足元の相互作用の知らせは出さない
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

// checkDrive は運転の1歩ができるかを確かめ、払う燃料を返す。できなければ、プレイヤーに理由を見せる UserError を返す。
// 運転の1歩はプレイヤーを車体と同じだけ動かすので、運転席から外れていると検査していないマスへ移してしまう。そのときは動かさない
func checkDrive(world w.World, p *gc.DriveParams) (consts.Heat, error) {
	if !world.ECS.Alive(p.Cube) || !world.Components.Cube.Has(p.Cube) {
		return 0, ErrMoveTargetInvalid
	}
	if !query.PlayerOnDriverSeat(world, p.Cube) {
		return 0, ErrMoveTargetInvalid
	}
	center := world.Components.GridElement.Get(p.Cube).Coord
	if !query.BodySpaceFree(world, p.Cube, center, query.CubeBodyRange(world, p.Cube), p.Dir) {
		return 0, &UserError{Msg: query.T(world, "The cube cannot move that way.")}
	}
	cost := query.DriveFuelCost(query.CubeWeight(world, p.Cube))
	if query.CubeFuelTotal(world, p.Cube) < cost {
		return 0, &UserError{Msg: query.T(world, "The cube is out of fuel.")}
	}
	return cost, nil
}

// DriveCube は運転しているキューブを1歩 dir へ動かす。動けなければ、または燃料が足りなければ動かず false を返す。
// 動いたら車体の設備とプレイヤーも同じだけ動かす
func DriveCube(world w.World, cube ecs.Entity, dir consts.Coord[consts.Tile]) bool {
	cost, err := checkDrive(world, &gc.DriveParams{Cube: cube, Dir: dir})
	if err != nil {
		return false
	}
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return false
	}
	if !lifecycle.ConsumeCubeFuel(world, cube, cost) {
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
