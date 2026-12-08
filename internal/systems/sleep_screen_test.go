package systems

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSleepLabel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		sleep  bool
		wantOK bool
	}{
		{name: "起きていれば何も出さない", sleep: false, wantOK: false},
		{name: "眠っていれば眠っていると出す", sleep: true, wantOK: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			if tt.sleep {
				world.Components.Sleeping.Add(player, &gc.Sleeping{})
			}
			want := ""
			if tt.wantOK {
				want = query.T(world, "Sleeping...")
			}
			label, ok := sleepLabel(world)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, want, label)
		})
	}
}
