package states

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/activity"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// busyBarYDiv は続く作業の表示の中心を、画面の高さのこの分の1に置く。中央より上にし、足元のプレイヤーに重ねない
const busyBarYDiv = 3

// newWait は待ちの表示の部品を作る。UI の資源が無ければ nil を返す
func newWait(world w.World) *hud.Wait {
	res := world.Resources.UIResources
	if res.Text == nil {
		return nil
	}
	return hud.NewWait(res.Text.BodyFace, res.GaugeFill)
}

// waitClock は待ちの表示を出し始めた Update の回数を覚え、文言の末尾の点を出し始めから数えさせる
type waitClock struct {
	start   int64
	running bool
}

// elapsed は今の Update の回数 now と、待ちの表示を出すかどうか showing を受け、出し始めてからの回数を返す。
// 出さないあいだは数え直しに備えて止める
func (c *waitClock) elapsed(now int64, showing bool) int64 {
	if !showing {
		c.running = false
		return 0
	}
	if !c.running {
		c.running = true
		c.start = now
	}
	return now - c.start
}

// animationNow は待ちの表示を動かす今の Update の回数を返す。アニメーションを止める設定では動かさないよう0にする
func animationNow(world w.World) int64 {
	if world.Resources.Config.DisableAnimation {
		return 0
	}
	return ebiten.Tick()
}

// drawBusy はプレイヤーが続ける作業があれば、その文言とバーを中央より上に直に描く
func drawBusy(world w.World, screen *ebiten.Image, clock *waitClock) {
	wt := newWait(world)
	if wt == nil {
		return
	}
	var label i18n.Msgid
	var ratio float64
	ok := false
	if player, err := query.GetPlayerEntity(world); err == nil {
		label, ratio, ok = activity.BusyStatus(world, player)
	}
	tick := clock.elapsed(animationNow(world), ok)
	if !ok {
		return
	}
	b := screen.Bounds()
	wt.DrawBar(uicore.NewEbitenCanvas(screen), query.T(world, label), ratio, tick, image.Pt(b.Dx()/2, b.Dy()/busyBarYDiv))
}
