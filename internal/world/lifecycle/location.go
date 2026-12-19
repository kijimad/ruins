package lifecycle

import (
	"errors"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/formula"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// MoveToBackpack はエンティティをバックパックに移動する。
// 1個1エンティティなので統合はしない。同一スタックの束ねは表示側が stackKey で行う。
func MoveToBackpack(world w.World, entity ecs.Entity, owner ecs.Entity) error {
	clearLocation(world, entity)
	world.Components.LocationInBackpack.Add(entity, &gc.LocationInBackpack{Owner: owner})
	ensureRemoved(world.Components.GridElement, entity)
	EnsureMarker(world, world.Components.StatsChanged, owner, &gc.StatsChanged{})
	EnsureMarker(world, world.Components.WeightDirty, owner, &gc.WeightDirty{})
	return nil
}

// MoveUnitsToBackpack は rep と同一スタックのうち count 個をバックパックへ移す。移せた個数を返す。
// 束を丸ごと移すときは束の数を渡す
// 同一スタックの実体は呼び出し時点の世界から束ね直す。前フレームの一覧から実体列を持ち越すと
// 消えた実体が混ざりうるため、呼び出し側は代表だけを渡す
func MoveUnitsToBackpack(world w.World, rep ecs.Entity, count int, owner ecs.Entity) (int, error) {
	return MoveMembersToBackpack(world, query.StackUnits(world, rep, count), owner)
}

// MoveUnitsToStorage は rep と同一スタックのうち count 個を収納へ移す。移せた個数を返す。
// 容量判定は呼び出し側が事前に行う
func MoveUnitsToStorage(world w.World, rep ecs.Entity, count int, storage ecs.Entity) (int, error) {
	return MoveMembersToStorage(world, query.StackUnits(world, rep, count), storage)
}

// MoveUnitsToField は rep と同一スタックのうち count 個を指定タイルへ落とす。移した個数を返す
func MoveUnitsToField(world w.World, rep ecs.Entity, count int, coord plane.Coord[consts.Tile], previousOwner ecs.Entity) int {
	return MoveMembersToField(world, query.StackUnits(world, rep, count), coord, previousOwner)
}

// MoveMembersToBackpack は members を全てバックパックへ移す。移せた個数を返す。
// 束からの移動は MoveUnitsTo* が代表から切り出して委譲する。実体列を直接受けるこの層は、
// スタックに限らない一括移動や、移した実体を戻す巻き戻しが使う。移動先の詳細だけをここに集約する。
func MoveMembersToBackpack(world w.World, members []ecs.Entity, owner ecs.Entity) (int, error) {
	moved := 0
	var errs []error
	for _, member := range members {
		if err := MoveToBackpack(world, member, owner); err != nil {
			errs = append(errs, err)
			continue
		}
		moved++
	}
	return moved, errors.Join(errs...)
}

// MoveMembersToStorage は members を全て収納へ移す。移せた個数を返す。容量判定は呼び出し側が事前に行う。
func MoveMembersToStorage(world w.World, members []ecs.Entity, storage ecs.Entity) (int, error) {
	moved := 0
	var errs []error
	for _, member := range members {
		if err := MoveToStorage(world, member, storage); err != nil {
			errs = append(errs, err)
			continue
		}
		moved++
	}
	return moved, errors.Join(errs...)
}

// MoveMembersToField は members を全て指定タイルへ落とす。各個体に GridElement を付け、床の同一スタックへ束ねる。
// GridElement 付与を移動と対にしてここへ集約し、片方だけ忘れて床に出ないバグを防ぐ。移した個数を返す。
func MoveMembersToField(world w.World, members []ecs.Entity, coord plane.Coord[consts.Tile], previousOwner ecs.Entity) int {
	for _, member := range members {
		MoveToField(world, member, &previousOwner)
		world.Components.GridElement.Add(member, &gc.GridElement{Coord: coord})
	}
	return len(members)
}

// MoveToEquip はエンティティを指定スロットに装備する
func MoveToEquip(world w.World, entity ecs.Entity, owner ecs.Entity, slot gc.EquipmentSlotNumber) {
	clearLocation(world, entity)
	world.Components.LocationEquipped.Add(entity, &gc.LocationEquipped{
		Owner:         owner,
		EquipmentSlot: slot,
	})
	ensureRemoved(world.Components.GridElement, entity)
	refitOwner(world, owner)
	EnsureMarker(world, world.Components.StatsChanged, owner, &gc.StatsChanged{})
	EnsureMarker(world, world.Components.WeightDirty, owner, &gc.WeightDirty{})
}

// MoveToField はエンティティをフィールドに移動する。
// previousOwnerは移動元の所有者で、nilでなければWeightDirtyマーカーを付与する。
// 新規生成時など前のOwnerが存在しない場合はnilを渡す
func MoveToField(world w.World, entity ecs.Entity, previousOwner *ecs.Entity) {
	clearLocation(world, entity)
	world.Components.LocationOnField.Add(entity, &gc.LocationOnField{})
	// フィールド配置ではGridElement（座標）を残す
	if previousOwner != nil {
		EnsureMarker(world, world.Components.WeightDirty, *previousOwner, &gc.WeightDirty{})
		// 所有者からフィールドへ移す実行時の移送は現ステージに属す。すぐ現ステージへ束縛し、
		// 置いた物が総重量など現ステージのクエリに即座に乗るようにする。次の swap を待つ遅延束縛
		// では、内部で置いた物が退場するまで総重量に現れない。
		// 生成時のフィールド生成は previousOwner が nil で来るのでここを通らず、生成後の
		// stage.Bind に束縛を委ねる。生成中は CurrentStage がまだ旧ステージなので誤束縛を避ける。
		if d := query.GetDungeon(world); d != nil {
			// entity は直前に LocationOnField を付けたので生存が保証され、Upsert は失敗しない
			_ = gc.Upsert(world.ECS, world.Components.StageBound, entity, &gc.StageBound{Key: d.CurrentStage})
		}
	}
}

// SpillStorageItems は収納の中身をすべて指定タイルのフィールドへ落とす。
// 収納エンティティを取り壊す前に呼び、中身が孤児化するのを防ぐ
func SpillStorageItems(world w.World, storage ecs.Entity, x consts.Tile, y consts.Tile) {
	// クエリ走査中の構造変更を避けるため、先に集めてから移動する
	var items []ecs.Entity
	q := ecs.NewFilter1[gc.LocationInStorage](world.ECS).Query()
	for q.Next() {
		entity := q.Entity()
		if world.Components.LocationInStorage.Get(entity).Owner == storage {
			items = append(items, entity)
		}
	}
	for _, item := range items {
		world.Components.GridElement.Add(item, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: x, Y: y}})
		MoveToField(world, item, &storage)
	}
}

