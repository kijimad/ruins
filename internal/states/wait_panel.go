package states

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/kijimaD/ruins/internal/activity"
	"github.com/kijimaD/ruins/internal/colors"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

const (
	// waitBarWidth と waitBarHeight は待ちの表示の進み具合のバーの大きさ
	waitBarWidth  = 160
	waitBarHeight = 6
	// waitBarGap は文言とバーのあいだの画素
	waitBarGap = 6
	// waitPanelTopDiv は文言の上端を、画面の高さのこの分の1に置く。中央より上にし、足元のプレイヤーに重ねない
	waitPanelTopDiv = 3
)

// waitPanel は待ちの表示に出す中身。bar が偽ならバーを出さない
type waitPanel struct {
	label string
	ratio float64
	bar   bool
}

// waitPanelOf は今の待ちの中身を返す。保存を待つあいだはセーブ中を出し、それ以外はプレイヤーが続ける作業の文言と進み具合を出す。
// 保存は次の Update で画面を止めるので、作業より先に出す。待つものが無ければ ok は偽
func waitPanelOf(world w.World, saving bool) (waitPanel, bool) {
	if saving {
		return waitPanel{label: query.T(world, "Saving...")}, true
	}
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return waitPanel{}, false
	}
	label, ratio, ok := activity.WaitStatus(world, player)
	if !ok {
		return waitPanel{}, false
	}
	return waitPanel{label: query.T(world, label), ratio: ratio, bar: true}, true
}

// drawWaitPanel は待ちの表示を画面の上寄りの中央に描く。複数のターンを早送りする作業と保存のあいだ、
// 何を待っているかを出し、画面が止まったように見えないようにする
func drawWaitPanel(world w.World, screen *ebiten.Image, saving bool) {
	p, ok := waitPanelOf(world, saving)
	if !ok {
		return
	}
	tr := world.Resources.UIResources.Text
	if tr == nil {
		return
	}
	b := screen.Bounds()
	tw, th := uicore.MeasureText(p.label, tr.BodyFace)
	top := b.Dy() / waitPanelTopDiv
	hud.OutlinedText(uicore.NewEbitenCanvas(screen), p.label, tr.BodyFace, image.Pt((b.Dx()-tw)/2, top), colors.White, theme.HUDTextOutline)
	if !p.bar {
		return
	}
	x := float32(b.Dx()-waitBarWidth) / 2
	y := float32(top + th + waitBarGap)
	vector.FillRect(screen, x-1, y-1, waitBarWidth+2, waitBarHeight+2, theme.HUDTextOutline, false)
	vector.FillRect(screen, x, y, waitBarWidth, waitBarHeight, colors.Gray4, false)
	vector.FillRect(screen, x, y, float32(p.ratio*waitBarWidth), waitBarHeight, colors.White, false)
}
