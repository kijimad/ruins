package states

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWaitClock_Elapsed_出し始めから数え出さないあいだは数え直す(t *testing.T) {
	t.Parallel()

	var c waitClock
	got := []int64{
		c.elapsed(100, false),
		c.elapsed(101, true),
		c.elapsed(130, true),
		c.elapsed(140, false),
		c.elapsed(200, false),
		c.elapsed(201, true),
		c.elapsed(210, true),
	}
	assert.Equal(t, []int64{0, 1, 30, 0, 0, 1, 10}, got)
}
