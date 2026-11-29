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

func TestLoadingState_読み込み中の画面を描いてから処理する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	calls := 0
	want := es.Transition[w.World]{Type: es.TransSwitch, NewStateFuncs: []es.StateFactory[w.World]{NewMainMenuState}}
	st, err := NewLoadingState(func(w.World) (es.Transition[w.World], error) {
		calls++
		return want, nil
	})()
	require.NoError(t, err)

	before, err := st.Update(world)
	require.NoError(t, err)
	require.NoError(t, st.Draw(world, ebiten.NewImage(960, 720)))
	after, err := st.Update(world)
	require.NoError(t, err)

	assert.Equal(t, es.TransNone, before.Type, "描く前は処理しない")
	assert.Equal(t, es.TransSwitch, after.Type, "描いたあとの更新で処理の遷移へ進む")
	assert.Equal(t, 1, calls)
}
