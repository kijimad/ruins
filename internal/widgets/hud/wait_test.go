package hud

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTrailingDots_無しから3つへ巡る(t *testing.T) {
	t.Parallel()

	ticks := []int64{0, dotStepFrames, dotStepFrames * 2, dotStepFrames * 3, dotStepFrames * 4, dotStepFrames*5 - 1}
	got := make([]string, 0, len(ticks))
	for _, tick := range ticks {
		got = append(got, trailingDots(tick))
	}
	assert.Equal(t, []string{"", ".", "..", "...", "", ""}, got)
}
