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

// LoadingState は重い処理の前に読み込み中の画面を1枚描き、次の更新で処理して、処理が返す遷移へ進む。
// Ebiten は更新と描画を交互に呼ぶので、処理の間は読み込み中の画面が出たまま残り、止まって見えない
type LoadingState struct {
	es.BaseState[w.World]
	load  func(world w.World) (es.Transition[w.World], error)
	drawn bool
}

// NewLoadingState は load を読み込み中の画面のあとで呼ぶステートを作る。
// 次のステートの OnStart が重いときは、そのステートへの遷移を返すだけでよい。遷移の処理も読み込み中の画面の間に行われる
func NewLoadingState(load func(world w.World) (es.Transition[w.World], error)) es.StateFactory[w.World] {
	return func() (es.State[w.World], error) {
		return &LoadingState{load: load}, nil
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

// Update は読み込み中の画面を描いたあとの最初の更新で load を呼ぶ
func (st *LoadingState) Update(world w.World) (es.Transition[w.World], error) {
	if !st.drawn {
		return es.Transition[w.World]{Type: es.TransNone}, nil
	}
	return st.load(world)
}

// Draw は読み込み中の文字を画面の中央に描く
func (st *LoadingState) Draw(world w.World, screen *ebiten.Image) error {
	screen.Fill(theme.ScreenBackground)
	label := menuframe.CenteredLine(query.T(world, "Loading..."), world.Resources.UIResources.Text.BodyFace, theme.TextPrimary, screen.Bounds())
	label.Draw(uicore.NewEbitenCanvas(screen))
	st.drawn = true
	return nil
}
