package lintrule_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rawIDShape は raw の行の id の書式。この形の文字列リテラルを id とみなす
var rawIDShape = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// rawIDFields は raw の行の id を持つ欄の名前。この欄と id の形の文字列リテラルを比べると、物ごとの特例になる
var rawIDFields = map[string]bool{
	"ID": true, "Id": true, "Name": true, "Prop": true, "Terrain": true, "Decor": true, "Tile": true, "SpriteSheetName": true,
}

// rawIDLiteralAllowed は raw の id の文字列リテラルを書いてよいファイル。値は理由
var rawIDLiteralAllowed = map[string]string{
	"internal/states/debug_menu.go": "デバッグの選択肢が、試す物を id で名指しする",
}

// TestNoRawIDLiteralCompare は raw の行の id を持つ欄と、id の形の文字列リテラルを比べることを禁止する。
// 物を id で見分けると、同じ性質の別の行を足したときに Go を直す必要が出る。行の欄や、実体の持つコンポーネントで判定する
func TestNoRawIDLiteralCompare(t *testing.T) {
	t.Parallel()
	found := walkRawIDLiterals(t, rawIDLiteralCompares)
	require.Empty(t, found, "raw の id の文字列リテラルと比べない。行の欄やコンポーネントで判定する:\n%s", strings.Join(found, "\n"))
}

// TestNoRawIDLiteralArg は raw と lifecycle の関数へ、id の形の文字列リテラルを渡すことを禁止する。
// Go が行を名指しすると、行の名前を変えたときに読み込みでなく動かした時に壊れる。名指しは行の欄が指す id を渡す。
// 見るのはパッケージ名を付けた呼び出しの文字列リテラルだけで、raw と lifecycle の中の呼び出しと、定数を通す名指しは見ない。
// 定数で名指しする行は、その定数1か所に集める
func TestNoRawIDLiteralArg(t *testing.T) {
	t.Parallel()
	found := walkRawIDLiterals(t, rawIDLiteralArgs)
	require.Empty(t, found, "raw と lifecycle へ raw の id の文字列リテラルを渡さない。行の欄が指す id を渡す:\n%s", strings.Join(found, "\n"))
}

// walkRawIDLiterals は internal の生成物とテストを除く Go のファイルを歩き、check が返す位置を集める。許可したファイルは除く
func walkRawIDLiterals(t *testing.T, check func(*ast.File) []token.Pos) []string {
	t.Helper()
	root := moduleRoot(t)
	fset := token.NewFileSet()
	var found []string
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		if _, ok := rawIDLiteralAllowed[filepath.ToSlash(rel)]; ok {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() && rel == filepath.Join("internal", "lintrule") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_gen.go") {
			return nil
		}
		f, perr := parser.ParseFile(fset, path, nil, 0)
		// ビルドが通れば必ずパースできる。失敗は検査漏れになるのでハードエラーにする
		require.NoError(t, perr, "パースできない: %s", path)
		for _, pos := range check(f) {
			found = append(found, rel+":"+strconv.Itoa(fset.Position(pos).Line))
		}
		return nil
	})
	require.NoError(t, err)
	slices.Sort(found)
	return found
}

func TestRawIDLiteralAllowed_許可したパスが実在する(t *testing.T) {
	t.Parallel()
	root := moduleRoot(t)
	for path := range rawIDLiteralAllowed {
		_, err := os.Stat(filepath.Join(root, path))
		assert.NoError(t, err, "許可したパスが無い: %s", path)
	}
}

func TestRawIDLiteralCompares(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want int
	}{
		{"行の id の欄と == で比べると違反", `_ = rawID.ID == "hearth"`, 1},
		{"!= で比べても違反", `_ = cell.Prop != "door"`, 1},
		{"左に置いても違反", `_ = "door" == cell.Prop`, 1},
		{"欄の値の switch の case に並べると違反", "switch cell.Prop {\ncase \"warp_next\", \"door\":\n}", 2},
		{"式の switch の case で比べても違反", "switch {\ncase cell.Prop == \"door\":\n}", 1},
		{"行の欄が指す id と比べるのは適合", `_ = tile.Id == r.Tiles.Wall`, 0},
		{"空と比べるのは適合", `_ = cell.Prop == ""`, 0},
		{"id の形でない文字列は適合", `_ = imp.Name.Name == "_"`, 0},
		{"id の欄でない欄は適合", `_ = runtime.GOOS == "js"`, 0},
		{"変数の switch は適合", "switch key {\ncase \"world\":\n}", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			src := "package p\nfunc f() {\n" + tt.body + "\n}\n"
			f, err := parser.ParseFile(token.NewFileSet(), "x.go", src, 0)
			require.NoError(t, err)
			assert.Len(t, rawIDLiteralCompares(f), tt.want)
		})
	}
}

func TestRawIDLiteralArgs(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want int
	}{
		{"lifecycle へ id を渡すと違反", `_, _ = lifecycle.SpawnProp(world, "warp_next", 1, 2)`, 1},
		{"raw へ id を渡すと違反", `_, _ = raw.NewPropSpec(raws, "door")`, 1},
		{"行の欄が指す id を渡すのは適合", `_, _ = lifecycle.SpawnProp(world, def.PrevPortal(), 1, 2)`, 0},
		{"id の形でない文字列は適合", `_ = raw.Parse("1 kg")`, 0},
		{"ほかのパッケージは適合", `_ = query.T(world, "label")`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			src := "package p\nfunc f() {\n" + tt.body + "\n}\n"
			f, err := parser.ParseFile(token.NewFileSet(), "x.go", src, 0)
			require.NoError(t, err)
			assert.Len(t, rawIDLiteralArgs(f), tt.want)
		})
	}
}

// isRawIDLiteral は e が id の形の文字列リテラルかを返す
func isRawIDLiteral(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	s, err := strconv.Unquote(lit.Value)
	return err == nil && rawIDShape.MatchString(s)
}

// isRawIDField は e が raw の行の id を持つ欄の参照かを返す
func isRawIDField(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	return ok && rawIDFields[sel.Sel.Name]
}

// rawIDLiteralCompares はファイルの中で、id の欄と id の形の文字列リテラルを比べる式の位置を返す
func rawIDLiteralCompares(f *ast.File) []token.Pos {
	var found []token.Pos
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BinaryExpr:
			if (n.Op == token.EQL || n.Op == token.NEQ) &&
				(isRawIDField(n.X) && isRawIDLiteral(n.Y) || isRawIDLiteral(n.X) && isRawIDField(n.Y)) {
				found = append(found, n.Pos())
			}
		case *ast.SwitchStmt:
			if n.Tag == nil || !isRawIDField(n.Tag) {
				return true
			}
			for _, stmt := range n.Body.List {
				cc, ok := stmt.(*ast.CaseClause)
				if !ok {
					continue
				}
				for _, e := range cc.List {
					if isRawIDLiteral(e) {
						found = append(found, e.Pos())
					}
				}
			}
		}
		return true
	})
	return found
}

// rawIDLiteralArgs はファイルの中で、raw と lifecycle の関数へ id の形の文字列リテラルを渡す引数の位置を返す
func rawIDLiteralArgs(f *ast.File) []token.Pos {
	var found []token.Pos
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok || pkg.Name != "raw" && pkg.Name != "lifecycle" {
			return true
		}
		for _, arg := range call.Args {
			if isRawIDLiteral(arg) {
				found = append(found, arg.Pos())
			}
		}
		return true
	})
	return found
}
