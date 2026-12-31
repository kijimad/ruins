package lifecycle

import (
	"errors"
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// 部品を付け外しできない理由
var (
	// ErrFacilityNotEmpty は中身が残る収納の部品を外そうとしたときのエラー
	ErrFacilityNotEmpty = errors.New("facility storage is not empty")
	// ErrLocationTaken は部品の付く場所が埋まっているか、マスに部品でない物があることを表す。プレイヤーに知らせる理由なので公開する
	ErrLocationTaken = errors.New("the location on the tile is not free")
)

// PartLocationFree は vehicle の車体の coord のマスへ部品 part を付けられるかを返す。判定は query.BodyView.LocationFree と同じで、
// part の付く場所が空いているかを見る
func PartLocationFree(world w.World, vehicle, part ecs.Entity, coord plane.Coord[consts.Tile]) bool {
	return query.NewBodyView(world, vehicle).LocationFree(world, coord, world.Components.Deployable.Get(part).Location)
}

// PlaceFacility はバックパックの部品を乗り物の車体の coord へ付ける。実体は削除せず、Item を外し Prop を
// 付けてロケーションをフィールドへ移す。部品の付く場所が空いていなければ付けず ErrLocationTaken を返す。
// 停めた乗り物にだけ呼ぶ前提で、運転しているかは見ない。設備の画面へは query.CanOpenVehicleMenu を通ってしか入れない
func PlaceFacility(world w.World, vehicle ecs.Entity, item ecs.Entity, coord plane.Coord[consts.Tile]) (ecs.Entity, error) {
	if !world.Components.Deployable.Has(item) {
		return gc.InvalidEntity, errors.New("place facility: item is not deployable")
	}
	// 付けるのは設備画面がバックパックの部品から呼ぶ。他ロケーションからの経路は現状無いが、
	// 前提を握りつぶさず error にして、将来の経路追加で総重量の再計算が漏れるのを早期に検知する
	if !world.Components.LocationInBackpack.Has(item) {
		return gc.InvalidEntity, errors.New("place facility: item is not in backpack")
	}
	if !PartLocationFree(world, vehicle, item, coord) {
		return gc.InvalidEntity, fmt.Errorf("place facility at %s: %w", coord, ErrLocationTaken)
	}
	// 前の所有者を渡して総重量の再計算を促す
	owner := world.Components.LocationInBackpack.Get(item).Owner
	ensureRemoved(world.Components.Item, item)
	EnsureMarker(world, world.Components.Prop, item, &gc.Prop{})
	MoveMembersToField(world, []ecs.Entity{item}, coord, owner)
	query.InvalidateSpatialIndex(world)
	return item, nil
}

// RemoveFacility は車体に付けた部品をプレイヤーのバックパックへ戻す。実体は削除せず、Prop を外し Item を付けて
// 移す。点け消しする部品は消して戻す。収納に中身が残るときは孤児化を避けるため戻さず error を返す。
// 部品を外しても車体のマスは行の形で決まるので、車体は切れない
func RemoveFacility(world w.World, facility ecs.Entity, player ecs.Entity) error {
	if !query.IsPlacedPart(world, facility) {
		return errors.New("remove facility: entity is not a placed part")
	}
	if len(query.GetStorageItems(world, facility)) > 0 {
		return ErrFacilityNotEmpty
	}
	// 持ち物の中で照らしたり、燃料を引く先の無いまま点いたりしないよう消す
	SwitchOff(world, facility)
	ensureRemoved(world.Components.Prop, facility)
	EnsureMarker(world, world.Components.Item, facility, &gc.Item{})
	query.InvalidateSpatialIndex(world)
	return MoveToBackpack(world, facility, player)
}

// MoveFacility は車体の部品を同じ車体の coord のマスへ移す。部品がその車体に無いか、移す先で付く場所が空いていなければ
// 移さず error を返す
func MoveFacility(world w.World, vehicle ecs.Entity, facility ecs.Entity, coord plane.Coord[consts.Tile]) error {
	if !query.InVehicleBody(world, vehicle, world.Components.GridElement.Get(facility).Coord) {
		return errors.New("move facility: facility is not on the vehicle body")
	}
	if !PartLocationFree(world, vehicle, facility, coord) {
		return fmt.Errorf("move facility to %s: %w", coord, ErrLocationTaken)
	}
	world.Components.GridElement.Get(facility).Coord = coord
	query.InvalidateSpatialIndex(world)
	return nil
}
