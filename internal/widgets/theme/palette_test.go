package theme_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPaletteNames_パレットの変数を全て名前で引ける は palette.go で rgb から作る変数と、raw が引く名前がそろうことを確かめる。
// 変数を足して名前の表に足し忘れると、raw から引けない色になる
func TestPaletteNames_パレットの変数を全て名前で引ける(t *testing.T) {
	t.Parallel()
	f, err := parser.ParseFile(token.NewFileSet(), "palette.go", nil, 0)
	require.NoError(t, err)

	var vars []string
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
			if fn, ok := call.Fun.(*ast.Ident); ok && fn.Name == "rgb" {
				vars = append(vars, strings.ToLower(spec.Names[i].Name))
			}
		}
		return true
	})
	require.NotEmpty(t, vars)
	assert.ElementsMatch(t, vars, theme.PaletteNames())
}

func TestMustPaletteColor(t *testing.T) {
	t.Parallel()
	assert.Equal(t, theme.Red3, theme.MustPaletteColor("red3"))
	assert.Panics(t, func() { theme.MustPaletteColor("crimson") })
}
