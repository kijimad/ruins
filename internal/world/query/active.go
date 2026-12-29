package query

import (
	gc "github.com/kijimaD/ruins/internal/components"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// ActiveFilterN は現ステージのエンティティだけを対象にするフィルタを返す。
//
// 共存方式では全ステージのエンティティが同一 world にいる。ステージ跨ぎのシステムが
// 退避中ステージのエンティティを巻き込むと、描画・視界・AI・座標索引が混ざる。
// この関数群は Suspended の除外を1箇所に集約し、各システムが付け忘れないようにする。
// どちらで引くかは、引く物が GridElement を必ず持つかで決める。必ず持つ物は、生の ecs.NewFilterN でなくこれを使う。
// 付け忘れは silent な leak になる。持ち物や収納の中身や装着したモジュールのように GridElement を持たないことがある物は、
// 生のフィルタで引いて InActiveStage で絞る。拾った物は拾ったステージの StageBound を持ったまま持ち主と一緒に移るので、
// 自分の Suspended は所属を表さない。
//
// 追加の除外は返り値へ Without を重ねればよい。ark の Without は除外を累積するので、
// Suspended に上乗せされる。例: ActiveFilter2[A, B](world).Without(ecs.C[gc.Dead]())。
//
// arity 1..4 の重複は ark 自身が Filter1..4 に分かれているのと同じ Go の制約による。
// 可変長の型パラメータが無いので1関数に畳めない。

// suspendedExclude は Suspended だけを除外する共有スライス。
// spread で渡すと毎フレームのホットパスでも再アロケーションを起こさない。
// Without は読み取り専用で受け取るため共有して安全
var suspendedExclude = []ecs.Comp{ecs.C[gc.Suspended]()}

// ActiveFilter1 は現ステージ限定の Filter1 を返す。
func ActiveFilter1[A any](world w.World) *ecs.Filter1[A] {
	return ecs.NewFilter1[A](world.ECS).Without(suspendedExclude...)
}

// ActiveFilter2 は現ステージ限定の Filter2 を返す。
func ActiveFilter2[A, B any](world w.World) *ecs.Filter2[A, B] {
	return ecs.NewFilter2[A, B](world.ECS).Without(suspendedExclude...)
}

// ActiveFilter3 は現ステージ限定の Filter3 を返す。
func ActiveFilter3[A, B, C any](world w.World) *ecs.Filter3[A, B, C] {
	return ecs.NewFilter3[A, B, C](world.ECS).Without(suspendedExclude...)
}

// ActiveFilter4 は現ステージ限定の Filter4 を返す。
func ActiveFilter4[A, B, C, D any](world w.World) *ecs.Filter4[A, B, C, D] {
	return ecs.NewFilter4[A, B, C, D](world.ECS).Without(suspendedExclude...)
}

// placeSearchDepth は置き場所をたどる段数の上限。最も深いのは持ち物の収納の中の物で3段。持ち主が循環してもこの段数で止める
const placeSearchDepth = 4

// InActiveStage は entity が現ステージにあるかを返す。置き場所をたどった先の根が生きていて退避されていなければ真。
// 持ち物と収納の中身は自分の Suspended で絞れない。拾った物は拾ったステージの StageBound を持ったまま持ち主と一緒に移り、
// 収納の中身は StageBound を持たず収納と一緒に退避されないためである。
// 置き場所の無い物も根が自分なので、退避されていなければ真になる。真でも置き場所があるとは限らないので、要る呼び出し側が確かめる
func InActiveStage(world w.World, entity ecs.Entity) bool {
	root, ok := placeRoot(world, entity)
	return ok && !world.Components.Suspended.Has(root)
}

// placeRoot は item の置き場所をたどった先の根を返す。地面の物と置き場所の無い物なら自分、
// 持ち物と装備なら持つ者、収納の中身なら収納、キューブに装着したモジュールならキューブをたどる。たどった先が死んでいるか、段数の上限に達すれば ok は偽
func placeRoot(world w.World, item ecs.Entity) (ecs.Entity, bool) {
	e := item
	for range placeSearchDepth {
		if !world.ECS.Alive(e) {
			return gc.InvalidEntity, false
		}
		switch {
		case world.Components.GridElement.Has(e):
			return e, true
		case world.Components.LocationInBackpack.Has(e):
			e = world.Components.LocationInBackpack.Get(e).Owner
		case world.Components.LocationEquipped.Has(e):
			e = world.Components.LocationEquipped.Get(e).Owner
		case world.Components.LocationInStorage.Has(e):
			e = world.Components.LocationInStorage.Get(e).Owner
		case world.Components.LocationInstalled.Has(e):
			e = world.Components.LocationInstalled.Get(e).Owner
		default:
			return e, true
		}
	}
	return gc.InvalidEntity, false
}
