package states

import (
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadingState_裏の処理が終わるまで使用中で読み込み中の画面に留まる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	release := make(chan struct{})
	want := &MainMenuState{}
	st, err := NewLoadingState(func(w.World) (es.State[w.World], error) {
		<-release
		return want, nil
	})()
	require.NoError(t, err)
	require.NoError(t, st.OnStart(world))
	busy, ok := st.(interface{ WorldBusy() bool })
	require.True(t, ok)

	first, err := st.Update(world)
	require.NoError(t, err)
	require.NoError(t, st.Draw(world, ebiten.NewImage(960, 720)))
	waiting, err := st.Update(world)
	require.NoError(t, err)
	assert.Equal(t, []any{es.TransNone, es.TransNone, true}, []any{first.Type, waiting.Type, busy.WorldBusy()}, "処理の間は遷移せず使用中")

	close(release)
	var got es.Transition[w.World]
	require.Eventually(t, func() bool {
		got, err = st.Update(world)
		return err != nil || got.Type != es.TransNone
	}, 5*time.Second, time.Millisecond)
	require.NoError(t, err)
	assert.Equal(t, []any{es.TransSwitch, false}, []any{got.Type, busy.WorldBusy()}, "処理が終わると次のステートへ切り替え、使用中が解ける")
	require.Len(t, got.NewStateFuncs, 1)
	next, err := got.NewStateFuncs[0]()
	require.NoError(t, err)
	assert.Same(t, want, next, "処理が返したステート")
}

func TestDungeonState_地上を先に始めていればOnStartで作り直さない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	ds := newGameOverworld(world)
	require.NoError(t, ds.startOverworld(world))
	started := ds.driver

	require.NoError(t, ds.OnStart(world))

	assert.Same(t, started, ds.driver, "裏で始めた帯ドライバをそのまま使う")
}
