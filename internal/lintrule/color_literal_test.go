package lintrule_test

import (
	"go/ast"
	"go/constant"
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

// TestNoColorLiteral は色を値で直に書くことを禁止する。色は internal/colors のパレットの色か、それを指す用途の名前から引く。
// 各所で値を書くと、同じつもりの色が少しずつずれる。internal/colors の中と、テストと生成物は対象外。
func TestNoColorLiteral(t *testing.T) {
	t.Parallel()
	root := moduleRoot(t)
	colorsDir := filepath.Join(root, "internal", "colors") + string(filepath.Separator)
	fset := token.NewFileSet()

	var found []string
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, "_gen.go") || strings.HasPrefix(path, colorsDir) {
			return nil
		}
		f, perr := parser.ParseFile(fset, path, nil, 0)
		// ビルドが通れば必ずパースできる。失敗は検査漏れになるのでハードエラーにする
		require.NoError(t, perr, "パースできない: %s", path)
		for _, pos := range colorLiterals(f) {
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

	slices.Sort(found)
	require.Empty(t, found, "色を値で書かない。internal/colors のパレットの色か、それを指す用途の名前を使う:\n%s", strings.Join(found, "\n"))
}

func TestColorLiterals(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		body string
		want int
	}{
		{"値を並べた RGBA は違反", `_ = color.RGBA{255, 0, 0, 255}`, 1},
		{"別名で import しても違反", `_ = stdcolor.RGBA{255, 0, 0, 255}`, 1},
		{"image/color でない color パッケージは適合", `_ = othercolor.RGBA{255, 0, 0, 255}`, 0},
		{"欄の名前を付けた NRGBA は違反", `_ = color.NRGBA{R: 32, G: 32, B: 36, A: 255}`, 1},
		{"不透明さだけ書いても違反", `_ = color.RGBA{A: 255}`, 1},
		{"Gray も違反", `_ = color.Gray{Y: 128}`, 1},
		{"型の変換で包んでも違反", `_ = color.RGBA{R: uint8(200), G: g, B: b, A: a}`, 1},
		{"数の値どうしの式も違反", `_ = color.RGBA{R: 0x80 + 0x10, G: g, B: b, A: a}`, 1},
		{"変数に数の値を足すのは適合", `_ = color.RGBA{R: r + 1, G: g, B: b, A: a}`, 0},
		{"頂点の色を型の変換で包んでも違反", `_ = ebiten.Vertex{ColorR: float32(0.5), ColorG: g, ColorB: b}`, 1},
		{"別の色に不透明さの値を足して組むのは違反", `_ = color.RGBA{c.R, c.G, c.B, 255}`, 1},
		{"標準の白は違反", `_ = color.White`, 1},
		{"標準の透明は違反", `img.Fill(color.Transparent)`, 1},
		{"色の名前の浮動小数の配列は違反", `var fooColor = [3]float64{0.3, 0.6, 1.0}`, 1},
		{"tint の名前の浮動小数の配列も違反", `var warmTint = [3]float64{1, 0.8, 0.6}`, 1},
		{"頂点の色の欄に値を書くと違反", `_ = ebiten.Vertex{DstX: x, ColorR: 0.0, ColorG: 1.0, ColorB: 0.0, ColorA: 0.3}`, 1},
		{"頂点の不透明さだけ値で書くのは適合", `_ = ebiten.Vertex{DstX: x, ColorR: r, ColorG: g, ColorB: b, ColorA: 0.3}`, 0},
		{"column の名前の配列は適合", `var column = [3]float64{0.3, 0.6, 1.0}`, 0},
		{"色の名前の浮動小数の配列を := で作っても違反", `streakCol := [4]float32{0.7, 0.78, 0.9, 0.6}`, 1},
		{"空の RGBA は適合", `_ = color.RGBA{}`, 0},
		{"別の色から組むのは適合", `_ = color.RGBA{c.R, c.G, c.B, alpha}`, 0},
		{"テーマの名前は適合", `_ = theme.TextPrimary`, 0},
		{"色を掛けない恒等の配列は適合", `var tintColor = [3]float64{1, 1, 1}`, 0},
		{"字面が違っても値がそろう恒等の配列は適合", `var tintColor = [3]float64{1, 1.0, 1}`, 0},
		{"シフトを含む配列は値を求めず panic しない", `var warmTint = [3]float64{1 << 1, 0.8, 0.6}`, 0},
		{"整数どうしの割り算は切り捨てて比べる", `var halfTint = [3]float64{1 / 2, 0.5, 0.5}`, 1},
		{"浮動小数への変換の後の割り算は切り捨てない", `var tintColor = [3]float64{float64(1) / 2, 0, 0}`, 1},
		{"符号を付けた要素の配列も違反", `var warmTint = [3]float64{-0.1, 0.8, 0.6}`, 1},
		{"型の変換で包んだ要素の配列も違反", `var fogColor = [3]float32{float32(0.7), 0.8, 0.9}`, 1},
		{"長さを ... で書いた配列も違反", `var rimColor = [...]float64{0.3, 0.6, 1.0}`, 1},
		{"構造体の色の名前の欄に書いても違反", `_ = Light{Tint: [3]float64{1, 0.8, 0.6}}`, 1},
		{"欄への代入も違反", `s.tintColor = [3]float64{1, 0.8, 0.6}`, 1},
		{"色でない名前の配列は適合", `var alpha = [4]float64{0, 0, 1, 1}`, 0},
		{"color の型を名指すだけは適合", `var c color.RGBA`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			src := "package p\nimport (\n\t\"image/color\"\n\tstdcolor \"image/color\"\n\tothercolor \"example.com/color\"\n)\nfunc f() {\n" + tt.body + "\n}\n"
			f, err := parser.ParseFile(token.NewFileSet(), "x.go", src, 0)
			require.NoError(t, err)
			assert.Len(t, colorLiterals(f), tt.want)
		})
	}
}

