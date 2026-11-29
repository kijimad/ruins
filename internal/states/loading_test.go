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
	want := es.Transition[w.World]{Type: es.TransSwitch, NewStateFuncs: []es.StateFactory[w.World]{NewMainMenuState}}
	st, err := NewLoadingState(func(w.World) (es.Transition[w.World], error) {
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
	assert.Equal(t, []any{es.TransSwitch, false}, []any{got.Type, busy.WorldBusy()}, "処理が終わると処理の遷移へ進み、使用中が解ける")
}

func TestLoadingState_裏の処理のpanicは表の流れで起こし直す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	st, err := NewLoadingState(func(w.World) (es.Transition[w.World], error) {
		panic("boom")
	})()
	require.NoError(t, err)
	require.NoError(t, st.OnStart(world))
	_, err = st.Update(world)
	require.NoError(t, err)

	assert.PanicsWithValue(t, "boom", func() {
		for {
			if _, err := st.Update(world); err != nil {
				return
			}
			time.Sleep(time.Millisecond)
		}
	})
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
