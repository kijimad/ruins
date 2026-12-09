package states

import (
	"testing"

	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
)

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
