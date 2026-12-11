package activity

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// DriveBehavior は運転しているキューブを1歩動かすか、その場で90度向き直る。向き直りも1歩と同じ時間、AP、燃料を使う。運転している間は操縦盤のほかに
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

// NewDriveActivity は運転中の移動の入力 dir を、cube を動かすか向き直る運転の1手に組む
func NewDriveActivity(world w.World, cube ecs.Entity, dir consts.Coord[consts.Tile]) *gc.Activity {
	comp := NewActivity(gc.BehaviorDrive, 0)
	comp.Params = driveParamsFor(world, cube, dir)
	return comp
}

// driveParamsFor は入力の向き dir を、運転の1手に写す。前と後ろへは動き、横へは向き直る。斜めは向きを変えずに動く
func driveParamsFor(world w.World, cube ecs.Entity, dir consts.Coord[consts.Tile]) *gc.DriveParams {
	f := query.CubeFacing(world, cube)
	diagonal := dir.X != 0 && dir.Y != 0
	side := !diagonal && dir != f && dir != (consts.Coord[consts.Tile]{X: -f.X, Y: -f.Y})
	return &gc.DriveParams{Cube: cube, Dir: dir, Turn: side}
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
	if p.Turn {
		cost, err := checkDrive(world, p)
		if err != nil || !lifecycle.ConsumeCubeFuel(world, p.Cube, cost) {
			return ErrMoveTargetInvalid
		}
		lifecycle.TurnCube(world, p.Cube, p.Dir)
		Complete(comp)
		return nil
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

// checkDrive は運転の1歩ができるかを確かめ、払う燃料を返す。塞がっているときと燃料が足りないときは、プレイヤーに理由を
// 見せる UserError を返す。キューブが無い、停めている、操縦盤の上にいないときは ErrMoveTargetInvalid を返す。
// 運転の1歩はプレイヤーを車体と同じだけ動かすので、操縦盤から外れていると検査していないマスへ移してしまう。そのときは動かさない
func checkDrive(world w.World, p *gc.DriveParams) (consts.Heat, error) {
	// 停めたキューブは Deployed を持つ。運転していないキューブは動かさない
	if !world.ECS.Alive(p.Cube) || !world.Components.Cube.Has(p.Cube) || world.Components.Deployed.Has(p.Cube) {
		return 0, ErrMoveTargetInvalid
	}
	if !query.PlayerOnCubeControls(world, p.Cube) {
		return 0, ErrMoveTargetInvalid
	}
	tiles := query.BodyTiles(world, p.Cube)
	dir := p.Dir
	if p.Turn {
		tiles = query.TurnedBody(world, p.Cube, p.Dir)
		dir = consts.Coord[consts.Tile]{}
	}
	if !query.BodySpaceFree(world, p.Cube, tiles, dir) {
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
	most := 0
	for _, t := range query.BodyTiles(world, cube) {
		most = max(most, query.PassCostAt(world, t))
	}
	return most
}
