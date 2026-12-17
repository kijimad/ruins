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

func TestHeat_BurnTurns_毎分使う量で割った燃焼ターン数を返す(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		heat      Heat
		perMinute int
		expected  Turn
	}{
		{"毎分1は熱1あたり1分", 20, 1, 20 * Minute},
		{"毎分2は半分", 20, 2, 10 * Minute},
		{"1分に満たない分は切り捨て", 5, 3, Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.expected, tt.heat.BurnTurns(tt.perMinute))
		})
	}
}
