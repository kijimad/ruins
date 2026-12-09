package activity

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/i18n"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// busyReporter は、プレイヤーが続けるあいだ画面に文言とバーを出す作業が満たす。続く作業は複数のターンを早送りで進めるので、
// 出さないと画面が止まったように見える。満たさない作業は出さない
type busyReporter interface {
	busy(comp *gc.Activity, actor ecs.Entity, world w.World) (label i18n.Msgid, ratio float64)
}

// BusyStatus は actor が続けている作業の、待つあいだ出す文言と進み具合を返す。進み具合は 0 から 1。
// 作業をしていないか、作業が busyReporter を満たさなければ ok は偽
func BusyStatus(world w.World, actor ecs.Entity) (label i18n.Msgid, ratio float64, ok bool) {
	comp := query.GetActivity(world, actor)
	if comp == nil || !IsActive(comp) {
		return "", 0, false
	}
	behavior, err := GetBehavior(comp.BehaviorName)
	if err != nil {
		return "", 0, false
	}
	r, isBusy := behavior.(busyReporter)
	if !isBusy {
		return "", 0, false
	}
	label, ratio = r.busy(comp, actor, world)
	return label, max(0, min(ratio, 1)), true
}

// progressRatio は Progress を Max まで溜めると終わる作業の、溜まった割合を返す
func progressRatio(comp *gc.Activity) float64 {
	if comp.Progress.Max <= 0 {
		return 0
	}
	return float64(comp.Progress.Current) / float64(comp.Progress.Max)
}
