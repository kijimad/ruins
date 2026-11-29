package states

import (
	"github.com/hajimehoshi/ebiten/v2"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// LoadingState は読み込み中の画面を1枚描いてから、次のステートへ切り替える。
// 状態機械は切り替えのときに次のステートを作り、その OnStart を呼ぶ。どちらも読み込み中の画面を描いたあとの
// 更新で行われ、Ebiten は更新と描画を交互に呼ぶので、その間は読み込み中の画面が出たまま残り、止まって見えない
type LoadingState struct {
	es.BaseState[w.World]
	next  es.StateFactory[w.World]
	drawn bool
}

// NewLoadingState は読み込み中の画面のあと next へ切り替えるステートを作る。
// 重い処理は next の作り方か、next の OnStart に置く
func NewLoadingState(next es.StateFactory[w.World]) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return &LoadingState{next: next}, nil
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

// Update は読み込み中の画面を描いたあとの最初の更新で、次のステートへ切り替える
func (st *LoadingState) Update(_ w.World) (es.Transition[w.World], error) {
	if !st.drawn {
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	return es.Transition[w.World]{Type: es.TransSwitch, NewStateFuncs: []es.StateFactory[w.World]{st.next}}, nil
}

// Draw は読み込み中の文字を画面の中央に描く
func (st *LoadingState) Draw(world w.World, screen *ebiten.Image) error {
	screen.Fill(theme.ScreenBackground)
	label := menuframe.CenteredLine(query.T(world, "Loading..."), world.Resources.UIResources.Text.BodyFace, theme.TextPrimary, screen.Bounds())
	label.Draw(uicore.NewEbitenCanvas(screen))
	st.drawn = true
	return nil
}
