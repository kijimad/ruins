package states

import (
	"github.com/hajimehoshi/ebiten/v2"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/kijimaD/ruins/internal/crashreport"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

const (
	// loadingDotsMax は読み込み中の文字の後ろに足す点の最多の数。0 から順に増やし、最多の次は 0 に戻る
	loadingDotsMax = 3
	// loadingDotFrames は点を1つ増やすまでに描く回数。描いた回数で進め、時計に頼らないので golden が揺れない
	loadingDotFrames = 20
)

// loadResult は裏の処理の結果
type loadResult struct {
	trans es.Transition[w.World]
	err   error
}

// LoadingState は重い処理を裏のゴルーチンで回し、その間は読み込み中の文字の後ろで点を動かす。処理が終わると、
// 処理が返す遷移へ進む。処理の間は WorldBusy が真になり、ゲームループはプレイ時間を数えない。
// 読み込み中の画面はいつも画面の積み重ねの唯一の状態として置き、下に世界を読む画面を残さない
type LoadingState struct {
	es.BaseState[w.World]
	prepare func(world w.World) (es.Transition[w.World], error)
	done    chan loadResult
	busy    bool
	label   string
	face    text.Face
	frames  int
}

// NewLoadingState は prepare を裏で回すステートを作る。prepare は世界に触れてよく、処理が終わると返した遷移へ進む
func NewLoadingState(prepare func(world w.World) (es.Transition[w.World], error)) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return &LoadingState{prepare: prepare}, nil
	}
}

// OnPause はステートが一時停止される際に呼ばれる
func (st *LoadingState) OnPause(_ w.World) error { return nil }

// OnResume はステートが再開される際に呼ばれる
func (st *LoadingState) OnResume(_ w.World) error { return nil }

// OnStart は描く文字とフォントを取っておく。裏の処理は、起動の手順が世界に触れ終えたあとの最初の更新で始める
func (st *LoadingState) OnStart(world w.World) error {
	st.label = query.T(world, "Loading")
	st.face = world.Resources.UIResources.Text.BodyFace
	return nil
}

// OnStop はステートが停止される際に呼ばれる
func (st *LoadingState) OnStop(_ w.World) error { return nil }

// WorldBusy は裏の処理が世界に触れている間は真を返す
func (st *LoadingState) WorldBusy() bool { return st.busy }

// Update は最初の更新で裏の処理を始め、以後は終わったかだけを見る
func (st *LoadingState) Update(world w.World) (es.Transition[w.World], error) {
	if st.done == nil {
		st.done = make(chan loadResult, 1)
		st.busy = true
		go func() {
			// recover は同じゴルーチンの panic だけを捕らえるので、裏のゴルーチンにもクラッシュの記録を置く
			defer crashreport.Guard()
			trans, err := st.prepare(world)
			st.done <- loadResult{trans: trans, err: err}
		}()
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	select {
	case r := <-st.done:
		st.busy = false
		return r.trans, r.err
	default:
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
}

// Draw は読み込み中の文字を画面の中央に描き、後ろの点の数を増やしていく。裏の処理の間に呼ばれるので世界には触れない
func (st *LoadingState) Draw(_ w.World, screen *ebiten.Image) error {
	screen.Fill(theme.ScreenBackground)
	dots := (st.frames/loadingDotFrames + 1) % (loadingDotsMax + 1)
	menuframe.WaitingLine(st.label, dots, st.face, theme.TextPrimary, screen.Bounds()).Draw(uicore.NewEbitenCanvas(screen))
	st.frames++
	return nil
}