// colorTypes は image/color の色の型の名前
var colorTypes = map[string]bool{
	"RGBA": true, "NRGBA": true, "RGBA64": true, "NRGBA64": true, "Gray": true, "Gray16": true,
	"Alpha": true, "Alpha16": true, "CMYK": true, "YCbCr": true, "NYCbCrA": true,
}

// standardColors は image/color の色の変数
var standardColors = map[string]bool{"White": true, "Black": true, "Transparent": true, "Opaque": true}

// colorName は色を持つ変数の名前の形。color と colour を含む名前、col で終わる名前、tint を含む名前
var colorName = regexp.MustCompile(`(?i)(colou?r|col$|tint)`)

// vertexColorFields は ebiten.Vertex の色の欄。不透明さの ColorA は色でないので見ない
var vertexColorFields = map[string]bool{"ColorR": true, "ColorG": true, "ColorB": true}

// colorLiterals はファイルの中で色を値で書いた箇所の位置を返す
func colorLiterals(f *ast.File) []token.Pos {
	pkgs := colorPkgNames(f)
	var found []token.Pos
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CompositeLit:
			if isColorPkgSelector(n.Type, pkgs, colorTypes) && hasBasicLit(n.Elts) {
				found = append(found, n.Pos())
			}
			if isVertex(n.Type) && hasVertexColorLit(n.Elts) {
				found = append(found, n.Pos())
			}
		case *ast.SelectorExpr:
			if isColorPkgSelector(n, pkgs, standardColors) {
				found = append(found, n.Pos())
			}
		case *ast.ValueSpec:
			for i, v := range n.Values {
				if i < len(n.Names) && colorName.MatchString(n.Names[i].Name) && isConstFloatColor(v) {
					found = append(found, v.Pos())
				}
			}
		case *ast.AssignStmt:
			for i, v := range n.Rhs {
				if i >= len(n.Lhs) {
					break
				}
				if name, ok := exprName(n.Lhs[i]); ok && colorName.MatchString(name) && isConstFloatColor(v) {
					found = append(found, v.Pos())
				}
			}
		case *ast.KeyValueExpr:
			if key, ok := n.Key.(*ast.Ident); ok && colorName.MatchString(key.Name) && isConstFloatColor(n.Value) {
				found = append(found, n.Value.Pos())
			}
		}
		return true
	})
	return found
}

// colorPkgNames はファイルが image/color を呼ぶ名前を返す。別名で import しても拾う
func colorPkgNames(f *ast.File) map[string]bool {
	names := map[string]bool{}
	for _, imp := range f.Imports {
		if path, err := strconv.Unquote(imp.Path.Value); err != nil || path != "image/color" {
			continue
		}
		if imp.Name != nil {
			names[imp.Name.Name] = true
		} else {
			names["color"] = true
		}
	}
	return names
}

// isVertex は e が ebiten.Vertex かを返す
func isVertex(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "ebiten" && sel.Sel.Name == "Vertex"
}

// hasVertexColorLit は頂点の色の欄に数の値を直に書いたものがあるかを返す
func hasVertexColorLit(elts []ast.Expr) bool {
	for _, e := range elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok || !vertexColorFields[key.Name] {
			continue
		}
		if isConstExpr(kv.Value) {
			return true
		}
	}
	return false
}

// isColorPkgSelector は e が image/color の <names のどれか> かを返す
func isColorPkgSelector(e ast.Expr, pkgs, names map[string]bool) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkgs[pkg.Name] && names[sel.Sel.Name]
}

