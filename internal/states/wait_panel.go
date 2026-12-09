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

// waitBarYDiv は続く作業の表示の中心を、画面の高さのこの分の1に置く。中央より上にし、足元のプレイヤーに重ねない
const waitBarYDiv = 3

// waitPanel は待ちの表示に出す中身
type waitPanel struct {
	label string
	ratio float64
}

// waitPanelOf はプレイヤーが続ける作業の文言とバーを返す。待つ作業が無ければ ok は偽
func waitPanelOf(world w.World) (waitPanel, bool) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return waitPanel{}, false
	}
	label, ratio, ok := activity.PlayerWaitStatus(world, player)
	if !ok {
		return waitPanel{}, false
	}
	return waitPanel{label: query.T(world, label), ratio: ratio}, true
}

// newWait は待ちの表示の部品を作る。UI の資源が無ければ nil を返す
func newWait(world w.World) *hud.Wait {
	res := world.Resources.UIResources
	if res.Text == nil {
		return nil
	}
	return hud.NewWait(res.Text.BodyFace, res.GaugeFill)
}

// spinnerPhase はスピナーの明るい点の番号を返す。アニメーションを止める設定では動かさない
func spinnerPhase(world w.World) int {
	if world.Resources.Config.DisableAnimation {
		return 0
	}
	return hud.SpinnerPhase(ebiten.Tick())
}

// drawWait はプレイヤーが続ける作業があれば、その文言とバーを中央より上に直に描く
func drawWait(world w.World, screen *ebiten.Image) {
	wt := newWait(world)
	if wt == nil {
		return
	}
	p, ok := waitPanelOf(world)
	if !ok {
		return
	}
	b := screen.Bounds()
	wt.DrawBar(uicore.NewEbitenCanvas(screen), p.label, p.ratio, image.Pt(b.Dx()/2, b.Dy()/waitBarYDiv))
}
