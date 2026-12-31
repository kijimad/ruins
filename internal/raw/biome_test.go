package raw

import (
	"testing"

	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
)

func TestBiomeContains(t *testing.T) {
	t.Parallel()

	b := rawschema.Biome{MinTemp: new(-20), MaxTemp: new(-5), MinPrecip: new(300)}
	tests := []struct {
		name   string
		temp   float64
		precip float64
		want   bool
	}{
		{name: "下限ちょうどは入る", temp: -20, precip: 300, want: true},
		{name: "上限ちょうどは入らない", temp: -5, precip: 300, want: false},
		{name: "下限より下は入らない", temp: -20.5, precip: 300, want: false},
		{name: "降水の下限より少ないと入らない", temp: -10, precip: 299.9, want: false},
		{name: "省いた上限は果てまで続く", temp: -10, precip: 99999, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, BiomeContains(b, tt.temp, tt.precip))
		})
	}
}
