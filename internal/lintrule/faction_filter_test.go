package lintrule_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// factionMarkers は陣営のマーカーの型名
var factionMarkers = map[string]bool{"FactionAlly": true, "FactionEnemy": true, "FactionNeutral": true}

// TestNoFactionFilter は systems と activity で、陣営のマーカーを型引数にして対象を絞ることを禁止する。
// 仕組みが働く相手を陣営で選ぶと、味方だけ冷える、敵だけ数える、のような陣営ごとの特例になる。
// 働く相手は、その仕組みが読む値を持つコンポーネントで絞る
func TestNoFactionFilter(t *testing.T) {
	t.Parallel()
	root := moduleRoot(t)
	fset := token.NewFileSet()

	var found []string
	for _, dir := range []string{"systems", "activity"} {
		err := filepath.WalkDir(filepath.Join(root, "internal", dir), func(path string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_gen.go") {
				return nil
			}
			f, perr := parser.ParseFile(fset, path, nil, 0)
			// ビルドが通れば必ずパースできる。失敗は検査漏れになるのでハードエラーにする
			require.NoError(t, perr, "パースできない: %s", path)
			for _, pos := range factionFilters(f) {
				p := fset.Position(pos)
				rel, relErr := filepath.Rel(root, p.Filename)
				if relErr != nil {
					rel = p.Filename
				}
				found = append(found, rel+":"+strconv.Itoa(p.Line))
			}
			return nil
		})
		require.NoError(t, err)
	}

	slices.Sort(found)
	require.Empty(t, found, "陣営のマーカーで対象を絞らない。仕組みが読む値を持つコンポーネントで絞る:\n%s", strings.Join(found, "\n"))
}

func TestFactionFilters(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want int
	}{
		{"味方のマーカーで絞ると違反", `_ = query.ActiveFilter3[gc.HealthStatus, gc.GridElement, gc.FactionAlly](world)`, 1},
		{"敵のマーカーで絞ると違反", `_ = ecs.NewFilter1[gc.FactionEnemy](w)`, 1},
		{"1つだけの型引数でも違反", `_ = query.ActiveFilter1[gc.FactionNeutral](world)`, 1},
		{"値を持つコンポーネントで絞るのは適合", `_ = query.ActiveFilter3[gc.HealthStatus, gc.BodyTemp, gc.GridElement](world)`, 0},
		{"陣営の有無を確かめるのは適合", `_ = world.Components.FactionEnemy.Has(e)`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			src := "package p\nfunc f() {\n" + tt.body + "\n}\n"
			f, err := parser.ParseFile(token.NewFileSet(), "x.go", src, 0)
			require.NoError(t, err)
			assert.Len(t, factionFilters(f), tt.want)
		})
	}
}

// factionFilters はファイルの中で、陣営のマーカーを型引数に渡す位置を返す
func factionFilters(f *ast.File) []token.Pos {
	isFaction := func(e ast.Expr) bool {
		sel, ok := e.(*ast.SelectorExpr)
		return ok && factionMarkers[sel.Sel.Name]
	}
	var found []token.Pos
	ast.Inspect(f, func(n ast.Node) bool {
		var indices []ast.Expr
		switch n := n.(type) {
		case *ast.IndexExpr:
			indices = []ast.Expr{n.Index}
		case *ast.IndexListExpr:
			indices = n.Indices
		default:
			return true
		}
		for _, e := range indices {
			if isFaction(e) {
				found = append(found, e.Pos())
			}
		}
		return true
	})
	return found
}
