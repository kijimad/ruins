package systems

import (
	"fmt"

	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/logger"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// DeadCleanupSystem は Dead を持つ敵・置物・飾りを消す。プレイヤーは消さない。
// 消す前に、ドロップ・持ち物・収納の中身・跡を足元に出す
type DeadCleanupSystem struct{}

// String はシステム名を返す
// schedule.System を満たす
func (sys DeadCleanupSystem) String() string {
	return "DeadCleanupSystem"
}

// Update は Dead を持つ実体を、足元に落とし物と跡を出してから消す
// schedule.System を満たす
func (sys *DeadCleanupSystem) Update(world w.World) error {
	logger := logger.New(logger.CategorySystem)

	// Deadコンポーネントを持つエンティティを検索
	var toDelete []ecs.Entity
	deadQuery := query.ActiveFilter1[gc.Dead](world).Without(ecs.C[gc.Player]()).Query()
	for deadQuery.Next() {
		entity := deadQuery.Entity()
		toDelete = append(toDelete, entity)
	}

	// 死亡エンティティのアクティビティをキャンセルする
	for _, entity := range toDelete {
		if query.GetActivity(world, entity) != nil {
			activity.CancelActivity(entity, "death", world)
		}
	}

	rawMaster := world.Resources.RawMaster

	for _, entity := range toDelete {
		// member の行がドロップ表を持つ実体だけがドロップする
		member, ok, err := query.MemberRowOf(world, entity)
		if err != nil {
			return fmt.Errorf("failed to get member row: %w", err)
		}
		if !ok || member.DropTableId == nil {
			continue
		}
		if !world.Components.GridElement.Has(entity) {
			continue
		}

		gridElement := world.Components.GridElement.Get(entity)

		// 表の id はロード時に参照検証済みで、ここで失敗するのは整合性バグ
		dropTable, err := raw.GetDropTable(rawMaster, *member.DropTableId)
		if err != nil {
			return fmt.Errorf("failed to get drop table: %w", err)
		}

		// アイテム選択
		itemID, err := raw.SelectDropByWeight(dropTable, world.Resources.Config.RNG)
		if err != nil {
			return err
		}
		// ドロップしない
		if itemID == "" {
			continue
		}

		// フィールドにアイテムをスポーン。アイテムの id はロード時に参照検証済み
		_, err = lifecycle.SpawnFieldItem(world, itemID, gridElement.X, gridElement.Y, 1)
		if err != nil {
			return fmt.Errorf("failed to spawn drop item: %w", err)
		}
		logger.Debug("spawn drop item", "item", itemID, "x", gridElement.X, "y", gridElement.Y)
	}

	// 撃破統計: 除去する敵を run 統計へ加算する
	if stats := query.GetRunStats(world); stats != nil {
		for _, entity := range toDelete {
			if world.Components.FactionEnemy.Has(entity) {
				stats.EnemiesKilled++
			}
		}
	}

	// 死亡エンティティのバックパック内アイテムをフィールドにドロップする。
	// クエリ走査中の構造変更を避けるため先に集め、フィールドへの一括移動は移動口に委ねる
	for _, entity := range toDelete {
		if !world.Components.GridElement.Has(entity) {
			continue
		}
		coord := world.Components.GridElement.Get(entity).Coord
		// 収納 prop を壊した時に中身を足元へ出し、失わせない
		if world.Components.StorageCapacity.Has(entity) {
			lifecycle.SpillStorageItems(world, entity, coord.X, coord.Y)
		}
		owner := entity
		var items []ecs.Entity
		backpackQuery := ecs.NewFilter1[gc.LocationInBackpack](world.ECS).Query()
		for backpackQuery.Next() {
			item := backpackQuery.Entity()
			if world.Components.LocationInBackpack.Get(item).Owner == owner {
				items = append(items, item)
			}
		}
		lifecycle.MoveMembersToField(world, items, coord, owner)
	}

	// 跡を置く。ドロップの loop は落とす物の無い実体を飛ばすので、それとは別に全ての実体を見る
	for _, entity := range toDelete {
		if err := placeRemains(world, entity); err != nil {
			return err
		}
	}

	lifecycle.Destroy(world, toDelete)

	if len(toDelete) > 0 {
		logger.Debug("Dead cleanup completed", "deleted_count", len(toDelete))
	}

	return nil
}

// placeRemains は死んだ実体 e の行が持つ跡を、e の座標へ置く。そのマスにすでに跡があれば置かない。
// 置物の行か member の行から生まれた実体だけが跡を持つ。キューブに置いた設備はアイテムの行から作られるので飛ばす
func placeRemains(world w.World, e ecs.Entity) error {
	if !world.Components.GridElement.Has(e) {
		return nil
	}
	raws := world.Resources.RawMaster
	var remainsID *rawschema.RemainsId
	switch {
	case world.Components.PropSource.Has(e):
		prop, err := raw.GetProp(raws, world.Components.PropSource.Get(e).ID)
		if err != nil {
			return fmt.Errorf("failed to get prop for remains: %w", err)
		}
		remainsID = prop.RemainsId
	case world.Components.MemberSource.Has(e):
		member, err := raw.FindMember(raws, world.Components.MemberSource.Get(e).ID)
		if err != nil {
			return fmt.Errorf("failed to get member for remains: %w", err)
		}
		remainsID = member.RemainsId
	default:
		return nil
	}
	if remainsID == nil {
		return nil
	}
	coord := world.Components.GridElement.Get(e).Coord
	if _, ok := query.RemainsAt(world, coord); ok {
		return nil
	}
	if _, err := lifecycle.SpawnRemains(world, *remainsID, coord); err != nil {
		return fmt.Errorf("failed to spawn remains: %w", err)
	}
	return nil
}
