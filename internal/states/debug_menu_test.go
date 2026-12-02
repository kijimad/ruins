package states

import (
	"testing"

	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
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
}
