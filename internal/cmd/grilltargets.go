package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"maps"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/urfave/cli/v3"
)

// CmdGrillTargets は base から HEAD までに変えたテストを選び、go test に渡す引数を1行ずつ出すサブコマンド。
var CmdGrillTargets = &cli.Command{
	Name:      "grilltargets",
	Usage:     "print go test arguments for the tests changed since base, one invocation per line",
	ArgsUsage: "<base>",
	Action:    runGrillTargets,
}

// grillExcludedDir はテストの対象から外すディレクトリ。Go の型を生成するだけのコマンドで、make test も外している。
const grillExcludedDir = "internal/rawschema/gen"

// errGrillTargetsUsage は基点が渡されないときに返す
var errGrillTargetsUsage = errors.New("usage: grilltargets <base>")

// grillFile は1つのテストファイルの base と HEAD の中身。nil はその版にファイルが無いことを表す。
type grillFile struct {
	path       string
	base, head []byte
}

func runGrillTargets(ctx context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 1 {
		return errGrillTargetsUsage
	}
	files, err := changedTestFiles(ctx, cmd.Args().Get(0))
	if err != nil {
		return err
	}
	lines, err := grillTargets(files)
	if err != nil {
		return err
	}
	for _, line := range lines {
		if _, err := fmt.Fprintln(cmd.Writer, line); err != nil {
			return err
		}
	}
	return nil
}

// changedTestFiles は base と HEAD の分岐点から HEAD までに変えた *_test.go を、両方の版の中身付きで返す。
func changedTestFiles(ctx context.Context, base string) ([]grillFile, error) {
	mb, err := gitOutput(ctx, "merge-base", base, "HEAD")
	if err != nil {
		return nil, err
	}
	from := strings.TrimSpace(string(mb))
	// -z にしないと、ASCII でないパスが引用符付きで出て git show に渡せない
	status, err := gitOutput(ctx, "diff", "-z", "--no-renames", "--name-status", from, "HEAD", "--", "*_test.go")
	if err != nil {
		return nil, err
	}
	fields := strings.Split(strings.TrimSuffix(string(status), "\x00"), "\x00")
	var files []grillFile
	for i := 0; i+1 < len(fields); i += 2 {
		st, p := fields[i], fields[i+1]
		if strings.HasPrefix(p, grillExcludedDir+"/") {
			continue
		}
		f := grillFile{path: p}
		if st != "A" {
			if f.base, err = gitOutput(ctx, "show", from+":"+p); err != nil {
				return nil, err
			}
		}
		if st == "D" {
			// ディレクトリごと消したパッケージは実行できない
			if _, err := os.Stat(path.Dir(p)); err != nil {
				continue
			}
		} else if f.head, err = gitOutput(ctx, "show", "HEAD:"+p); err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

func gitOutput(ctx context.Context, args ...string) ([]byte, error) {
	var stderr bytes.Buffer
	c := exec.CommandContext(ctx, "git", args...)
	c.Stderr = &stderr
	out, err := c.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, stderr.String())
	}
	return out, nil
}

// grillTargets は変えたテストファイルから go test の引数を1行ずつ返す。
// Test・Example・Fuzz 関数だけが変わったパッケージは、その名前を -run で選ぶ。
// それ以外の宣言・副作用の import・ビルド条件・ディレクティブが変わったか、import のパスを差し替えたか、
// ファイルを消したパッケージは、
// どのテストに効くか分からないので全体を実行する。実行するものが無ければ空を返す。
func grillTargets(files []grillFile) ([]string, error) {
	whole := map[string]bool{}
	named := map[string][]string{}
	for _, f := range files {
		pkg := "./" + path.Dir(f.path)
		if f.head == nil {
			whole[pkg] = true
			continue
		}
		base, err := parseTestFile(f.path, f.base)
		if err != nil {
			return nil, err
		}
		head, err := parseTestFile(f.path, f.head)
		if err != nil {
			return nil, err
		}
		if (f.base != nil && base.pkg != head.pkg) || !slices.Equal(base.rest, head.rest) || importsReplaced(base.imports, head.imports) {
			whole[pkg] = true
			continue
		}
		for name, src := range head.tests {
			if old, ok := base.tests[name]; !ok || old != src {
				named[pkg] = append(named[pkg], name)
			}
		}
	}

	var lines []string
	if len(whole) > 0 {
		lines = append(lines, strings.Join(slices.Sorted(maps.Keys(whole)), " "))
	}
	var names, pkgs []string
	for pkg, ns := range named {
		if whole[pkg] {
			continue
		}
		pkgs = append(pkgs, pkg)
		names = append(names, ns...)
	}
	if len(pkgs) > 0 {
		slices.Sort(names)
		slices.Sort(pkgs)
		// 別のパッケージで同じ名前に当たっても余分に実行するだけになる
		lines = append(lines, "-run=^("+strings.Join(slices.Compact(names), "|")+")$ "+strings.Join(pkgs, " "))
	}
	return lines, nil
}

