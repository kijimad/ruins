package gameaction

import (
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/i18n"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// ConsumeCharge は item の耐久を amount 減らす。0になれば item を消す。
// ログは尽きたときだけ出す。減っていく途中はゲージで見せる
func ConsumeCharge(world w.World, item ecs.Entity, amount int) {
	charge := world.Components.Charge.Get(item)
	charge.Current = max(charge.Current-amount, 0)
	if charge.Current > 0 {
		return
	}
	if owner, carried := query.Carrier(world, item); carried && world.Components.Player.Has(owner) {
		logItem(world, item, "%s is used up.")
	}
	lifecycle.RemoveItem(world, item)
}

// logItem は item の名前を埋めたログを1行出す
func logItem(world w.World, item ecs.Entity, msgid i18n.Msgid) {
	name := gamelog.Tag("item", query.GetEntityName(item, world))
	gamelog.New(query.GetGameLog(world)).Markup(query.T(world, msgid, name)).Log()
}
