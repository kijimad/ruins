package overworld

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/stretchr/testify/assert"
)

// TestTrunkColumns_帯の列数ごとの幹線の通る列 は、幹線の通る列の範囲が真ん中の列より西にあり、狭い帯では西端の列に寄り、
// 列が足りなければ幹線を引かないことを固定する
func TestTrunkColumns_帯の列数ごとの幹線の通る列(t *testing.T) {
	t.Parallel()

	type span struct {
		lo, hi consts.Chunk
		ok     bool
	}
	got := map[consts.Chunk]span{}
	for _, cols := range []consts.Chunk{1, 2, 3, 7, 15} {
		lo, hi, ok := trunkColumns(cols)
		got[cols] = span{lo, hi, ok}
	}
	assert.Equal(t, map[consts.Chunk]span{
		1:  {0, 0, false},
		2:  {0, 0, true},
		3:  {0, 0, true},
		7:  {1, 2, true},
		15: {1, 6, true},
	}, got)
}
