package states

import (
	"testing"

	"github.com/kijimaD/ruins/internal/save"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTempManager は一時ディレクトリを保存先にした SerializationManager を返す。
func newTempManager(t *testing.T) *save.SerializationManager {
	t.Helper()
	m, err := save.NewSerializationManager(save.WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	return m
}

// countAutoSaves はオートセーブスロット数を返す。
func countAutoSaves(t *testing.T, sm *save.SerializationManager) int {
	t.Helper()
	list, err := sm.ListAutoSaves()
	require.NoError(t, err)
	return len(list)
}

func TestAutoSaveJob_ファイルを書く(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	m := newTempManager(t)

	job, err := autoSaveJob(world, m)
	require.NoError(t, err)
	require.NoError(t, job.Run())

	assert.Equal(t, 1, countAutoSaves(t, m), "オートセーブファイルが1つできる")
}

func TestAutoSaveEnabled(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		saveLoadEnabled bool
		disableAutoSave bool
		want            bool
	}{
		{name: "セーブが有効でオートセーブを切っていなければ保存する", saveLoadEnabled: true, disableAutoSave: false, want: true},
		{name: "セーブ無効なら保存しない", saveLoadEnabled: false, disableAutoSave: false, want: false},
		{name: "再生時はオートセーブを切るので保存しない", saveLoadEnabled: true, disableAutoSave: true, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			world.Resources.Config.SaveLoadEnabled = tt.saveLoadEnabled
			world.Resources.Config.DisableAutoSave = tt.disableAutoSave
			assert.Equal(t, tt.want, autoSaveEnabled(world))
		})
	}
}
