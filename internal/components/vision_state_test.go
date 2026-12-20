package components

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestVisionState_ChangeInputs(t *testing.T) {
	t.Parallel()

	vs := NewVisionState()
	in := VisionInputs{Radius: 10}

	assert.Equal(t, []bool{true, false, true}, []bool{
		vs.ChangeInputs(VisionInputs{}),
		vs.ChangeInputs(VisionInputs{}),
		vs.ChangeInputs(in),
	}, "一度も計算していなければゼロ値の入力でも計算し、同じ入力が続けば計算しない")
}

func TestVisionState_Invalidate_同じ入力でも計算し直す(t *testing.T) {
	t.Parallel()

	vs := NewVisionState()
	in := VisionInputs{Radius: 10}
	vs.ChangeInputs(in)
	vs.Invalidate()

	assert.True(t, vs.ChangeInputs(in))
}
