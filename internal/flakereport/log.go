package flakereport

import (
	"bufio"
	"errors"
	"io"
	"regexp"
	"strings"
)

// modulePrefix はパッケージ名の表示で省く接頭辞
const modulePrefix = "github.com/kijimaD/ruins/"

var (
	timestampRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z `)
	ansiRe      = regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")
	pkgEndRe    = regexp.MustCompile(`^(ok|FAIL|\?)\s*\t(\S+)(?:\s+\[(build failed|setup failed)\])?`)
	failRe      = regexp.MustCompile(`^\s*--- FAIL: (\S+)`)
	runRe       = regexp.MustCompile(`^=== (?:RUN|CONT|NAME)\s+(\S+)`)
	runningRe   = regexp.MustCompile(`^\s+(\S+) \(`)
	crashRe     = regexp.MustCompile(`^(panic: |fatal error: |SIG[A-Z]+: |WARNING: DATA RACE)`)
	hexRe       = regexp.MustCompile(`0x[0-9a-f]+`)
)

// signature はテスト単位の失敗の同定に使う組
type signature struct {
	pkg    string
	test   string
	detail string
}

// parseLog は go test -v の出力を含むジョブのログから、失敗したパッケージごとの signature を返す
func parseLog(r io.Reader) ([]signature, error) {
	var (
		sigs    []signature
		failed  []string
		lastRun string
		crash   string
		// 並列のテストでは最後の === RUN が止まったテストと一致しないので、時間切れの running tests: の次の行を優先する
		running bool
	)
	br := bufio.NewReader(r)
	for {
		raw, err := br.ReadString('\n')
		if raw != "" {
			line := normalizeLine(raw)
			afterRunning := running
			running = false
			switch {
			case afterRunning && runningRe.MatchString(line):
				lastRun = runningRe.FindStringSubmatch(line)[1]
			case strings.TrimSpace(line) == "running tests:":
				running = true
			case failRe.MatchString(line):
				failed = append(failed, failRe.FindStringSubmatch(line)[1])
			case runRe.MatchString(line):
				lastRun = runRe.FindStringSubmatch(line)[1]
			case crash == "" && crashRe.MatchString(line):
				crash = hexRe.ReplaceAllString(line, "0x?")
			case pkgEndRe.MatchString(line):
				m := pkgEndRe.FindStringSubmatch(line)
				if crash == "" {
					crash = m[3]
				}
				if m[1] == "FAIL" {
					sigs = append(sigs, packageSignatures(strings.TrimPrefix(m[2], modulePrefix), failed, lastRun, crash)...)
				}
				failed, lastRun, crash = nil, "", ""
			}
		}
		if errors.Is(err, io.EOF) {
			return sigs, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func normalizeLine(raw string) string {
	line := strings.TrimRight(raw, "\r\n")
	line = timestampRe.ReplaceAllString(line, "")
	return ansiRe.ReplaceAllString(line, "")
}

// packageSignatures は1つの失敗したパッケージの signature を、失敗したテストの末端ごとに作る
func packageSignatures(pkg string, failed []string, lastRun, crash string) []signature {
	if len(failed) == 0 {
		return []signature{{pkg: pkg, test: lastRun, detail: crash}}
	}
	var sigs []signature
	seen := map[string]bool{}
	for _, name := range failed {
		if seen[name] || hasChild(name, failed) {
			continue
		}
		seen[name] = true
		sigs = append(sigs, signature{pkg: pkg, test: name, detail: crash})
	}
	return sigs
}

func hasChild(name string, names []string) bool {
	for _, n := range names {
		if strings.HasPrefix(n, name+"/") {
			return true
		}
	}
	return false
}
