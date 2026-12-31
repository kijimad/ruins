package world

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

// トレースの区切りは段の名前を前置きにするので、定義した段どうしで名前が重なると区切りが混ざる。
func TestPass_String_定義した段は互いに異なる名前を持つ(t *testing.T) {
	t.Parallel()
	passes := []Pass{PassFrame, PassTurnEnd, PassRefocus}
	seen := map[string]Pass{}
	for _, p := range passes {
		name := p.String()
		assert.NotEqual(t, fmt.Sprintf("Pass(%d)", int(p)), name, "定義した段は既定の書式に落ちない")
		prev, dup := seen[name]
		assert.False(t, dup, "%d と %d が同じ名前 %q になる", prev, p, name)
		seen[name] = p
	}
}

func TestPass_String_未定義の値は番号付きの書式になる(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "Pass(99)", Pass(99).String())
	assert.Equal(t, "Pass(-1)", Pass(-1).String())
}

func TestDrawPass_String_定義した段は互いに異なる名前を持つ(t *testing.T) {
	t.Parallel()
	passes := []DrawPass{DrawField, DrawOverlay, DrawSprites}
	seen := map[string]DrawPass{}
	for _, p := range passes {
		name := p.String()
		assert.NotEqual(t, fmt.Sprintf("DrawPass(%d)", int(p)), name, "定義した段は既定の書式に落ちない")
		prev, dup := seen[name]
		assert.False(t, dup, "%d と %d が同じ名前 %q になる", prev, p, name)
		seen[name] = p
	}
}

func TestDrawPass_String_未定義の値は番号付きの書式になる(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "DrawPass(99)", DrawPass(99).String())
	assert.Equal(t, "DrawPass(-1)", DrawPass(-1).String())
}
