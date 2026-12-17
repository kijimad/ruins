package cmd

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/urfave/cli/v3"
)

func TestRunFlakeReport_引数が1個でなければ使い方を返す(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
	}{
		{"0個", nil},
		{"2個", []string{"a", "b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			app := &cli.Command{
				Name:   "flakereport",
				Flags:  []cli.Flag{&cli.IntFlag{Name: "days", Value: 14}},
				Action: runFlakeReport,
			}
			err := app.Run(context.Background(), append([]string{"flakereport"}, tt.args...))
			require.ErrorIs(t, err, errFlakeReportUsage)
		})
	}
}

func TestRunFlakeReport_日数とディレクトリを渡して本文を書く(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "jobs.jsonl"), nil, 0o600))

	var buf bytes.Buffer
	app := &cli.Command{
		Name:   "flakereport",
		Flags:  []cli.Flag{&cli.IntFlag{Name: "days", Value: 14}},
		Action: runFlakeReport,
		Writer: &buf,
	}
	require.NoError(t, app.Run(context.Background(), []string{"flakereport", "--days", "4", dir}))

	lines := strings.Split(buf.String(), "\n")
	assert.Equal(t, "| ジョブ | 直近 2 日 | その前の 2 日 |", lines[6])
}
