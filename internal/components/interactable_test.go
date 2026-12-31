package components

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestActivationRange_Valid は有効なActivationRangeの検証
func TestActivationRange_Valid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		activationRange ActivationRange
		expectValid     bool
	}{
		{
			name:            "SameTile は有効",
			activationRange: ActivationRangeSameTile,
			expectValid:     true,
		},
		{
			name:            "Adjacent は有効",
			activationRange: ActivationRangeAdjacent,
			expectValid:     true,
		},
		{
			name:            "空文字列は無効",
			activationRange: ActivationRange(""),
			expectValid:     false,
		},
		{
			name:            "未定義の値は無効",
			activationRange: ActivationRange("INVALID_RANGE"),
			expectValid:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.activationRange.Valid()
			if tt.expectValid {
				assert.NoError(t, err, "Valid()はエラーを返さないべき")
			} else {
				assert.Error(t, err, "Valid()はエラーを返すべき")
			}
		})
	}
}

// TestActivationWay_Valid は有効なActivationWayの検証
func TestActivationWay_Valid(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		activationWay ActivationWay
		expectValid   bool
	}{
		{
			name:          "Auto は有効",
			activationWay: ActivationWayAuto,
			expectValid:   true,
		},
		{
			name:          "Manual は有効",
			activationWay: ActivationWayManual,
			expectValid:   true,
		},
		{
			name:          "OnCollision は有効",
			activationWay: ActivationWayOnCollision,
			expectValid:   true,
		},
		{
			name:          "空文字列は無効",
			activationWay: ActivationWay(""),
			expectValid:   false,
		},
		{
			name:          "未定義の値は無効",
			activationWay: ActivationWay("INVALID_MODE"),
			expectValid:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := tt.activationWay.Valid()
			if tt.expectValid {
				assert.NoError(t, err, "Valid()はエラーを返さないべき")
			} else {
				assert.Error(t, err, "Valid()はエラーを返すべき")
			}
		})
	}
}
