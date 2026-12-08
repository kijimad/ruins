package states

import (
	"image"
	"math"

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
	// waitBarWidth と waitBarHeight は進み具合のバーの大きさ
	waitBarWidth  = 160
	waitBarHeight = 6
	// waitGap は文言とバーかスピナーのあいだの画素
	waitGap = 6
	// waitPanelTopDiv は文言の上端を、画面の高さのこの分の1に置く。中央より上にし、足元のプレイヤーに重ねない
	waitPanelTopDiv = 3
	// spinnerDots と spinnerRadius と spinnerDot はスピナーの点の数と、点を並べる円の半径と、点の大きさ
	spinnerDots   = 8
	spinnerRadius = 11
	spinnerDot    = 4
	// spinnerStepFrames はスピナーの明るい点を1つ進める間隔。Update の回数で数える
	spinnerStepFrames = 6
	// savingMargin はセーブ中の表示と画面の右端、文字とスピナーのあいだの画素
	savingMargin = 16
	// savingTopDiv はセーブ中の表示の上端を、画面の高さのこの分の1に置く。右上の階の表示の下に来る
	savingTopDiv = 10
)

// waitProgress は待ちの進み具合の出し方。進み具合を数えられる待ちは waitBar、数えられない待ちは waitSpinner
type waitProgress interface {
	isWaitProgress()
}

// waitBar は進み具合を 0 から 1 の ratio で数えられる待ち。バーで出す
type waitBar struct {
	ratio float64
}

// waitSpinner は進み具合を数えられない待ち。回るスピナーで出す
type waitSpinner struct{}

func (waitBar) isWaitProgress()     {}
func (waitSpinner) isWaitProgress() {}

// waitPanel は待ちの表示に出す中身
type waitPanel struct {
	label    string
	progress waitProgress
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
	return waitPanel{label: query.T(world, label), progress: waitBar{ratio: ratio}}, true
}

// drawWaitPanel は待ちの表示を画面の上寄りの中央に描く。複数のターンを早送りする作業のあいだ、
// 何を待っているかを出し、画面が止まったように見えないようにする
func drawWaitPanel(world w.World, screen *ebiten.Image) {
	p, ok := waitPanelOf(world)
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
	drawWaitProgress(world, screen, p.progress, b.Dx()/2, top+th+waitGap)
}

// drawSavingIndicator は保存を進めているあいだ、画面の右上にセーブ中とスピナーを小さく出す。保存は眠りなどの
// 作業と並んで進むので、中央の待ちの表示とは分け、作業の表示を隠さない
func drawSavingIndicator(world w.World, screen *ebiten.Image) {
	tr := world.Resources.UIResources.Text
	if tr == nil {
		return
	}
	label := query.T(world, "Saving...")
	tw, th := uicore.MeasureText(label, tr.BodyFace)
	b := screen.Bounds()
	right := b.Dx() - savingMargin
	top := b.Dy() / savingTopDiv
	hud.OutlinedText(uicore.NewEbitenCanvas(screen), label, tr.BodyFace, image.Pt(right-tw, top), colors.White, theme.HUDTextOutline)
	drawWaitProgress(world, screen, waitSpinner{}, right-tw-savingMargin-spinnerRadius, top+th/2-spinnerRadius)
}

// drawWaitProgress は上端 top で横の中央 centerX に、進み具合をバーかスピナーで描く
func drawWaitProgress(world w.World, screen *ebiten.Image, progress waitProgress, centerX, top int) {
	switch p := progress.(type) {
	case waitBar:
		drawProgressBar(screen, centerX, top, p.ratio)
	case waitSpinner:
		drawSpinner(world, screen, centerX, top)
	}
}

// drawProgressBar は上端 top で横の中央 centerX に、進み具合 ratio のバーを描く。ratio は 0 から 1
func drawProgressBar(screen *ebiten.Image, centerX, top int, ratio float64) {
	x := float32(centerX) - waitBarWidth/2
	y := float32(top)
	vector.FillRect(screen, x-1, y-1, waitBarWidth+2, waitBarHeight+2, theme.HUDTextOutline, false)
	vector.FillRect(screen, x, y, waitBarWidth, waitBarHeight, colors.Gray4, false)
	vector.FillRect(screen, x, y, float32(ratio*waitBarWidth), waitBarHeight, colors.White, false)
}

// drawSpinner は上端 top で横の中央 centerX に、円に並べた点のうち1つを明るくしたスピナーを描く。
// 明るい点は Update の回数で進め、描くフレームの速さに依らない。アニメーションを止める設定では動かさない
func drawSpinner(world w.World, screen *ebiten.Image, centerX, top int) {
	lit := 0
	if !world.Resources.Config.DisableAnimation {
		lit = int(ebiten.Tick()) / spinnerStepFrames % spinnerDots
	}
	cx := float64(centerX)
	cy := float64(top + spinnerRadius)
	for i := range spinnerDots {
		angle := 2 * math.Pi * float64(i) / spinnerDots
		x := float32(cx + spinnerRadius*math.Sin(angle) - spinnerDot/2)
		y := float32(cy - spinnerRadius*math.Cos(angle) - spinnerDot/2)
		c := colors.Gray6
		if i == lit {
			c = colors.White
		}
		// 文字と同じく黒い縁を付け、明るい床の上でも点の形を出す
		vector.FillRect(screen, x-1, y-1, spinnerDot+2, spinnerDot+2, theme.HUDTextOutline, false)
		vector.FillRect(screen, x, y, spinnerDot, spinnerDot, c, false)
	}
}
