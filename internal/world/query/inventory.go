package query

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// FindStackInInventory はアイテムの行の id で owner のバックパック内のスタックアイテムを1つ返す。
// クラフトの個数照会や消費の起点に使う。残量を持つ物は新品だけを選び、使いかけの物は材料にしない。
// 食べると病気を起こしうる鮮度の段階の物も選ばない。料理で新しく作った物が、材料の病気を消す近道にならないようにする。
// 鮮度による束の分割は合流側の query.SameStack が担うため、鮮度違いの別束が複数ありうる点に注意する。
func FindStackInInventory(world w.World, owner ecs.Entity, id rawschema.ItemId) (ecs.Entity, bool) {
	q := ecs.NewFilter2[gc.LocationInBackpack, gc.ItemSource](world.ECS).Query()
	for q.Next() {
		loc, source := q.Get()
		entity := q.Entity()
		if loc.Owner == owner && source.ID == id && !partlyUsed(world, entity) && !freshnessMayCauseIllness(world, entity) {
			q.Close()
			return entity, true
		}
	}
	return gc.InvalidEntity, false
}

// freshnessMayCauseIllness は entity の今の鮮度の段階が、食べると病気を起こしうるかを返す。腐らない物は偽。
// 物の行の確率は見ない。見ると新鮮な生の物まで材料に選べなくなる
func freshnessMayCauseIllness(world w.World, entity ecs.Entity) bool {
	stage, ok := FreshnessStageOf(world, entity)
	return ok && world.Resources.NeedDefs.FreshnessOf(stage).IllnessChancePercent > 0
}

// partlyUsed は entity が残りを持ち、上限まで残っていないかを返す
func partlyUsed(world w.World, entity ecs.Entity) bool {
	current, capacity, ok := Remaining(world, entity)
	return ok && capacity > 0 && current < capacity
}

// FindAmmoInInventory は口径タグで owner のバックパック内の弾薬アイテムを検索する。
// raw id が preferID の弾薬があればそれを返し、無ければ口径の合う弾薬のうち一番多い弾種を返す。
// 数が同じなら raw id の辞書順で先の弾種を返す。弾種を raw id で見分けるので、アイテムの行から生まれていない弾薬は対象にしない。
// 弾薬は腐敗も残量も持たず raw id ごとに1束になる前提で、raw id ごとの数を束の数として比べる
func FindAmmoInInventory(world w.World, owner ecs.Entity, ammoTag rawschema.AmmoKindId, preferID rawschema.ItemId) (ecs.Entity, bool) {
	type candidate struct {
		entity ecs.Entity
		count  int
	}
	candidates := map[rawschema.ItemId]*candidate{}
	q := ecs.NewFilter3[gc.LocationInBackpack, gc.Ammo, gc.ItemSource](world.ECS).Query()
	for q.Next() {
		entity := q.Entity()
		if world.Components.LocationInBackpack.Get(entity).Owner != owner || world.Components.Ammo.Get(entity).AmmoTag != ammoTag {
			continue
		}
		id := world.Components.ItemSource.Get(entity).ID
		if id == preferID {
			q.Close()
			return entity, true
		}
		c, ok := candidates[id]
		if !ok {
			c = &candidate{entity: entity}
			candidates[id] = c
		}
		c.count++
	}
	var best *candidate
	for _, id := range slices.Sorted(maps.Keys(candidates)) {
		if best == nil || candidates[id].count > best.count {
			best = candidates[id]
		}
	}
	if best == nil {
		return gc.InvalidEntity, false
	}
	return best.entity, true
}

// LoadedAmmoName は武器に装填中の弾薬の表示名を返す
func LoadedAmmoName(world w.World, fire *gc.Fire) string {
	return T(world, raw.ItemName(world.Resources.RawMaster, fire.LoadedAmmo))
}

// FireStarterOf は owner が火を点けるのに使う火種を返す。使い切りの物、消えている物、働いている物の順に選び、
// 同じ順位なら残りの少ない物を選ぶ。照らしているライターを削らずに済むよう、消えている物から使う。
// 減るのを1つに集め、ほかを満タンのまま束ねられるようにする。油の足りない物は使えない
func FireStarterOf(world w.World, owner ecs.Entity) (ecs.Entity, bool) {
	best := gc.InvalidEntity
	bestRank, bestAmount := 0, gc.EnergyAmount(0)
	q := ecs.NewFilter1[gc.FireStarter](world.ECS).Query()
	for q.Next() {
		e := q.Entity()
		if !CarriedBy(world, e, owner) {
			continue
		}
		rank, amount := 0, gc.EnergyAmount(0)
		if world.Components.EnergyStore.Has(e) {
			amount = world.Components.EnergyStore.Get(e).Amount
			if amount < IgniteEnergyCost {
				continue
			}
			rank = 1
			if IsWorking(world, e) {
				rank = 2
			}
		}
		if best == gc.InvalidEntity || rank < bestRank || (rank == bestRank && amount < bestAmount) {
			best, bestRank, bestAmount = e, rank, amount
		}
	}
	return best, best != gc.InvalidEntity
}

// GetEntityCount は entity が属するスタックの個数を返す。個数は保存せず、同じ所有者かつ
// 同じ位置にある同一スタックのエンティティを数えて導出する。位置が無ければ1になる。
func GetEntityCount(world w.World, entity ecs.Entity) int {
	return len(StackMembers(world, entity))
}

// FormatNameCount は個数が2以上のとき名前の前に個数を置く。1個や非スタックは名前だけを返す。
// メニュー行とログの両方がこの1関数を通し、"個数 名前" の表記を揃える
func FormatNameCount(name string, count int) string {
	if count > 1 {
		return fmt.Sprintf("%d %s", count, name)
	}
	return name
}

// ItemLabel は entity の名前に個数と、残量・鮮度・スイッチの印を添えた表示を返す。印は残量を先にし、数が名前のすぐ後ろに来るようにする。
// 残量の違う物は別の束になり、ゲージだけでは近い残量の束を見分けにくいので数を添える。
// 腐敗食は新鮮以外のとき鮮度を添え、状態を見て食べるか捨てるか判断できるようにする
func ItemLabel(world w.World, entity ecs.Entity, count int) string {
	var label strings.Builder
	label.WriteString(FormatNameCount(GetEntityName(entity, world), count))
	for _, marker := range []string{RemainingMarker(world, entity), FreshnessMarker(world, entity), SwitchMarker(world, entity)} {
		if marker != "" {
			label.WriteString(" (" + marker + ")")
		}
	}
	return label.String()
}

// FormatItemName はアイテムエンティティから名前と個数を取得してフォーマットする。
// 名前はNameコンポーネントから取得し、見つからない場合は "Unknown Item" を返す。
// 表記は FormatNameCount に委ね、個数が2以上のとき "個数 名前" になる
func FormatItemName(world w.World, itemEntity ecs.Entity) string {
	name := T(world, "Unknown Item")
	if nameComp := world.Components.Name.Get(itemEntity); nameComp != nil {
		name = T(world, nameComp.Name)
	}
	return FormatNameCount(name, GetEntityCount(world, itemEntity))
}
