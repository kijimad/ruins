package states

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/engine/job"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// JobState は待ちの画面を描いてから、手順の列 job を更新ごとに1段ずつ進め、終えたら then が返す遷移へ進む。
// 描く前に進めないのは、重い段のあいだも直前に描いた待ちの画面を残すため
type JobState struct {
	es.BaseState[w.World]
	label i18n.Msgid
	job   *job.Job
	then  func(err error) (es.Transition[w.World], error)
	drawn bool
	clock waitClock
}

// NewJobState は label の画面で job を1段ずつ進め、終えたら then に job の error を渡して次の遷移を決めるステートを作る
func NewJobState(label i18n.Msgid, job *job.Job, then func(err error) (es.Transition[w.World], error)) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return &JobState{label: label, job: job, then: then}, nil
	}
}

// OnPause はステートが一時停止される際に呼ばれる
func (st *JobState) OnPause(_ w.World) error { return nil }

// OnResume はステートが再開される際に呼ばれる
func (st *JobState) OnResume(_ w.World) error { return nil }

// OnStart はステートが開始される際に呼ばれる
func (st *JobState) OnStart(_ w.World) error { return nil }

// OnStop はステートが停止される際に呼ばれる
func (st *JobState) OnStop(_ w.World) error { return nil }

// Update は待ちの画面を描いたあとの更新で、手順を1段進める。手順を終えていれば then の遷移へ進む
func (st *JobState) Update(_ w.World) (es.Transition[w.World], error) {
	if !st.drawn {
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	done, err := st.job.Step()
	if !done {
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	return st.then(err)
}

// Draw は待ちの文言を画面の右下に描く
func (st *JobState) Draw(world w.World, screen *ebiten.Image) error {
	if wt := newWait(world); wt != nil {
		b := screen.Bounds()
		wt.DrawBadge(uicore.NewEbitenCanvas(screen), query.T(world, st.label), st.clock.elapsed(animationNow(world), true), image.Pt(b.Dx(), b.Dy()))
	}
	st.drawn = true
	return nil
}
