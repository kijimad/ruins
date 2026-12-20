package random

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

type countingRoll struct {
	roll  float64
	calls int
}

func (c *countingRoll) Float64() float64 {
	c.calls++
	return c.roll
}

func TestScale(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		n         int
		m         float64
		roll      float64
		want      int
		wantCalls int
	}{
		{"倍率1は数をそのまま返し乱数を引かない", 5, 1, 0, 5, 0},
		{"整数になる倍率は乱数を引かない", 3, 2, 0, 6, 0},
		{"端数より小さい目は切り上げる", 5, 0.3, 0.49, 2, 1},
		{"端数以上の目は切り捨てる", 5, 0.3, 0.5, 1, 1},
		{"1より大きい倍率の端数も切り上げる", 3, 1.5, 0.4, 5, 1},
		{"0個は乱数を引かない", 0, 0.3, 0, 0, 0},
		{"倍率0は0個", 4, 0, 0, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := &countingRoll{roll: tt.roll}
			assert.Equal(t, tt.want, Scale(r, tt.n, tt.m))
			assert.Equal(t, tt.wantCalls, r.calls)
		})
	}
}
