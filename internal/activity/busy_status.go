package activity

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/i18n"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// progressReporter はバーの割合を自分で返す作業が満たす。多くの作業は毎ターン Progress を溜め、Max に達すると終わるので、
// 割合は Progress の溜まり具合で足りる。眠りは疲労が抜けきると終わり、Progress が終わりまでの距離を表さないので、これで割合を返す
type progressReporter interface {
	progress(comp *gc.Activity, actor ecs.Entity, world w.World) float64
}

// BusyStatus は actor が続けている作業の、待つあいだ出す文言と進み具合を返す。進み具合は 0 から 1。
// 作業をしていないか、作業が文言を持たなければ ok は偽
func BusyStatus(world w.World, actor ecs.Entity) (label i18n.Msgid, ratio float64, ok bool) {
	comp := query.GetActivity(world, actor)
	if comp == nil || !IsActive(comp) {
		return "", 0, false
	}
	behavior, err := GetBehavior(comp.BehaviorName)
	if err != nil {
		return "", 0, false
	}
	label = behavior.Info().BusyLabel
	if label == "" {
		return "", 0, false
	}
	if r, isReporter := behavior.(progressReporter); isReporter {
		return label, clamp01(r.progress(comp, actor, world)), true
	}
	if comp.Progress.Max <= 0 {
		return label, 0, true
	}
	return label, clamp01(float64(comp.Progress.Current) / float64(comp.Progress.Max)), true
}

func clamp01(v float64) float64 {
	return max(0, min(v, 1))
}
