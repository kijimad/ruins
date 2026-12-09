package states

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/save"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runLoading は読み込み中の画面を描いてから、次のステートへ切り替わるまで更新し、切り替え先を作って返す
func runLoading(t *testing.T, world w.World, loading es.State[w.World]) es.State[w.World] {
	t.Helper()
	require.NoError(t, loading.Draw(world, ebiten.NewImage(960, 720)))
	// 段のゴルーチンで実行する段は終わるまで切り替わらないので、回数でなく時間で区切る
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
		tr, err := loading.Update(world)
		require.NoError(t, err)
		if tr.Type == es.TransNone {
			time.Sleep(time.Millisecond)
			continue
		}
		require.Equal(t, es.TransSwitch, tr.Type)
		require.Len(t, tr.NewStateFuncs, 1)
		state, err := tr.NewStateFuncs[0]()
		require.NoError(t, err)
		return state
	}
	require.FailNow(t, "読み込み中の画面が次のステートへ切り替わらない")
	return nil
}

func TestLatestSave(t *testing.T) {
	t.Parallel()

	t.Run("セーブが無ければ ErrNoContinuePoint を返す", func(t *testing.T) {
		t.Parallel()
		saveManager, err := save.NewSerializationManager(save.WithSaveDir(t.TempDir()))
		require.NoError(t, err)
		_, err = latestSave(saveManager)
		require.ErrorIs(t, err, ErrNoContinuePoint)
	})

	t.Run("手動と自動を混ぜた全スロットから最新を返す", func(t *testing.T) {
		t.Parallel()
		saveManager, err := save.NewSerializationManager(save.WithSaveDir(t.TempDir()))
		require.NoError(t, err)
		require.NoError(t, saveManager.AutoSave(testutil.InitTestWorld(t)))
		// 後から保存した手動セーブは time.Now が進むので最新になる
		require.NoError(t, saveManager.SaveWorld(testutil.InitTestWorld(t), "slot1"))
		got, err := latestSave(saveManager)
		require.NoError(t, err)
		assert.Equal(t, "slot1", got)
	})
}

func TestNewContinueState(t *testing.T) {
	t.Parallel()

	t.Run("読めるセーブがあれば読み込み中の画面のあと最新の地点から続きを始める", func(t *testing.T) {
		t.Parallel()
		saveManager, err := save.NewSerializationManager(save.WithSaveDir(t.TempDir()))
		require.NoError(t, err)
		saved := testutil.InitTestWorld(t)
		query.GetTurnState(saved).TurnNumber = 20
		require.NoError(t, saveManager.AutoSave(saved))

		world := testutil.InitTestWorld(t, testutil.WithUI())
		loading, err := NewContinueState(world, saveManager)()
		require.NoError(t, err)
		state := runLoading(t, world, loading)
		_, isDungeon := state.(*DungeonState)
		assert.True(t, isDungeon, "復帰先は DungeonState")
		assert.Equal(t, consts.Turn(20), query.GetTurnState(world).TurnNumber, "保存した地点を読む")
	})

	t.Run("セーブが無ければメインメニューから始める", func(t *testing.T) {
		t.Parallel()
		saveManager, err := save.NewSerializationManager(save.WithSaveDir(t.TempDir()))
		require.NoError(t, err)

		state, err := NewContinueState(testutil.InitTestWorld(t), saveManager)()
		require.NoError(t, err)
		assert.Equal(t, &MainMenuState{}, state)
	})

	t.Run("読めないセーブなら読み込み中の画面のあと知らせを出すメインメニューへ進む", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		saveManager, err := save.NewSerializationManager(save.WithSaveDir(dir))
		require.NoError(t, err)
		require.NoError(t, saveManager.AutoSave(testutil.InitTestWorld(t)))
		tamperSaves(t, dir)

		world := testutil.InitTestWorld(t, testutil.WithUI())
		loading, err := NewContinueState(world, saveManager)()
		require.NoError(t, err)
		assert.Equal(t, &MainMenuState{notice: loadFailedNotice}, runLoading(t, world, loading))
	})
}

func TestMainMenuState_Update_読めなかった知らせを最初に一度だけ重ねる(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t, testutil.WithUI())
	state, err := NewMainMenuAfterLoadFailure()
	require.NoError(t, err)
	st, ok := state.(*MainMenuState)
	require.True(t, ok)
	require.NoError(t, st.OnStart(world))

	tr, err := st.Update(world)
	require.NoError(t, err)
	require.Equal(t, es.TransPush, tr.Type)
	require.Len(t, tr.NewStateFuncs, 1)
	pushed, err := tr.NewStateFuncs[0]()
	require.NoError(t, err)
	assert.IsType(t, &MessageState{}, pushed)

	tr, err = st.Update(world)
	require.NoError(t, err)
	assert.Equal(t, es.TransNone, tr.Type, "知らせは一度だけ")
}

func TestLoadSlotChoice_読めるセーブは読み込み中の画面のあとその地点から続きを始める(t *testing.T) {
	t.Parallel()

	saveManager, err := save.NewSerializationManager(save.WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	require.NoError(t, saveManager.SaveWorld(testutil.InitTestWorld(t), "slot1"))

	world := testutil.InitTestWorld(t, testutil.WithUI())
	tr, err := loadSlotChoice(world, saveManager, "slot1").Run(world)
	require.NoError(t, err)
	require.Equal(t, es.TransReplace, tr.Type, "画面を読み込み中の画面だけに入れ替える")
	require.Len(t, tr.NewStateFuncs, 1)
	loading, err := tr.NewStateFuncs[0]()
	require.NoError(t, err)
	state := runLoading(t, world, loading)
	_, isDungeon := state.(*DungeonState)
	assert.True(t, isDungeon, "読んだ地点から続きを始める")
}

func TestLoadSlotChoice_読めないセーブは読み込み中の画面のあと知らせ付きのメインメニューへ進む(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	saveManager, err := save.NewSerializationManager(save.WithSaveDir(dir))
	require.NoError(t, err)
	require.NoError(t, saveManager.SaveWorld(testutil.InitTestWorld(t), "slot1"))
	tamperSaves(t, dir)

	world := testutil.InitTestWorld(t, testutil.WithUI())
	tr, err := loadSlotChoice(world, saveManager, "slot1").Run(world)
	require.NoError(t, err)
	require.Equal(t, es.TransReplace, tr.Type, "画面を読み込み中の画面だけに入れ替える")
	require.Len(t, tr.NewStateFuncs, 1)
	loading, err := tr.NewStateFuncs[0]()
	require.NoError(t, err)
	state := runLoading(t, world, loading)
	assert.Equal(t, &MainMenuState{notice: loadFailedNotice}, state, "読めなかったことを知らせるメインメニュー")
}

// tamperSaves は dir の全てのセーブの版を書き換え、チェックサムを合わなくして読めなくする
func tamperSaves(t *testing.T, dir string) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.json.gz"))
	require.NoError(t, err)
	require.NotEmpty(t, paths)
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		require.NoError(t, err)
		zr, err := gzip.NewReader(bytes.NewReader(raw))
		require.NoError(t, err)
		var env map[string]json.RawMessage
		require.NoError(t, json.NewDecoder(zr).Decode(&env))
		require.NoError(t, zr.Close())
		env["version"], err = json.Marshal("0.0.0")
		require.NoError(t, err)

		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		require.NoError(t, json.NewEncoder(zw).Encode(env))
		require.NoError(t, zw.Close())
		require.NoError(t, os.WriteFile(p, buf.Bytes(), 0o600))
	}
}