// MoveToStorage はエンティティを収納に移動する。
// 1個1エンティティなので統合はしない。同一スタックの束ねは表示側が stackKey で行う。
func MoveToStorage(world w.World, entity ecs.Entity, storage ecs.Entity) error {
	clearLocation(world, entity)
	world.Components.LocationInStorage.Add(entity, &gc.LocationInStorage{Owner: storage})
	ensureRemoved(world.Components.GridElement, entity)
	EnsureMarker(world, world.Components.WeightDirty, storage, &gc.WeightDirty{})
	return nil
}

// UnequipAll はプレイヤーの装備中アイテムを全てバックパックに移動する
func UnequipAll(world w.World, playerEntity ecs.Entity) error {
	var equipped []ecs.Entity
	equippedQuery := ecs.NewFilter1[gc.LocationEquipped](world.ECS).Query()
	for equippedQuery.Next() {
		entity := equippedQuery.Entity()
		loc := world.Components.LocationEquipped.Get(entity)
		if loc.Owner == playerEntity {
			equipped = append(equipped, entity)
		}
	}

	for _, item := range equipped {
		if err := MoveToBackpack(world, item, playerEntity); err != nil {
			return err
		}
	}
	return nil
}

// EnsureMarker はマーカーコンポーネントを冪等に付与する。
// エンティティが死亡している場合や既に付与済みの場合は何もしない。
// Arkは死亡エンティティへの付与と二重付与でパニックするため、ここで吸収する
func EnsureMarker[T any](world w.World, comp *ecs.Map[T], entity ecs.Entity, data *T) {
	if !world.ECS.Alive(entity) {
		return
	}
	if !comp.Has(entity) {
		comp.Add(entity, data)
	}
}

// ensureRemoved はコンポーネントを保持している場合のみ取り除く。
// Arkは不在コンポーネントのRemoveでパニックするため、ここで吸収する
func ensureRemoved[T any](comp *ecs.Map[T], entity ecs.Entity) {
	if comp.Has(entity) {
		comp.Remove(entity)
	}
}

