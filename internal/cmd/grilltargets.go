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
	status, err := gitOutput(ctx, "diff", "--no-renames", "--name-status", from, "HEAD", "--", "*_test.go")
	if err != nil {
		return nil, err
	}
	var files []grillFile
	for line := range strings.Lines(string(status)) {
		st, p, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok || strings.HasPrefix(p, grillExcludedDir+"/") {
			continue
		}
		f := grillFile{path: p}
		if st != "A" {
			if f.base, err = gitOutput(ctx, "show", from+":"+p); err != nil {
				return nil, err
			}
		}
		if st == "D" {
			// ディレクトリごと消したパッケージは回せない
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
// それ以外の宣言・副作用の import・ビルド条件が変わったか、ファイルを消したパッケージは、
// どのテストに効くか分からないので全体を回す。何も回さないなら空を返す。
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
		if (f.base != nil && base.pkg != head.pkg) || !slices.Equal(base.rest, head.rest) {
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
		// 別のパッケージで同じ名前に当たっても余分に回るだけになる
		lines = append(lines, "-run=^("+strings.Join(slices.Compact(names), "|")+")$ "+strings.Join(pkgs, " "))
	}
	return lines, nil
}

// testFileDecls はテストファイルの宣言を整形した文字列。rest はテスト関数以外の宣言・副作用の import・ビルド条件を並べ替えたもの。
type testFileDecls struct {
	pkg   string
	tests map[string]string
	rest  []string
}

// parseTestFile は src を宣言ごとに整形する。src が nil なら空を返す。
// doc コメントは比べないよう外す。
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
			decl.Doc = nil
			if err := printer.Fprint(&buf, fset, decl); err != nil {
				return d, err
			}
			d.rest = append(d.rest, buf.String())
		case *ast.FuncDecl:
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
	slices.Sort(d.rest)
	return d, nil
}

// isTestFuncName は go test が名前で選ぶ関数かを返す。接頭辞の直後が小文字なら go test はテストとみなさない。
// TestMain は全てのテストに効くので含めない。
func isTestFuncName(name string) bool {
	if name == "TestMain" {
		return false
	}
	for _, prefix := range []string{"Test", "Example", "Fuzz"} {
		rest, ok := strings.CutPrefix(name, prefix)
		if !ok {
			continue
		}
		r, _ := utf8.DecodeRuneInString(rest)
		return rest == "" || !unicode.IsLower(r)
	}
	return false
}
