package lintrule_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// functionKey は F1 から F12 のキーの名前に完全一致する。射撃の ebiten.KeyF は拾わない
var functionKey = regexp.MustCompile(`^KeyF([1-9]|1[0-2])$`)

// functionKeyUses は root の下のテスト以外のファイルから、ebiten の F キーを名指す箇所を file:line で列挙する。
// allowedDir の下のファイルは数えない。画面の外の表は画面の表と別に読むので MustMerge で重なりを止められない。
// そこで F キーは画面の外の表を持つ allowedDir だけが使い、画面の表が F キーを使わないことをここで確かめる。
// 画面の表は internal の下にだけ置くので、実際の検査は internal を root にする
func functionKeyUses(root, allowedDir string) ([]string, error) {
	fset := token.NewFileSet()
	var found []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() && d.Name() == "testdata" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, allowedDir+"/") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		names := ebitenImportNames(f)
		if len(names) == 0 {
			return nil
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || !names[pkg.Name] || !functionKey.MatchString(sel.Sel.Name) {
				return true
			}
			found = append(found, rel+":"+strconv.Itoa(fset.Position(sel.Pos()).Line)+": "+pkg.Name+"."+sel.Sel.Name)
			return true
		})
		return nil
	})
	if err != nil {
		return nil, err
	}

	return found, nil
}

// ebitenImportNames はファイルが ebiten 本体を参照する名前を返す。別名で import していればその名前になる
func ebitenImportNames(f *ast.File) map[string]bool {
	names := map[string]bool{}
	for _, spec := range f.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil || path != "github.com/hajimehoshi/ebiten/v2" {
			continue
		}
		if spec.Name != nil {
			names[spec.Name.Name] = true
			continue
		}
		names["ebiten"] = true
	}

	return names
}

func TestFunctionKeyUses_Fキーはmaingameだけが使う(t *testing.T) {
	t.Parallel()

	root := filepath.Join(moduleRoot(t), "internal")
	found, err := functionKeyUses(root, "maingame")
	require.NoError(t, err)
	assert.Empty(t, found, "F キーは画面の外の表だけが使う。画面の表に足すと、画面の外の表と黙って重なる")
}

func TestFunctionKeyUses_Fキーを名指す箇所を列挙する(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write := func(rel, src string) {
		path := filepath.Join(root, filepath.FromSlash(rel))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(src), 0o600))
	}
	write("states/a.go", `package states

import (
	"github.com/hajimehoshi/ebiten/v2"
)

var keys = []ebiten.Key{
	ebiten.KeyF,
	ebiten.KeyF1,
	ebiten.KeyF12,
	ebiten.KeyF13,
}
`)
	write("states/b.go", `package states

import eb "github.com/hajimehoshi/ebiten/v2"

var key = eb.KeyF5
`)
	write("states/c.go", `package states

type local struct{ KeyF2 int }

var v = local{}.KeyF2
`)
	write("states/a_test.go", "package states\n\nimport \"github.com/hajimehoshi/ebiten/v2\"\n\nvar k = ebiten.KeyF4\n")
	write("states/testdata/x.go", "package x\n\nimport \"github.com/hajimehoshi/ebiten/v2\"\n\nvar k = ebiten.KeyF4\n")
	write("maingame/game.go", "package maingame\n\nimport \"github.com/hajimehoshi/ebiten/v2\"\n\nvar k = ebiten.KeyF3\n")
	write("maingamex/a.go", "package maingamex\n\nimport \"github.com/hajimehoshi/ebiten/v2\"\n\nvar k = ebiten.KeyF6\n")

	found, err := functionKeyUses(root, "maingame")
	require.NoError(t, err)
	assert.Equal(t, []string{
		"maingamex/a.go:5: ebiten.KeyF6",
		"states/a.go:9: ebiten.KeyF1",
		"states/a.go:10: ebiten.KeyF12",
		"states/b.go:5: eb.KeyF5",
	}, found)
}
