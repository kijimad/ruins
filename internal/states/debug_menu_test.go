package states

import (
	"testing"

	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDebugMenuChoices_見出しで分ける(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	choices := debugMenuChoices(world)

	var headers []string
	for _, c := range choices {
		if c.Header {
			headers = append(headers, c.Label)
		}
	}
	assert.Equal(t, []string{"Items", "Body", "Enemies", "Props", "Time", "Screens", "Messages", "Stages", "Debug"}, headers)
	assert.True(t, choices[0].Header, "どの選択肢もいずれかの見出しの下に入る")
	for i, c := range choices {
		if c.Header {
			assert.Truef(t, i+1 < len(choices) && !choices[i+1].Header, "%s の下に選択肢が無い", c.Label)
		}
	}
}

func TestDebugToggleMonitor_モニターの表示を切り替える(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	require.NoError(t, debugToggleMonitor(world))
	assert.True(t, world.Resources.Config.ShowMonitor)
	require.NoError(t, debugToggleMonitor(world))
	assert.False(t, world.Resources.Config.ShowMonitor)
}
