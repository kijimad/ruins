package flakereport

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"
)

const (
	// maxSignatureRows は本文が長くなりすぎないよう、テストの失敗の表に載せる行の上限
	maxSignatureRows = 50
	// maxNoteRunes は注記を表に載せるときの長さの上限
	maxNoteRunes = 60
	day          = 24 * time.Hour
)

// errInvalidDays は days が前半と後半に等分できないときに返す
var errInvalidDays = errors.New("days must be an even number of 2 or more")

// Write は dir の取得結果を読み、now から days 日前までの集計を Markdown で w に書く。
// 失敗率は直近の days/2 日とその前の days/2 日を並べる。
func Write(w io.Writer, dir string, now time.Time, days int) error {
	if days < 2 || days%2 != 0 {
		return fmt.Errorf("%w: %d", errInvalidDays, days)
	}
	records, err := load(dir)
	if err != nil {
		return err
	}
	return render(w, records, now, days)
}

func render(w io.Writer, records []*record, now time.Time, days int) error {
	half := days / 2
	recentFrom := now.Add(-time.Duration(half) * day)
	olderFrom := recentFrom.Add(-time.Duration(half) * day)
	var inWindow []*record
	for _, r := range records {
		if !r.CompletedAt.Before(olderFrom) && !r.CompletedAt.After(now) {
			inWindow = append(inWindow, r)
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# CI のフレーク集計\n\n")
	fmt.Fprintf(&b, "check.yml の直近 %d 日の実行を schedule の workflow が毎日集計し、この本文を上書きする。生成 %s。\n\n", days, now.UTC().Format("2006-01-02 15:04 UTC"))
	if n := countMissingLogs(inWindow); n > 0 {
		fmt.Fprintf(&b, "ログを取れなかった失敗が %d 件ある。その分は失敗の型が other になり、テストの失敗の表から漏れる。\n\n", n)
	}
	writeRates(&b, inWindow, recentFrom, half)
	writeCauses(&b, inWindow)
	writeSignatures(&b, inWindow)
	_, err := io.WriteString(w, b.String())
	return err
}

// countMissingLogs はログを読むはずだったのに無かった失敗を数える。
// 通信切れと停止はテストの出力が残らないので、ログを取りに行かない。
func countMissingLogs(records []*record) int {
	n := 0
	for _, r := range records {
		if r.failed && !r.hasLog && r.cause != causeRunnerLost && r.cause != causeShutdown {
			n++
		}
	}
	return n
}

type rate struct{ failed, total int }

// ratio は母数が無いとき -1 を返し、並べたとき末尾に寄せる
func (r rate) ratio() float64 {
	if r.total == 0 {
		return -1
	}
	return float64(r.failed) / float64(r.total)
}

func (r rate) String() string {
	if r.total == 0 {
		return "-"
	}
	return fmt.Sprintf("%d/%d %.0f%%", r.failed, r.total, float64(r.failed*100)/float64(r.total))
}

func writeRates(b *strings.Builder, records []*record, recentFrom time.Time, half int) {
	type row struct {
		name          string
		recent, older rate
	}
	rows := map[string]*row{}
	for _, r := range records {
		rw := rows[r.Name]
		if rw == nil {
			rw = &row{name: r.Name}
			rows[r.Name] = rw
		}
		target := &rw.older
		if !r.CompletedAt.Before(recentFrom) {
			target = &rw.recent
		}
		target.total++
		if r.failed {
			target.failed++
		}
	}
	sorted := slices.Collect(maps.Values(rows))
	slices.SortFunc(sorted, func(a, b *row) int {
		return cmp.Or(
			cmp.Compare(b.recent.ratio(), a.recent.ratio()),
			cmp.Compare(a.name, b.name),
		)
	})

	fmt.Fprintf(b, "## ジョブの失敗率\n\n")
	fmt.Fprintf(b, "| ジョブ | 直近 %d 日 | その前の %d 日 |\n|---|---|---|\n", half, half)
	for _, rw := range sorted {
		fmt.Fprintf(b, "| %s | %s | %s |\n", cell(rw.name), rw.recent, rw.older)
	}
	b.WriteString("\n")
}

// latest は表の行ごとに最後に出た失敗を指す
type latest struct {
	count int
	last  *record
}

func (l *latest) add(r *record) {
	l.count++
	if l.count == 1 || r.CompletedAt.After(l.last.CompletedAt) {
		l.last = r
	}
}

func (l *latest) link() string {
	return fmt.Sprintf("[%s](%s)", l.last.CompletedAt.UTC().Format("01-02"), l.last.HTMLURL)
}

func writeCauses(b *strings.Builder, records []*record) {
	type key struct {
		job   string
		cause cause
		step  string
	}
	rows := map[key]*latest{}
	for _, r := range records {
		if !r.failed {
			continue
		}
		k := key{job: r.Name, cause: r.cause, step: r.failedStep}
		if rows[k] == nil {
			rows[k] = &latest{}
		}
		rows[k].add(r)
	}
	keys := slices.Collect(maps.Keys(rows))
	slices.SortFunc(keys, func(a, b key) int {
		return cmp.Or(
			cmp.Compare(rows[b].count, rows[a].count),
			cmp.Compare(a.job, b.job),
			cmp.Compare(a.cause, b.cause),
			cmp.Compare(a.step, b.step),
		)
	})

	fmt.Fprintf(b, "## 失敗の型\n\n")
	fmt.Fprintf(b, "| ジョブ | 型 | 失敗した step | 件数 | 注記 | 最後 |\n|---|---|---|---|---|---|\n")
	for _, k := range keys {
		l := rows[k]
		note := ""
		if len(l.last.annotations) > 0 {
			note = truncate(l.last.annotations[0], maxNoteRunes)
		}
		fmt.Fprintf(b, "| %s | %s | %s | %d | %s | %s |\n", cell(k.job), k.cause, cell(k.step), l.count, cell(note), l.link())
	}
	b.WriteString("\n")
}

func writeSignatures(b *strings.Builder, records []*record) {
	type row struct {
		latest
		branches map[string]bool
	}
	rows := map[signature]*row{}
	for _, r := range records {
		for _, s := range r.signatures {
			if rows[s] == nil {
				rows[s] = &row{branches: map[string]bool{}}
			}
			rows[s].add(r)
			rows[s].branches[r.HeadBranch] = true
		}
	}
	keys := slices.Collect(maps.Keys(rows))
	slices.SortFunc(keys, func(a, b signature) int {
		return cmp.Or(
			cmp.Compare(len(rows[b].branches), len(rows[a].branches)),
			cmp.Compare(rows[b].count, rows[a].count),
			cmp.Compare(a.pkg, b.pkg),
			cmp.Compare(a.test, b.test),
			cmp.Compare(a.detail, b.detail),
		)
	})

	fmt.Fprintf(b, "## テストの失敗\n\n")
	fmt.Fprintf(b, "同じ失敗が複数のブランチで出ていればフレークを疑う。\n\n")
	fmt.Fprintf(b, "| パッケージ | テスト | 内容 | 件数 | ブランチ数 | 最後 |\n|---|---|---|---|---|---|\n")
	for i, s := range keys {
		if i == maxSignatureRows {
			fmt.Fprintf(b, "\nほか %d 行を省いた。\n", len(keys)-maxSignatureRows)
			break
		}
		rw := rows[s]
		fmt.Fprintf(b, "| %s | %s | %s | %d | %d | %s |\n", cell(s.pkg), cell(s.test), cell(s.detail), rw.count, len(rw.branches), rw.link())
	}
}

// cell はログや注記から来た文字列を表のセルに載せる。fork の PR も書ける文字列なので、
// コードスパンで囲んで @ の通知や画像やリンクとして解釈させない。
func cell(s string) string {
	if s == "" {
		return ""
	}
	return "`" + strings.NewReplacer("`", "'", "|", `\|`, "\r\n", " ", "\n", " ").Replace(s) + "`"
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
