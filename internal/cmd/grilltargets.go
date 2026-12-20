package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"maps"
	"os/exec"
	"path"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/urfave/cli/v3"
)

// CmdGrillTargets は base から HEAD までに変えたテストを選び、繰り返す全ての回の実行を1行ずつ出すサブコマンド。
// 1行は「回の番号 GOMAXPROCS go test の引数」で、空白で区切る。
var CmdGrillTargets = &cli.Command{
	Name:      "grilltargets",
	Usage:     "print every run of the tests changed since base as: round GOMAXPROCS go-test-args",
	ArgsUsage: "<base>",
	Flags: []cli.Flag{
		&cli.IntFlag{Name: grillCountFlag, Usage: "runs of packages tested as a whole", Value: 3, Sources: cli.EnvVars("GRILL_COUNT")},
		&cli.IntFlag{Name: grillNamedCountFlag, Usage: "runs of tests selected by name", Value: 30, Sources: cli.EnvVars("GRILL_NAMED_COUNT")},
	},
	Action: runGrillTargets,
}

const (
	grillCountFlag      = "count"
	grillNamedCountFlag = "named-count"
)

// grillExcludedDir はテストの対象から外すディレクトリ。Makefile の GO_TEST_PKGS と揃える。
const grillExcludedDir = "internal/rawschema/gen"

// errGrillTargetsUsage は基点が渡されないか、回数が1未満のときに返す
var errGrillTargetsUsage = errors.New("usage: grilltargets [--count N] [--named-count N] <base>, N >= 1")

// grillFile は1つのテストファイルの base と HEAD の中身。nil はその版にファイルが無いことを表す。
type grillFile struct {
	path       string
	base, head []byte
}

func runGrillTargets(ctx context.Context, cmd *cli.Command) error {
	count, namedCount := cmd.Int(grillCountFlag), cmd.Int(grillNamedCountFlag)
	if cmd.Args().Len() != 1 || count < 1 || namedCount < 1 {
		return errGrillTargetsUsage
	}
	files, err := changedTestFiles(ctx, gitOutput, cmd.Args().Get(0))
	if err != nil {
		return err
	}
	targets, err := grillTargets(files)
	if err != nil {
		return err
	}
	for _, line := range grillPlan(targets, count, namedCount, runtime.NumCPU()) {
		if _, err := fmt.Fprintln(cmd.Writer, line); err != nil {
			return err
		}
	}
	return nil
}

