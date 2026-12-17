package overworld_test

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/stretchr/testify/assert"
)

func TestPlacementAt(t *testing.T) {
	t.Parallel()

	p := overworld.Placement{Spacing: 8, Separation: 2, Salt: 0x99}

	// winners は cols 列・slots 個の枠ぶんを走査し、当選チャンクを返す
	winners := func(cols consts.Chunk, slots int) []plane.Coord[consts.Chunk] {
		var got []plane.Coord[consts.Chunk]
		for y := consts.Chunk(0); y < p.Spacing*consts.Chunk(slots); y++ {
			for x := range cols {
				c := plane.Coord[consts.Chunk]{X: x, Y: y}
				if p.At(42, c, cols) {
					got = append(got, c)
				}
			}
		}
		return got
	}

	t.Run("各枠にちょうど1つ当選する", func(t *testing.T) {
		t.Parallel()
		got := winners(3, 10)
		assert.Len(t, got, 10, "10の枠で当選は10チャンク")
		for i, c := range got {
			assert.Equal(t, consts.Chunk(i), c.Y/p.Spacing, "当選 %v は自分の枠の中にある", c)
		}
	})

	t.Run("隣接する当選どうしは Separation より離れる", func(t *testing.T) {
		t.Parallel()
		got := winners(3, 20)
		for i := 1; i < len(got); i++ {
			gap := int(got[i].Y - got[i-1].Y)
			assert.Greater(t, gap, int(p.Separation), "当選 %v と %v の Y 間隔", got[i-1], got[i])
		}
	})

	t.Run("列数1の帯でも当選が帯内に出る", func(t *testing.T) {
		t.Parallel()
		got := winners(1, 10)
		assert.Len(t, got, 10, "列数1でも各枠に1つ当選する")
		for _, c := range got {
			assert.Equal(t, consts.Chunk(0), c.X, "列数1では当選列は0になる")
		}
	})
}