// testFileDecls はテストファイルの宣言を整形した文字列。rest はテスト関数以外の宣言・副作用の import・ビルド条件を並べ替えたもの。
type testFileDecls struct {
	pkg     string
	imports []string
	tests   map[string]string
	rest    []string
}

// importsReplaced は import のパスを消しつつ別のパスを足したかを返す。
// 足しただけ、消しただけなら、それを使うテストの変更として現れる。
// 同じ名前で別のパッケージへ差し替えると、テストの字面が同じでも意味が変わる。
func importsReplaced(base, head []string) bool {
	removed := slices.ContainsFunc(base, func(p string) bool { return !slices.Contains(head, p) })
	added := slices.ContainsFunc(head, func(p string) bool { return !slices.Contains(base, p) })
	return removed && added
}

// parseTestFile は src を宣言ごとに整形する。src が nil なら空を返す。
// doc コメントは比べないよう外し、その中の //go: のディレクティブだけを残す。ベンチは -bench を付けない go test では実行されないので比べない。
func parseTestFile(name string, src []byte) (testFileDecls, error) {
	d := testFileDecls{tests: map[string]string{}}
	if src == nil {
		return d, nil
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.ParseComments)
	if err != nil {
		return d, err
	}
	d.pkg = f.Name.Name
	for _, cg := range f.Comments {
		if cg.Pos() < f.Package {
			for _, c := range cg.List {
				if strings.HasPrefix(c.Text, "//go:") {
					d.rest = append(d.rest, c.Text)
				}
			}
		}
	}
	for _, imp := range f.Imports {
		d.imports = append(d.imports, imp.Path.Value)
		if imp.Name != nil && (imp.Name.Name == "_" || imp.Name.Name == ".") {
			d.rest = append(d.rest, imp.Name.Name+" "+imp.Path.Value)
		}
	}
	for _, decl := range f.Decls {
		var buf bytes.Buffer
		switch decl := decl.(type) {
		case *ast.GenDecl:
			if decl.Tok == token.IMPORT {
				continue
			}
			buf.WriteString(directives(decl.Doc))
			decl.Doc = nil
			if err := printer.Fprint(&buf, fset, decl); err != nil {
				return d, err
			}
			d.rest = append(d.rest, buf.String())
		case *ast.FuncDecl:
			if decl.Recv == nil && hasTestPrefix(decl.Name.Name, "Benchmark") {
				continue
			}
			buf.WriteString(directives(decl.Doc))
			decl.Doc = nil
			if err := printer.Fprint(&buf, fset, decl); err != nil {
				return d, err
			}
			if decl.Recv == nil && isTestFuncName(decl.Name.Name) {
				d.tests[decl.Name.Name] = buf.String()
			} else {
				d.rest = append(d.rest, buf.String())
			}
		}
	}
	slices.Sort(d.imports)
	slices.Sort(d.rest)
	return d, nil
}

func directives(doc *ast.CommentGroup) string {
	if doc == nil {
		return ""
	}
	var b strings.Builder
	for _, c := range doc.List {
		if strings.HasPrefix(c.Text, "//go:") {
			b.WriteString(c.Text + "\n")
		}
	}
	return b.String()
}

// isTestFuncName は go test が名前で選ぶ関数かを返す。TestMain は全てのテストに効くので含めない。
func isTestFuncName(name string) bool {
	return name != "TestMain" && (hasTestPrefix(name, "Test") || hasTestPrefix(name, "Example") || hasTestPrefix(name, "Fuzz"))
}

// hasTestPrefix は name が go test の決まりで prefix の関数かを返す。接頭辞の直後が小文字なら go test はそうみなさない。
func hasTestPrefix(name, prefix string) bool {
	rest, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return false
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return rest == "" || !unicode.IsLower(r)
}