// changedTestFiles は base と HEAD の分岐点から HEAD までに変えた *_test.go を、両方の版の中身付きで返す。
// git は git のコマンドを実行して標準出力を返す。
func changedTestFiles(ctx context.Context, git func(context.Context, ...string) ([]byte, error), base string) ([]grillFile, error) {
	mb, err := git(ctx, "merge-base", base, "HEAD")
	if err != nil {
		return nil, err
	}
	from := strings.TrimSpace(string(mb))
	// -z にしないと、ASCII でないパスが引用符付きで出て git show に渡せない
	status, err := git(ctx, "diff", "-z", "--no-renames", "--name-status", from, "HEAD", "--", "*_test.go")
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
		switch st {
		case "D":
			// Go のファイルが残っていないディレクトリは go test が no Go files で落ちる
			left, err := git(ctx, "ls-tree", "-z", "--name-only", "HEAD", "--", path.Dir(p)+"/")
			if err != nil {
				return nil, err
			}
			if !slices.ContainsFunc(strings.Split(string(left), "\x00"), func(n string) bool { return strings.HasSuffix(n, ".go") }) {
				continue
			}
		case "A":
			if f.head, err = git(ctx, "show", "HEAD:"+p); err != nil {
				return nil, err
			}
		default:
			if f.base, err = git(ctx, "show", from+":"+p); err != nil {
				return nil, err
			}
			if f.head, err = git(ctx, "show", "HEAD:"+p); err != nil {
				return nil, err
			}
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

// grillTargetSet は実行するテスト。whole はパッケージ全体を実行するパッケージ、named は run の名前で選ぶパッケージ。
type grillTargetSet struct {
	whole []string
	run   string
	named []string
}

// grillTargets は変えたテストファイルから実行するテストを選ぶ。
// Test・Example・Fuzz 関数だけが変わったパッケージは、その名前を -run で選ぶ。
// それ以外の宣言・副作用の import・ビルド条件・ディレクティブが変わったか、import のパスを差し替えたか、
// ファイルを消したパッケージは、
// どのテストに効くか分からないので全体を実行する。実行するものが無ければ空を返す。
// Test 関数は互いを呼ばない前提で、変えた関数を呼ぶほかの Test 関数は選ばない。
func grillTargets(files []grillFile) (grillTargetSet, error) {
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
			return grillTargetSet{}, err
		}
		head, err := parseTestFile(f.path, f.head)
		if err != nil {
			return grillTargetSet{}, err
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

	t := grillTargetSet{whole: slices.Sorted(maps.Keys(whole))}
	var names []string
	for pkg, ns := range named {
		if whole[pkg] {
			continue
		}
		t.named = append(t.named, pkg)
		names = append(names, ns...)
	}
	if len(t.named) > 0 {
		slices.Sort(names)
		slices.Sort(t.named)
		// 別のパッケージで同じ名前に当たっても余分に実行するだけになる
		t.run = "^(" + strings.Join(slices.Compact(names), "|") + ")$"
	}
	return t, nil
}

// grillPlan は繰り返す全ての回の実行を「回の番号 GOMAXPROCS go test の引数」の行で返す。
// パッケージ全体は count 回、名前で選んだテストは namedCount 回実行する。
// 1行を1つのプロセスで実行する。-count で1つのプロセスに重ねると、反復ぶん積み上がったメモリで runner が強制終了される。
// 名前で選んだテストは軽いので GOMAXPROCS を全コア・1・2 と巡回させ、スケジューリングを揺らす。
// go の -p と -parallel は GOMAXPROCS に従うので全コアに固定し、揺らすのは実行するスレッドの数だけにする。
// パッケージ全体は全コアのままにする。並列のテストが多く、1 にすると大きく延びる。
func grillPlan(t grillTargetSet, count, namedCount, nproc int) []string {
	var lines []string
	for round := 1; round <= max(count, namedCount); round++ {
		if len(t.whole) > 0 && round <= count {
			lines = append(lines, fmt.Sprintf("%d %d %s", round, nproc, strings.Join(t.whole, " ")))
		}
		if len(t.named) > 0 && round <= namedCount {
			procs := [3]int{nproc, 1, 2}[(round-1)%3]
			lines = append(lines, fmt.Sprintf("%d %d -p=%d -parallel=%d -run=%s %s", round, procs, nproc, nproc, t.run, strings.Join(t.named, " ")))
		}
	}
	return lines
}

// testFileDecls はテストファイルの宣言を整形した文字列。rest はテスト関数以外の宣言・副作用の import・ビルド条件を並べ替えたもの。
type testFileDecls struct {
	pkg     string
	imports []string
	tests   map[string]string
	rest    []string
}

// importsReplaced は import を消しつつ別の import を足したかを返す。別名の付け替えも差し替えとみなす。
// 足しただけ、消しただけなら、それを使うテストの変更として現れる。
// 同じ名前で別のパッケージへ差し替えると、テストの字面が同じでも意味が変わる。
func importsReplaced(base, head []string) bool {
	removed := slices.ContainsFunc(base, func(p string) bool { return !slices.Contains(head, p) })
	added := slices.ContainsFunc(head, func(p string) bool { return !slices.Contains(base, p) })
	return removed && added
}

// parseTestFile は src を宣言ごとに字句の並びにする。src が nil なら空を返す。
// doc コメントは比べず、その中の //go: のディレクティブだけを残す。ベンチは -bench を付けない go test では実行されないので比べない。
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
		if imp.Name == nil {
			d.imports = append(d.imports, imp.Path.Value)
			continue
		}
		d.imports = append(d.imports, imp.Name.Name+" "+imp.Path.Value)
		if imp.Name.Name == "_" || imp.Name.Name == "." {
			d.rest = append(d.rest, imp.Name.Name+" "+imp.Path.Value)
		}
	}
	for _, decl := range f.Decls {
		switch decl := decl.(type) {
		case *ast.GenDecl:
			if decl.Tok == token.IMPORT {
				continue
			}
			d.rest = append(d.rest, directives(decl.Doc)+declTokens(fset, src, decl, false))
		case *ast.FuncDecl:
			if decl.Recv == nil && hasTestPrefix(decl.Name.Name, "Benchmark") {
				continue
			}
			// Example は本文の // Output: が期待値なのでコメントも比べる
			isExample := decl.Recv == nil && hasTestPrefix(decl.Name.Name, "Example")
			text := directives(decl.Doc) + declTokens(fset, src, decl, isExample)
			if decl.Recv == nil && isTestFuncName(decl.Name.Name) {
				d.tests[decl.Name.Name] = text
			} else {
				d.rest = append(d.rest, text)
			}
		}
	}
	slices.Sort(d.imports)
	slices.Sort(d.rest)
	return d, nil
}

// declTokens は src の node の範囲を字句に分けて連ねる。位置・空行・コメントに左右されない。
// //go: のディレクティブは常に、ほかのコメントは withComments のときだけ含める。
func declTokens(fset *token.FileSet, src []byte, node ast.Node, withComments bool) string {
	body := src[fset.Position(node.Pos()).Offset:fset.Position(node.End()).Offset]
	var sc scanner.Scanner
	sc.Init(token.NewFileSet().AddFile("", -1, len(body)), body, nil, scanner.ScanComments)
	var b strings.Builder
	for {
		_, tok, lit := sc.Scan()
		switch {
		case tok == token.EOF:
			return b.String()
		case tok == token.COMMENT && !withComments && !strings.HasPrefix(lit, "//go:"):
			continue
		case tok == token.SEMICOLON:
			// 改行から補われた ; は lit が改行になる
			lit = ";"
		}
		b.WriteString(tok.String() + " " + lit + "\n")
	}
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
