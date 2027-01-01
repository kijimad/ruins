package consts_test

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/stretchr/testify/assert"
)

func TestDangerLevelForDepth(t *testing.T) {
	t.Parallel()

	step := consts.MinDepthForDanger(2)
	got := map[consts.Chunk]consts.Danger{}
	for _, depth := range []consts.Chunk{-5, 0, step - 1, step, step * 3} {
		got[depth] = consts.DangerLevelForDepth(depth)
	}
	assert.Equal(t, map[consts.Chunk]consts.Danger{-5: 1, 0: 1, step - 1: 1, step: 2, step * 3: 4}, got)
}

func TestMinDepthForDanger_DangerLevelForDepthと往復する(t *testing.T) {
	t.Parallel()

	for d := consts.MinDanger; d <= 40; d++ {
		depth := consts.MinDepthForDanger(d)
		assert.Equal(t, d, consts.DangerLevelForDepth(depth), "危険度 %d の一番浅い深さ", d)
		if d > consts.MinDanger {
			assert.Equal(t, d-1, consts.DangerLevelForDepth(depth-1), "1つ浅い深さは1つ下の危険度 %d", d)
		}
	}
}
