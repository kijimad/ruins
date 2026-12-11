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

// FacilityCellFree は車体のマスが設備を置ける空きかを返す。車体の外のマスと、壁・キャラ・置物・アイテムが
// 1つでもあるマスは偽。メニューを開いたプレイヤーのマスは障害物として見ない。設備画面のマス表示と
// PlaceFacility、MoveFacility の最終ガードが同じ判定を共有する
func FacilityCellFree(world w.World, cube ecs.Entity, coord consts.Coord[consts.Tile]) bool {
	if !query.InCubeBody(world, cube, coord) {
		return false
	}
	// 空間索引が未構築なら nil。その間は空きなし扱いで装着を拒否し、安全側に倒す
	si := query.GetSpatialIndex(world)
	if si == nil {
		return false
	}
	if si.IsBlocked(coord) {
		return false
	}
	// 取得失敗時は InvalidEntity になるが実キャラと一致しないので、誰も除外しないだけで安全側に倒れる
	player, _ := query.GetPlayerEntity(world)
	if e, ok := si.CharacterAt(coord); ok && e != player {
		return false
	}
	// 空間索引は prop・アイテムを持たないので LocationOnField を走査する
	q := query.ActiveFilter1[gc.LocationOnField](world).Query()
	defer q.Close()
	for q.Next() {
		e := q.Entity()
		if !world.Components.GridElement.Has(e) {
			continue
		}
		if world.Components.GridElement.Get(e).Coord != coord {
			continue
		}
		if world.Components.CubeFrame.Has(e) {
			continue
		}
		if world.Components.Prop.Has(e) || world.Components.Item.Has(e) {
			return false
		}
	}
	return true
}

// PlaceFacility は装着アイテムをキューブの車体の coord へ装着する。実体は削除せず、Item を外し Prop を
// 付けてロケーションをフィールドへ移す。マスが空いていなければ装着せず error を返す。
func PlaceFacility(world w.World, cube ecs.Entity, item ecs.Entity, coord consts.Coord[consts.Tile]) (ecs.Entity, error) {
	if !world.Components.Deployable.Has(item) {
		return gc.InvalidEntity, fmt.Errorf("place facility: item is not deployable")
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
// 移す。操縦盤は戻さない。操縦盤の無い車体を作らないため。収納に中身が残るときは孤児化を避けるため戻さない。
// どちらも error を返す
func RemoveFacility(world w.World, facility ecs.Entity, player ecs.Entity) error {
	if !world.Components.Deployable.Has(facility) {
		return fmt.Errorf("remove facility: entity is not deployable")
	}
	if world.Components.CubeControls.Has(facility) {
		return ErrCubeControlsFixed
	}
	if len(query.GetStorageItems(world, facility)) > 0 {
		return ErrFacilityNotEmpty
	}
	ensureRemoved(world.Components.Prop, facility)
	EnsureMarker(world, world.Components.Item, facility, &gc.Item{})
	query.InvalidateSpatialIndex(world)
	return MoveToBackpack(world, facility, player)
}

// MoveFacility は車体の設備を同じ車体の coord のマスへ移す。操縦盤を移すと、キューブの位置も coord へ移る。キューブの位置は
// 操縦盤のマスで、車体はそこからつながる枠として導くため。設備がその車体に無いか、マスが空いていなければ移さず error を返す
func MoveFacility(world w.World, cube ecs.Entity, facility ecs.Entity, coord consts.Coord[consts.Tile]) error {
	if !query.InCubeBody(world, cube, world.Components.GridElement.Get(facility).Coord) {
		return fmt.Errorf("move facility: facility is not on the cube body")
	}
	if !FacilityCellFree(world, cube, coord) {
		return fmt.Errorf("move facility: cell %s is occupied", coord)
	}
	world.Components.GridElement.Get(facility).Coord = coord
	// キューブの位置は操縦盤のマスに合わせる。車体は操縦盤からつながる枠のマスとして導く
	if world.Components.CubeControls.Has(facility) {
		world.Components.GridElement.Get(cube).Coord = coord
	}
	query.InvalidateSpatialIndex(world)
	return nil
}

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
		if world.Components.CubeFrame.Has(e) && world.Components.LocationOnField.Has(e) {
			ensureRemoved(world.Components.Prop, e)
			EnsureMarker(world, world.Components.Item, e, &gc.Item{})
			query.InvalidateSpatialIndex(world)
			return MoveToBackpack(world, e, player)
		}
	}
	return ErrFrameNotRemovable
}
