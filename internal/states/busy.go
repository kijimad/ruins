package states

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/activity"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// busyBarYDiv は続く作業の表示の中心を、画面の高さのこの分の1に置く。中央より上にし、足元のプレイヤーに重ねない
const busyBarYDiv = 3

// busy はプレイヤーが続けている作業について、画面に出す文言と進み具合を持つ
type busy struct {
	label string
	ratio float64
}

// busyOf はプレイヤーが続ける作業の文言とバーを返す。待つ作業が無ければ ok は偽
func busyOf(world w.World) (busy, bool) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return busy{}, false
	}
	label, ratio, ok := activity.BusyStatus(world, player)
	if !ok {
		return busy{}, false
	}
	return busy{label: query.T(world, label), ratio: ratio}, true
}

// newWait は待ちの表示の部品を作る。UI の資源が無ければ nil を返す
func newWait(world w.World) *hud.Wait {
	res := world.Resources.UIResources
	if res.Text == nil {
		return nil
	}
	return hud.NewWait(res.Text.BodyFace, res.GaugeFill)
}

// animationTick は待ちの文言の末尾の点を動かす Update の回数を返す。アニメーションを止める設定では0にする
func animationTick(world w.World) int64 {
	if world.Resources.Config.DisableAnimation {
		return 0
	}
	return ebiten.Tick()
}

// drawBusy はプレイヤーが続ける作業があれば、その文言とバーを中央より上に直に描く
func drawBusy(world w.World, screen *ebiten.Image) {
	wt := newWait(world)
	if wt == nil {
		return
	}
	p, ok := busyOf(world)
	if !ok {
		return
	}
	b := screen.Bounds()
	wt.DrawBar(uicore.NewEbitenCanvas(screen), p.label, p.ratio, animationTick(world), image.Pt(b.Dx()/2, b.Dy()/busyBarYDiv))
}
