package worldstream

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"

	"github.com/mlange-42/ark/ecs"
)

// TranslateAllEntities は GridElement を持つ全エンティティの位置と、SoloAI の縄張りや見回りの中心 Origin を dx,dy タイル平行移動する。
//
// 帯シフト時のリベースの原子操作。リベースはプレイヤーを帯の中央へ戻し、帯ローカル座標を有界に保つ。
// バックパック/装備アイテムは GridElement を持たないため対象外で、クエリで自然に除外される。
// コンポーネント値の書き換えのみでアーキタイプは変えないため、クエリ反復中の更新で安全。
func TranslateAllEntities(world w.World, dx, dy consts.Tile) {
	// 帯シフトは現ステージ(帯)だけを動かす。退避中ステージの座標は動かさない
	q := query.ActiveFilter1[gc.GridElement](world).Query()
	for q.Next() {
		grid := world.Components.GridElement.Get(q.Entity())
		grid.X += dx
		grid.Y += dy
	}
	// 縄張りの中心も座標なので、実体と同じだけずらす
	aq := query.ActiveFilter1[gc.SoloAI](world).Query()
	for aq.Next() {
		solo := aq.Get()
		solo.Origin.X += dx
		solo.Origin.Y += dy
	}
}

// ReleaseTerritoriesOutside は縄張りの中心が帯の外、すなわち Y が [0, height) の外へ出た縄張りの敵を、うろつく敵にする。
// スポナーが帯の外へ流れた後に帯へ残った巣の敵が、帯の端へ寄って立ち尽くさないようにする。スポナーが消えたかを別に
// 覚えずに、中心が帯の外かで導く
func ReleaseTerritoriesOutside(world w.World, height consts.Tile) {
	q := query.ActiveFilter1[gc.SoloAI](world).Query()
	for q.Next() {
		solo := q.Get()
		if solo.Movement == rawschema.Territorial && (solo.Origin.Y < 0 || solo.Origin.Y >= height) {
			solo.Movement = rawschema.Wander
		}
	}
}

// RemoveEntitiesInYRange は GridElement.Y が [loY, hiY) にあるエンティティを削除する。
//
// 帯シフト時の南端チャンク破棄の原子操作で、破棄対象の領域を消去する。keep が true を返す
// エンティティは削除しない。プレイヤーなど残すべきものが該当する。削除した数を返す。
// 反復中の削除を避けるため、対象を収集してから削除する。
func RemoveEntitiesInYRange(world w.World, loY, hiY consts.Tile, keep func(ecs.Entity) bool) int {
	var toRemove []ecs.Entity
	// 南端チャンク破棄は現ステージ(帯)だけが対象。退避中ステージは消さない
	q := query.ActiveFilter1[gc.GridElement](world).Query()
	for q.Next() {
		entity := q.Entity()
		grid := world.Components.GridElement.Get(entity)
		if grid.Y < loY || grid.Y >= hiY {
			continue
		}
		if keep != nil && keep(entity) {
			continue
		}
		toRemove = append(toRemove, entity)
	}
	// 消える所有者の収納在庫も道連れにする。商人の在庫は GridElement を持たず座標カリングでは
	// 拾われないため、所有者を消すときに一緒に消さないと死んだ所有者を指す孤児になり、serde で保存され蓄積する
	lifecycle.RemoveOwnedEntities(world, toRemove)

	for _, entity := range toRemove {
		if world.ECS.Alive(entity) {
			world.ECS.RemoveEntity(entity)
		}
	}
	return len(toRemove)
}

// KeepPlayer は「プレイヤーは残す」keep 述語を返す。
// 南端破棄でプレイヤーを巻き込まないための定型。
func KeepPlayer(world w.World) func(ecs.Entity) bool {
	return func(entity ecs.Entity) bool {
		return world.Components.Player.Has(entity)
	}
}
