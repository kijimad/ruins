package states

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/activity"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

const (
	// waitPanelTopDiv は待ちの表示の上端を、画面の高さのこの分の1に置く。中央より上にし、足元のプレイヤーに重ねない
	waitPanelTopDiv = 3
	// savingTopDiv はセーブ中の表示の上端を、画面の高さのこの分の1に置く。右上の階の表示の下に来る
	savingTopDiv = 10
)

// waitPanel は待ちの表示に出す中身
type waitPanel struct {
	label    string
	progress hud.WaitProgress
}

// waitPanelOf はプレイヤーが続ける作業の文言とバーを返す。待つ作業が無ければ ok は偽
func waitPanelOf(world w.World) (waitPanel, bool) {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return waitPanel{}, false
	}
	label, ratio, ok := activity.WaitStatus(world, player)
	if !ok {
		return waitPanel{}, false
	}
	return waitPanel{label: query.T(world, label), progress: hud.WaitBar{Ratio: ratio}}, true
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

// drawWaitPanel は続く作業の待ちの表示を画面の上寄りの中央に描く。複数のターンを早送りする作業のあいだ、
// 何を待っているかを出し、画面が止まったように見えないようにする
func drawWaitPanel(world w.World, screen *ebiten.Image) {
	p, ok := waitPanelOf(world)
	wt := newWait(world)
	if !ok || wt == nil {
		return
	}
	b := screen.Bounds()
	wt.DrawPanel(uicore.NewEbitenCanvas(screen), p.label, p.progress, spinnerPhase(world), b.Dx()/2, b.Dy()/waitPanelTopDiv)
}

// drawSavingIndicator は保存を進めているあいだ、画面の右上にセーブ中とスピナーを小さく出す。保存は眠りなどの
// 作業と並んで進むので、中央の待ちの表示とは分け、作業の表示を隠さない
func drawSavingIndicator(world w.World, screen *ebiten.Image) {
	wt := newWait(world)
	if wt == nil {
		return
	}
	b := screen.Bounds()
	wt.DrawBadge(uicore.NewEbitenCanvas(screen), query.T(world, "Saving..."), spinnerPhase(world), b.Dx(), b.Dy()/savingTopDiv)
}