// clearLocation はエンティティの既存の位置コンポーネントをすべて取り除く。
// 排他制御のため、新しい位置を設定する前に呼ぶ（内部用）。
// 移動元にOwnerがある場合はそのOwnerに WeightDirty マーカーを付与する。装備とモジュールなら StatsChanged も付ける。
// 装備かモジュールを外したら、位置を外したあとに持ち主の上限を合わせ直す
func clearLocation(world w.World, entity ecs.Entity) {
	var refit []ecs.Entity
	if world.Components.LocationInBackpack.Has(entity) {
		owner := world.Components.LocationInBackpack.Get(entity).Owner
		EnsureMarker(world, world.Components.WeightDirty, owner, &gc.WeightDirty{})
		// バックパックの灯りも持ち主を照らすので、出ていけば写し直させる
		if world.Components.LightSource.Has(entity) {
			EnsureMarker(world, world.Components.StatsChanged, owner, &gc.StatsChanged{})
		}
	}
	if world.Components.LocationEquipped.Has(entity) {
		owner := world.Components.LocationEquipped.Get(entity).Owner
		refit = append(refit, owner)
		EnsureMarker(world, world.Components.StatsChanged, owner, &gc.StatsChanged{})
		EnsureMarker(world, world.Components.WeightDirty, owner, &gc.WeightDirty{})
	}
	if world.Components.LocationInStorage.Has(entity) {
		owner := world.Components.LocationInStorage.Get(entity).Owner
		EnsureMarker(world, world.Components.WeightDirty, owner, &gc.WeightDirty{})
	}
	if world.Components.LocationInstalled.Has(entity) {
		owner := world.Components.LocationInstalled.Get(entity).Owner
		refit = append(refit, owner)
		EnsureMarker(world, world.Components.StatsChanged, owner, &gc.StatsChanged{})
		EnsureMarker(world, world.Components.WeightDirty, owner, &gc.WeightDirty{})
	}

	ensureRemoved(world.Components.LocationInBackpack, entity)
	ensureRemoved(world.Components.LocationEquipped, entity)
	ensureRemoved(world.Components.LocationOnField, entity)
	ensureRemoved(world.Components.LocationInStorage, entity)
	ensureRemoved(world.Components.LocationInstalled, entity)
	for _, owner := range refit {
		refitOwner(world, owner)
	}
}

// MoveToInstalled はモジュールアイテムをキューブの指定スロットへ装着する。
func MoveToInstalled(world w.World, entity ecs.Entity, cube ecs.Entity, slot int) {
	clearLocation(world, entity)
	world.Components.LocationInstalled.Add(entity, &gc.LocationInstalled{Owner: cube, Slot: slot})
	ensureRemoved(world.Components.GridElement, entity)
	refitOwner(world, cube)
	EnsureMarker(world, world.Components.StatsChanged, cube, &gc.StatsChanged{})
	EnsureMarker(world, world.Components.WeightDirty, cube, &gc.WeightDirty{})
}

// errPlayerNotPlaceable は座標・スプライト・カメラのそろったプレイヤーがいないときに返す
var errPlayerNotPlaceable = errors.New("no player entity with required components found")

// MovePlayerToPosition は既存のプレイヤーエンティティを指定位置に移動させる
func MovePlayerToPosition(world w.World, pos plane.Coord[consts.Tile]) error {
	var playerEntity ecs.Entity
	var found bool

	// query.GetPlayerEntity でなくフィルタで探す。後続の Get が座標・スプライト・カメラの
	// 存在を前提にするため、4成分そろったプレイヤーだけをここで担保する。
	// プレイヤーは1体なので最初の1件で確定し、残りの走査を打ち切る
	playerQuery := ecs.NewFilter4[gc.Player, gc.GridElement, gc.SpriteRender, gc.Camera](world.ECS).Query()
	if playerQuery.Next() {
		playerEntity = playerQuery.Entity()
		found = true
		playerQuery.Close()
	}
	if !found {
		return errPlayerNotPlaceable
	}

	// プレイヤーの位置を更新する
	gridElement := world.Components.GridElement.Get(playerEntity)
	gridElement.X = pos.X
	gridElement.Y = pos.Y

	// カメラ位置も同期する
	camera := world.Components.Camera.Get(playerEntity)
	camera.Pos = consts.TileCenterToWorld(pos)
	camera.Target = camera.Pos

	return nil
}

