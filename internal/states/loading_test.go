package states

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadingState_読み込み中の画面を描いてから次のステートへ切り替える(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	want := &MainMenuState{}
	st, err := NewLoadingState(func() (es.State[w.World], error) { return want, nil })()
	require.NoError(t, err)

	before, err := st.Update(world)
	require.NoError(t, err)
	require.NoError(t, st.Draw(world, ebiten.NewImage(960, 720)))
	after, err := st.Update(world)
	require.NoError(t, err)

	assert.Equal(t, es.TransNone, before.Type, "描く前は切り替えない")
	assert.Equal(t, es.TransSwitch, after.Type, "描いたあとの更新で次のステートへ切り替える")
	require.Len(t, after.NewStateFuncs, 1)
	next, err := after.NewStateFuncs[0]()
	require.NoError(t, err)
	assert.Same(t, want, next)
}
