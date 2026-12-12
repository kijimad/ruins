package consts

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHeat_String_炎アイコンを先頭に付ける(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		heat     Heat
		expected string
	}{
		{"0", 0, IconFire + " 0"},
		{"1桁", 6, IconFire + " 6"},
		{"3桁", 600, IconFire + " 600"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.expected, tt.heat.String())
		})
	}
}

func TestHeat_BurnTurns_効率で割り引いた燃焼ターン数を返す(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		heat       Heat
		efficiency int
		expected   Turn
	}{
		{"効率100%は熱1あたり1分", 20, 100, 20 * Minute},
		{"効率50%は半分", 20, 50, 10 * Minute},
		{"1ターンに満たない分は切り捨て", 1, 1, 0},
		{"倍率を掛けてから切り捨てる", 3, 50, 3 * Minute / 2},
		{"効率0%は0", 20, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.expected, tt.heat.BurnTurns(tt.efficiency))
		})
	}
}