// RemoveItem はアイテムを消す。位置を外してから消すので、持ち主の上限も合わせ直す
func RemoveItem(world w.World, item ecs.Entity) {
	clearLocation(world, item)
	world.ECS.RemoveEntity(item)
}

// refitOwner は持ち主の装備やモジュールが変わったときに、上限と、上限を超えた今の値を合わせ直す。
// 遊びの中で能力値が変わるのは装備の出し入れだけなので、呼ぶのは位置を変える関数だけになる。
// 古い位置を外したあとと、新しい位置を付けたあとに呼ぶ。
// 始めるときに職業で能力値を書き換えたあとは FullRecover が上限を作り直す
func refitOwner(world w.World, owner ecs.Entity) {
	refitPools(world, owner)
	clampEnergyStore(world, owner)
}

// refitPools は HP と AP の上限を能力値から作り直し、上限を超えた今の値を切り詰める
func refitPools(world w.World, owner ecs.Entity) {
	abils, ok := query.AbilitiesOf(world, owner)
	if !ok {
		return
	}
	if world.Components.HP.Has(owner) {
		hp := world.Components.HP.Get(owner)
		hp.Max = formula.CalcHP(abils.Vitality.Total(), abils.Strength.Total(), abils.Sensation.Total())
		hp.Current = min(hp.Max, hp.Current)
	}
	if world.Components.TurnBased.Has(owner) {
		ap := &world.Components.TurnBased.Get(owner).AP
		ap.Max = query.CalculateMaxActionPoints(world, owner)
		ap.Current = min(ap.Max, ap.Current)
	}
}

// clampEnergyStore はためた量を上限で切り詰める。モジュールを外すとキューブの上限が下がる
func clampEnergyStore(world w.World, owner ecs.Entity) {
	if capacity, ok := query.EnergyCapacity(world, owner); ok && world.Components.EnergyStore.Has(owner) {
		store := world.Components.EnergyStore.Get(owner)
		store.Amount = min(store.Amount, capacity)
	}
}

// Destroy は entities と、それらが持つ物を world から消す。持つ物は収納の中身・装着したモジュール・バックパックの中身・
// 装備で、持つ物がさらに持つ物もたどって消す。持つ物は GridElement を持たず、座標やステージで集める走査に載らないので、
// 持ち主だけを消すと死んだ持ち主を指す孤児として world に残り、セーブに溜まる。足元へ出したい物は、呼ぶ前に移しておく。
// 生きていない実体は飛ばす
func Destroy(world w.World, entities []ecs.Entity) {
	if len(entities) == 0 {
		return
	}
	doomed := make(map[ecs.Entity]bool, len(entities))
	order := make([]ecs.Entity, 0, len(entities))
	for _, e := range entities {
		if !doomed[e] {
			doomed[e] = true
			order = append(order, e)
		}
	}
	for grew := true; grew; {
		grew = false
		for _, e := range ownedBy(world, doomed) {
			if !doomed[e] {
				doomed[e] = true
				order = append(order, e)
				grew = true
			}
		}
	}
	for _, e := range order {
		if world.ECS.Alive(e) {
			world.ECS.RemoveEntity(e)
		}
	}
}

// ownedBy は owners のどれかを持ち主とする物を返す
func ownedBy(world w.World, owners map[ecs.Entity]bool) []ecs.Entity {
	var out []ecs.Entity
	out = appendOwned(world, owners, out, func(l *gc.LocationInStorage) ecs.Entity { return l.Owner })
	out = appendOwned(world, owners, out, func(l *gc.LocationInstalled) ecs.Entity { return l.Owner })
	out = appendOwned(world, owners, out, func(l *gc.LocationInBackpack) ecs.Entity { return l.Owner })
	out = appendOwned(world, owners, out, func(l *gc.LocationEquipped) ecs.Entity { return l.Owner })
	return out
}

func appendOwned[L any](world w.World, owners map[ecs.Entity]bool, out []ecs.Entity, owner func(*L) ecs.Entity) []ecs.Entity {
	q := ecs.NewFilter1[L](world.ECS).Query()
	for q.Next() {
		if owners[owner(q.Get())] {
			out = append(out, q.Entity())
		}
	}
	return out
}
