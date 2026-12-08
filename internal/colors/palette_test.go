package colors_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"image/color"
	"math"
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

	t.Run("tが0ならaをそのまま返す", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, a, colors.LerpColor(a, b, 0))
	})

	t.Run("tが1ならbをそのまま返す", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, b, colors.LerpColor(a, b, 1))
	})

	t.Run("tが0より小さければaに収める", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, a, colors.LerpColor(a, b, -0.5))
	})

	t.Run("tが1より大きければbに収める", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, b, colors.LerpColor(a, b, 1.5))
	})

	t.Run("tが中間なら不透明さも含めて各チャンネルを線形補間する", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, color.RGBA{R: 50, G: 100, B: 25, A: 75}, colors.LerpColor(a, b, 0.5))
	})

	t.Run("tがNaNならaを返す", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, a, colors.LerpColor(a, b, math.NaN()))
	})
}

func TestWithAlpha_赤緑青を保ったまま不透明さだけ変える(t *testing.T) {
	t.Parallel()

	assert.Equal(t, color.RGBA{R: 10, G: 20, B: 30, A: 50}, colors.WithAlpha(color.RGBA{R: 10, G: 20, B: 30, A: 255}, 50))
	assert.Equal(t, color.RGBA{R: 10, G: 20, B: 30, A: 255}, colors.WithAlpha(color.RGBA{R: 10, G: 20, B: 30, A: 0}, 255))
}

func TestFloat3(t *testing.T) {
	t.Parallel()

	t.Run("0は0になる", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, [3]float64{0, 0, 0}, colors.Float3(color.RGBA{R: 0, G: 0, B: 0, A: 255}))
	})

	t.Run("255は1になる", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, [3]float64{1, 1, 1}, colors.Float3(color.RGBA{R: 255, G: 255, B: 255, A: 255}))
	})

	t.Run("中間値は255で割った値になる", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, [3]float64{0.2, 0.4, 0.6}, colors.Float3(color.RGBA{R: 51, G: 102, B: 153, A: 255}))
	})

	t.Run("不透明さは結果に影響しない", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, [3]float64{0.2, 0.4, 0.6}, colors.Float3(color.RGBA{R: 51, G: 102, B: 153, A: 0}))
	})
}