// hasBasicLit は要素に数の値を直に書いたものがあるかを返す。欄の名前を付けた書き方も見る
func hasBasicLit(elts []ast.Expr) bool {
	for _, e := range elts {
		if kv, ok := e.(*ast.KeyValueExpr); ok {
			e = kv.Value
		}
		if isConstExpr(e) {
			return true
		}
	}
	return false
}

// conversionTypes は数の値を包む型の変換の名前
var conversionTypes = map[string]bool{
	"uint8": true, "uint16": true, "uint32": true, "int": true, "float32": true, "float64": true,
}

// isConstExpr は e が数の値だけでできた式かを返す。括弧、符号、数の値どうしの演算、型の変換はほどいて見る。
// 定数の名前を経た値は見ない
func isConstExpr(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.BasicLit:
		return true
	case *ast.ParenExpr:
		return isConstExpr(e.X)
	case *ast.UnaryExpr:
		return isConstExpr(e.X)
	case *ast.BinaryExpr:
		return isConstExpr(e.X) && isConstExpr(e.Y)
	case *ast.CallExpr:
		fn, ok := e.Fun.(*ast.Ident)
		return ok && conversionTypes[fn.Name] && len(e.Args) == 1 && isConstExpr(e.Args[0])
	}
	return false
}

// isConstFloatColor は e が浮動小数の3つか4つの配列で、全てを数の値で書き、値がそろっていないかを返す。
// 全てが同じ値の配列は、色を掛けない恒等や灰色の初期値なので対象にしない
func isConstFloatColor(e ast.Expr) bool {
	lit, ok := e.(*ast.CompositeLit)
	if !ok || len(lit.Elts) < 3 || len(lit.Elts) > 4 {
		return false
	}
	at, ok := lit.Type.(*ast.ArrayType)
	if !ok {
		return false
	}
	elem, ok := at.Elt.(*ast.Ident)
	if !ok || (elem.Name != "float64" && elem.Name != "float32") {
		return false
	}
	// 長さは 3 か 4 を書くか、[...] で要素の数に任せる
	switch n := at.Len.(type) {
	case *ast.BasicLit:
		if n.Value != "3" && n.Value != "4" {
			return false
		}
	case *ast.Ellipsis:
	default:
		return false
	}
	var first constant.Value
	differ := false
	for _, el := range lit.Elts {
		v, ok := constValue(el)
		if !ok {
			return false
		}
		if first == nil {
			first = v
		} else if !constant.Compare(first, token.EQL, v) {
			differ = true
		}
	}
	return differ
}

// constValue は数の値だけでできた式の値を返す。isConstExpr と同じく括弧・符号・演算・型の変換をほどく。
// 値で比べるので、1 と 1.0 は同じ値になる
func constValue(e ast.Expr) (constant.Value, bool) {
	switch e := e.(type) {
	case *ast.BasicLit:
		v := constant.MakeFromLiteral(e.Value, e.Kind, 0)
		return v, v.Kind() != constant.Unknown
	case *ast.ParenExpr:
		return constValue(e.X)
	case *ast.UnaryExpr:
		x, ok := constValue(e.X)
		if !ok {
			return nil, false
		}
		return constant.UnaryOp(e.Op, x, 0), true
	case *ast.BinaryExpr:
		x, okX := constValue(e.X)
		y, okY := constValue(e.Y)
		if !okX || !okY {
			return nil, false
		}
		switch e.Op {
		case token.ADD, token.SUB, token.MUL:
			return constant.BinaryOp(x, e.Op, y), true
		case token.QUO:
			// 整数どうしの割り算は Go と同じく切り捨てる。BinaryOp は QUO_ASSIGN で切り捨てる
			if x.Kind() == constant.Int && y.Kind() == constant.Int {
				if constant.Sign(y) == 0 {
					return nil, false
				}
				return constant.BinaryOp(x, token.QUO_ASSIGN, y), true
			}
			return constant.BinaryOp(x, e.Op, y), true
		default:
			// シフトや比較は BinaryOp に渡すと panic するので、値を求めない
			return nil, false
		}
	case *ast.CallExpr:
		fn, ok := e.Fun.(*ast.Ident)
		if !ok || !conversionTypes[fn.Name] || len(e.Args) != 1 {
			return nil, false
		}
		v, ok := constValue(e.Args[0])
		// 浮動小数への変換は Go と同じく浮動小数の値にし、後の割り算を切り捨てない
		if ok && (fn.Name == "float32" || fn.Name == "float64") {
			v = constant.ToFloat(v)
		}
		return v, ok
	}
	return nil, false
}

// exprName は代入の左辺の名前を返す。s.tintColor のようなセレクタは欄の名前を返す
func exprName(e ast.Expr) (string, bool) {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name, true
	case *ast.SelectorExpr:
		return e.Sel.Name, true
	}
	return "", false
}
