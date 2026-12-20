package states

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/engine/job"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/logger"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// JobState は待ちの画面を描いてから、ジョブ job を更新ごとに1ステップずつ進め、終えたら then が返す遷移へ進む。
// 描く前に進めないのは、重いステップのあいだも直前に描いた待ちの画面を残すため
type JobState struct {
	es.BaseState[w.World]

	label i18n.Msgid
	job   *job.Job
	then  func(err error) (es.Transition[w.World], error)
	drawn bool
	clock waitClock
	// text は label を訳した文言。訳すときに ECS の言語の設定を読むので、非同期ステップを始める前の OnStart で1回だけ作る
	text string
}

// NewJobState は label の画面で job を1ステップずつ進め、終えたら then に job の error を渡して次の遷移を決めるステートを作る。
// 作ったステートは job を持つので、返すファクトリーは1回だけ呼ぶ
func NewJobState(label i18n.Msgid, job *job.Job, then func(err error) (es.Transition[w.World], error)) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return &JobState{label: label, job: job, then: then}, nil
	}
}

// OnPause はステートが一時停止される際に呼ばれる
func (st *JobState) OnPause(_ w.World) error { return nil }

// OnResume はステートが再開される際に呼ばれる
func (st *JobState) OnResume(_ w.World) error { return nil }

// OnStart は待ちの文言を訳し、ジョブを終えるまでウィンドウの × を受け付けなくする。保存の非同期ステップの途中で閉じると、保存が失われる
func (st *JobState) OnStart(world w.World) error {
	st.text = query.T(world, st.label)
	ebiten.SetWindowClosingHandled(true)
	return nil
}

// OnStop はウィンドウの × を受け付けるよう戻す
func (st *JobState) OnStop(_ w.World) error {
	ebiten.SetWindowClosingHandled(false)
	return nil
}

// Update は待ちの画面を描いたあとの更新で、ジョブを1ステップ進める。ジョブを終えていれば then の遷移へ進む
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

// Draw は待ちの文言を画面の右下に描く。非同期ステップと同じあいだに呼ぶので、非同期ステップが書くものを読まない。ECS も読まない
func (st *JobState) Draw(world w.World, screen *ebiten.Image) error {
	if wt := newWait(world); wt != nil {
		b := screen.Bounds()
		wt.DrawBadge(uicore.NewEbitenCanvas(screen), st.text, st.clock.elapsed(animationNow(world), st.drawn), image.Pt(b.Dx(), b.Dy()))
	}
	st.drawn = true
	return nil
}

// failedToNotice は待ちの画面のジョブの失敗をログに残し、待ちの画面を notice の知らせに替える遷移を返す。
// 失敗でアプリを落とさず、知らせを閉じると待ちの画面の下へ戻る
func failedToNotice(category logger.Category, msg string, err error, notice i18n.Msgid) es.Transition[w.World] {
	logger.New(category).Error(msg, "error", err.Error())
	return es.Transition[w.World]{Type: es.TransSwitch, NewStateFuncs: []es.StateFactory[w.World]{newNoticeState(notice)}}
}

// failedToMainMenu は待ちの画面のジョブの失敗をログに残し、notice を知らせるメインメニューへ入れ替える遷移を返す。
// 待ちの画面の下に戻れる画面が無いときに使う
func failedToMainMenu(category logger.Category, msg string, err error, notice i18n.Msgid) es.Transition[w.World] {
	logger.New(category).Error(msg, "error", err.Error())
	menu := func() (es.State[w.World], error) { return &MainMenuState{notice: notice}, nil }
	return es.Transition[w.World]{Type: es.TransSwitch, NewStateFuncs: []es.StateFactory[w.World]{menu}}
}
