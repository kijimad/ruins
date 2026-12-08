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

// LoadingState は待ちの画面を描いてから重い処理を行い、次のステートへ切り替える。
// Ebiten は更新と描画を交互に呼ぶので、処理のあいだは直前に描いた待ちの画面が残り、止まって見えない。
// 手順の列 job を持つときは更新ごとに手順を進める。どちらの場合もスピナーを描く。重い処理は段ごとの重さがまちまちで、
// 進み具合を数えられないので、バーでなくスピナーで出す。重い処理が1回の更新で走るあいだはスピナーも止まる
type LoadingState struct {
	es.BaseState[w.World]
	label i18n.Msgid
	job   *job.Job
	next  es.StateFactory[w.World]
	drawn bool
}

// NewLoadingState は読み込み中の画面のあと next へ切り替えるステートを作る。
// 重い処理は next の作り方か、next の OnStart に置く
func NewLoadingState(next es.StateFactory[w.World]) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return &LoadingState{label: "Loading...", next: next}, nil
	}
}

// NewJobState は label の画面で job を1段ずつ進め、終えたら next へ切り替えるステートを作る。
// job が失敗しても next へ進むので、next は job.Err を見て行き先を決める
func NewJobState(label i18n.Msgid, job *job.Job, next es.StateFactory[w.World]) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return &LoadingState{label: label, job: job, next: next}, nil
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

// Update は待ちの画面を描いたあとの更新で、手順を1段進める。手順が無いか終えていれば次のステートへ切り替える
func (st *LoadingState) Update(_ w.World) (es.Transition[w.World], error) {
	if !st.drawn {
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	if st.job != nil && !st.job.Done() {
		st.job.Step()
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	return es.Transition[w.World]{Type: es.TransSwitch, NewStateFuncs: []es.StateFactory[w.World]{st.next}}, nil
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
