package states

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/engine/job"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/widgets/hud"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// LoadingState は待ちの画面を描いてから、手順の列 job を更新ごとに1段ずつ進め、終えたら then が返す遷移へ進む。
// Ebiten は更新と描画を交互に呼ぶので、処理のあいだは直前に描いた待ちの画面が残り、止まって見えない。
// 重い処理は段ごとの重さがまちまちで、進み具合を数えられないので、バーでなくスピナーで出す。重い処理が1回の更新で走るあいだはスピナーも止まる
type LoadingState struct {
	es.BaseState[w.World]
	label i18n.Msgid
	job   *job.Job
	then  func(err error) (es.Transition[w.World], error)
	drawn bool
}

// NewJobState は label の画面で job を1段ずつ進め、終えたら then に job の error を渡して次の遷移を決めるステートを作る。
// 重い処理が次のステートの OnStart にあるときは、段の無い job を渡し、then で次のステートへ切り替える
func NewJobState(label i18n.Msgid, job *job.Job, then func(err error) (es.Transition[w.World], error)) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return &LoadingState{label: label, job: job, then: then}, nil
	}
}

// OnPause はステートが一時停止される際に呼ばれる
func (st *LoadingState) OnPause(_ w.World) error { return nil }

// OnResume はステートが再開される際に呼ばれる
func (st *LoadingState) OnResume(_ w.World) error { return nil }

// OnStart はステートが開始される際に呼ばれる
func (st *LoadingState) OnStart(_ w.World) error { return nil }

// OnStop はステートが停止される際に呼ばれる
func (st *LoadingState) OnStop(_ w.World) error { return nil }

// Update は待ちの画面を描いたあとの更新で、手順を1段進める。手順を終えていれば then の遷移へ進む
func (st *LoadingState) Update(_ w.World) (es.Transition[w.World], error) {
	if !st.drawn {
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	if !st.job.Done() {
		st.job.Step()
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	return st.then(st.job.Err())
}

// Draw は待ちの文字を画面の中央に描き、下にスピナーを描く
func (st *LoadingState) Draw(world w.World, screen *ebiten.Image) error {
	screen.Fill(theme.ScreenBackground)
	if wt := newWait(world); wt != nil {
		b := screen.Bounds()
		label := query.T(world, st.label)
		_, th := uicore.MeasureText(label, world.Resources.UIResources.Text.BodyFace)
		wt.DrawPanel(uicore.NewEbitenCanvas(screen), label, hud.WaitSpinner{}, spinnerPhase(world), b.Dx()/2, (b.Dy()-th)/2)
	}
	st.drawn = true
	return nil
}
