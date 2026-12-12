package consts

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDayOf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		turn     Turn
		expected DayNumber
	}{
		{"経過0は1日目", 0, 1},
		{"1日目の終わり", Day - 1, 1},
		{"2日目の始まり", Day, 2},
		{"3日目の始まり", 2 * Day, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.expected, DayOf(tt.turn))
		})
	}
}

func TestDayNumber_StartTurn(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		day      DayNumber
		expected Turn
	}{
		{"1日目は経過0から始まる", 1, 0},
		{"2日目は1日のあとから始まる", 2, Day},
		{"3日目は2日のあとから始まる", 3, 2 * Day},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.expected, tt.day.StartTurn())
			assert.Equal(t, tt.day, DayOf(tt.day.StartTurn()), "始まりのターンは同じ日")
			assert.Equal(t, tt.day, DayOf(tt.day.StartTurn()+Day-1), "終わりのターンも同じ日")
		})
	}
}
