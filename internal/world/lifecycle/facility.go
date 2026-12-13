package lifecycle

import (
	"errors"
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// ErrCubeControlsFixed は操縦盤をバックパックへ戻そうとしたときのエラー
var ErrCubeControlsFixed = errors.New("controls cannot be removed")

// ErrFacilityNotEmpty は中身が残る収納の設備を戻そうとしたときのエラー
var ErrFacilityNotEmpty = errors.New("facility storage is not empty")

// FacilityCellFree は車体のマスが設備を置ける空きかを返す。判定は query.BodyView.CellFree と同じ
func FacilityCellFree(world w.World, cube ecs.Entity, coord consts.Coord[consts.Tile]) bool {
	return query.NewBodyView(world, cube).CellFree(world, coord)
}

// PlaceFacility は装着アイテムをキューブの車体の coord へ装着する。実体は削除せず、Item を外し Prop を
// 付けてロケーションをフィールドへ移す。マスが空いていなければ装着せず error を返す。
func PlaceFacility(world w.World, cube ecs.Entity, item ecs.Entity, coord consts.Coord[consts.Tile]) (ecs.Entity, error) {
	if !world.Components.Deployable.Has(item) {
		return gc.InvalidEntity, fmt.Errorf("place facility: item is not deployable")
	}
	// 枠は車体の床で、置き足すのは PlaceFrame の決まりに従う
	if world.Components.CubeFrame.Has(item) {
		return gc.InvalidEntity, ErrFrameNotFacility
	}
	// 装着は設備画面がバックパックの装着アイテムから呼ぶ。他ロケーションからの経路は現状無いが、
	// 前提を握りつぶさず error にして、将来の経路追加で総重量の再計算が漏れるのを早期に検知する
	if !world.Components.LocationInBackpack.Has(item) {
		return gc.InvalidEntity, fmt.Errorf("place facility: item is not in backpack")
	}
	if !FacilityCellFree(world, cube, coord) {
		return gc.InvalidEntity, fmt.Errorf("place facility: cell %s is occupied", coord)
	}
	// 前の所有者を渡して総重量の再計算を促す
	owner := world.Components.LocationInBackpack.Get(item).Owner
	ensureRemoved(world.Components.Item, item)
	EnsureMarker(world, world.Components.Prop, item, &gc.Prop{})
	MoveMembersToField(world, []ecs.Entity{item}, coord, owner)
	query.InvalidateSpatialIndex(world)
	return item, nil
}

// RemoveFacility は装着した設備をプレイヤーのバックパックへ戻す。実体は削除せず、Prop を外し Item を付けて
// 移す。点け消しする設備は消して戻す。操縦盤は戻さない。操縦盤の無い車体を作らないため。収納に中身が残るときは孤児化を避けるため戻さない。
// どちらも error を返す
func RemoveFacility(world w.World, facility ecs.Entity, player ecs.Entity) error {
	if !world.Components.Deployable.Has(facility) {
		return fmt.Errorf("remove facility: entity is not deployable")
	}
	if world.Components.CubeControls.Has(facility) {
		return ErrCubeControlsFixed
	}
	// 枠を外すのは、車体が分かれないかを確かめる RemoveFrame の決まりに従う
	if world.Components.CubeFrame.Has(facility) {
		return ErrFrameNotFacility
	}
	if len(query.GetStorageItems(world, facility)) > 0 {
		return ErrFacilityNotEmpty
	}
	// 持ち物の中で照らしたり、燃料を引く先の無いまま点いたりしないよう消す
	SwitchOffFacility(world, facility)
	ensureRemoved(world.Components.Prop, facility)
	EnsureMarker(world, world.Components.Item, facility, &gc.Item{})
	query.InvalidateSpatialIndex(world)
	return MoveToBackpack(world, facility, player)
}

// MoveFacility は車体の設備を同じ車体の coord のマスへ移す。操縦盤を移すと、キューブの位置も coord へ移る。キューブの位置は
// 操縦盤のマスで、車体はそこからつながる枠として導くため。設備がその車体に無いか、マスが空いていなければ移さず error を返す
func MoveFacility(world w.World, cube ecs.Entity, facility ecs.Entity, coord consts.Coord[consts.Tile]) error {
	// 枠を移すと元のマスの床が抜け、車体が切れることがある
	if world.Components.CubeFrame.Has(facility) {
		return ErrFrameNotFacility
	}
	if !query.InCubeBody(world, cube, world.Components.GridElement.Get(facility).Coord) {
		return fmt.Errorf("move facility: facility is not on the cube body")
	}
	if !FacilityCellFree(world, cube, coord) {
		return fmt.Errorf("move facility: cell %s is occupied", coord)
	}
	world.Components.GridElement.Get(facility).Coord = coord
	if world.Components.CubeControls.Has(facility) {
		world.Components.GridElement.Get(cube).Coord = coord
	}
	requestVisionIfLit(world, facility)
	query.InvalidateSpatialIndex(world)
	return nil
}

// SwitchOffFacility は設備のスイッチを消す。点いていた灯りなら視界を計算し直させる。設備のスイッチを持たなければ何もしない
func SwitchOffFacility(world w.World, facility ecs.Entity) {
	if !world.Components.FacilitySwitch.Has(facility) {
		return
	}
	requestVisionIfLit(world, facility)
	world.Components.FacilitySwitch.Get(facility).On = false
}

// requestVisionIfLit は点いている灯りの設備を動かすときに視界を計算し直させる。視界はプレイヤーが動くまで前の灯りのまま残るため
func requestVisionIfLit(world w.World, facility ecs.Entity) {
	if world.Components.LightSource.Has(facility) && query.IsSwitchedOn(world, facility) {
		query.GetVisionState(world).RequestUpdate()
	}
}

// ErrFrameNotFacility は枠を設備として置いたり移したりしようとしたときのエラー
var ErrFrameNotFacility = errors.New("frame is not a facility")

// ErrFrameNotPlaceable は枠を置けないマスへ置こうとしたときのエラー
var ErrFrameNotPlaceable = errors.New("frame is not placeable here")

// ErrFrameNotRemovable は外せない枠を外そうとしたときのエラー
var ErrFrameNotRemovable = errors.New("frame is not removable")

// PlaceFrame はバックパックの枠のアイテムを、cube の車体の隣の coord へ置き足す。置けないマスなら置かず error を返す
func PlaceFrame(world w.World, cube ecs.Entity, item ecs.Entity, coord consts.Coord[consts.Tile]) error {
	if !world.Components.CubeFrame.Has(item) || !world.Components.LocationInBackpack.Has(item) {
		return fmt.Errorf("place frame: item is not a frame in backpack")
	}
	if !query.CanAddFrame(world, cube, coord) {
		return ErrFrameNotPlaceable
	}
	owner := world.Components.LocationInBackpack.Get(item).Owner
	ensureRemoved(world.Components.Item, item)
	EnsureMarker(world, world.Components.Prop, item, &gc.Prop{})
	MoveMembersToField(world, []ecs.Entity{item}, coord, owner)
	query.InvalidateSpatialIndex(world)
	return nil
}

// RemoveFrame は cube の車体の coord の枠を、プレイヤーのバックパックへ戻す。外せない枠なら戻さず error を返す
func RemoveFrame(world w.World, cube ecs.Entity, coord consts.Coord[consts.Tile], player ecs.Entity) error {
	if !query.CanRemoveFrame(world, cube, coord) {
		return ErrFrameNotRemovable
	}
	for _, e := range query.GetEntitiesAt(world, coord.X, coord.Y) {
		if query.IsPlacedFrame(world, e) {
			ensureRemoved(world.Components.Prop, e)
			EnsureMarker(world, world.Components.Item, e, &gc.Item{})
			query.InvalidateSpatialIndex(world)
			return MoveToBackpack(world, e, player)
		}
	}
	return ErrFrameNotRemovable
}
