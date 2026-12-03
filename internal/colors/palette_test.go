package colors_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"image/color"
	"strconv"
	"strings"
	"testing"

	"github.com/kijimaD/ruins/internal/colors"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPaletteNames_パレットの変数を全て名前で引ける は palette.go で rgb から作る変数と、raw が引く名前の表がそろうことを確かめる。
// 変数を足して表に足し忘れると raw から引けない色になり、名前と値を組み違えると別の色を引く
func TestPaletteNames_パレットの変数を全て名前で引ける(t *testing.T) {
	t.Parallel()
	f, err := parser.ParseFile(token.NewFileSet(), "palette.go", nil, 0)
	require.NoError(t, err)

	// 変数の名前の小文字と、rgb に渡した値
	vars := map[string]color.RGBA{}
	ast.Inspect(f, func(n ast.Node) bool {
		spec, ok := n.(*ast.ValueSpec)
		if !ok {
			return true
		}
		for i, v := range spec.Values {
			call, ok := v.(*ast.CallExpr)
			if !ok {
				continue
			}
			fn, ok := call.Fun.(*ast.Ident)
			if !ok || fn.Name != "rgb" || len(call.Args) != 1 {
				continue
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			require.True(t, ok, "rgb には数の値を渡す: %s", spec.Names[i].Name)
			hex, err := strconv.ParseUint(lit.Value, 0, 32)
			require.NoError(t, err)
			vars[strings.ToLower(spec.Names[i].Name)] = color.RGBA{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 0xff}
		}
		return true
	})
	require.NotEmpty(t, vars)

	got := map[string]color.RGBA{}
	for _, name := range colors.PaletteNames() {
		got[name] = colors.MustPaletteColor(name)
	}
	assert.Equal(t, vars, got)
}

func TestMustPaletteColor(t *testing.T) {
	t.Parallel()
	assert.Equal(t, colors.Red3, colors.MustPaletteColor("red3"))
	assert.Panics(t, func() { colors.MustPaletteColor("crimson") })
}

func TestLerpColor(t *testing.T) {
	t.Parallel()

	a := color.RGBA{R: 0, G: 0, B: 0, A: 100}
	b := color.RGBA{R: 100, G: 200, B: 50, A: 50}

	t.Run("tが0ならaをそのまま返すが不透明度は255になる", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, color.RGBA{R: 0, G: 0, B: 0, A: 255}, colors.LerpColor(a, b, 0))
	})

	t.Run("tが1ならbをそのまま返すが不透明度は255になる", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, color.RGBA{R: 100, G: 200, B: 50, A: 255}, colors.LerpColor(a, b, 1))
	})

	t.Run("tが0より小さければaに収める", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, color.RGBA{R: 0, G: 0, B: 0, A: 255}, colors.LerpColor(a, b, -0.5))
	})

	t.Run("tが1より大きければbに収める", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, color.RGBA{R: 100, G: 200, B: 50, A: 255}, colors.LerpColor(a, b, 1.5))
	})

	t.Run("tが中間なら各チャンネルを線形補間する", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, color.RGBA{R: 50, G: 100, B: 25, A: 255}, colors.LerpColor(a, b, 0.5))
	})
}
