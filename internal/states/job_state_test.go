package states

import (
	"errors"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/engine/job"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/logger"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestJobState_待ちの画面を描いてからジョブを終えた遷移へ進む(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	ran := 0
	step := job.Sync(func() error { ran++; return nil })
	st, err := NewJobState("Loading", job.New(step, step), func(err error) (es.Transition[w.World], error) {
		require.NoError(t, err)
		return es.Transition[w.World]{Type: es.TransPop}, nil
	})()
	require.NoError(t, err)

	// Ebiten は1フレームに更新を何回か呼ぶことがある。描く前は何回呼んでも切り替えない
	before := make([]es.TransType, 0, 3)
	for range 3 {
		tr, err := st.Update(world)
		require.NoError(t, err)
		before = append(before, tr.Type)
	}
	assert.Equal(t, 0, ran, "描く前はジョブを進めない")
	require.NoError(t, st.Draw(world, ebiten.NewImage(960, 720)))
	first, err := st.Update(world)
	require.NoError(t, err)
	last, err := st.Update(world)
	require.NoError(t, err)

	assert.Equal(t, []es.TransType{es.TransNone, es.TransNone, es.TransNone}, before, "描く前は切り替えない")
	assert.Equal(t, 2, ran)
	assert.Equal(t, es.TransNone, first.Type, "ステップが残っていれば切り替えない")
	assert.Equal(t, es.TransPop, last.Type, "最後のステップを終えた更新で then の遷移へ進む")
}

func TestFailedToNotice_待ちの画面を知らせに替える(t *testing.T) {
	t.Parallel()

	tr := failedToNotice(logger.CategorySave, "failed to save", errors.New("boom"), saveFailedNotice)
	require.Equal(t, es.TransSwitch, tr.Type)
	require.Len(t, tr.NewStateFuncs, 1)
	next, err := tr.NewStateFuncs[0]()
	require.NoError(t, err)
	assert.IsType(t, &MessageState{}, next)
}

func TestFailedToMainMenu_知らせ付きのメインメニューへ替える(t *testing.T) {
	t.Parallel()

	tr := failedToMainMenu(logger.CategoryWorld, "failed to generate world", errors.New("boom"), "Could not generate the world.")
	require.Equal(t, es.TransSwitch, tr.Type)
	require.Len(t, tr.NewStateFuncs, 1)
	next, err := tr.NewStateFuncs[0]()
	require.NoError(t, err)
	assert.Equal(t, &MainMenuState{notice: "Could not generate the world."}, next)
}
