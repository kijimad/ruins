package cmd

import (
	"context"
	"errors"
	"time"

	"github.com/kijimaD/ruins/internal/flakereport"
	"github.com/urfave/cli/v3"
)

// CmdFlakeReport は CI の取得結果のディレクトリを集計し、Markdown を標準出力に書くサブコマンド。
var CmdFlakeReport = &cli.Command{
	Name:      "flakereport",
	Usage:     "summarize CI job failures fetched by scripts/flake_report.sh as Markdown",
	ArgsUsage: "<dir>",
	Flags: []cli.Flag{
		&cli.IntFlag{Name: "days", Value: 14, Usage: "days to summarize, split into two halves"},
	},
	Action: runFlakeReport,
}

// errFlakeReportUsage は集計するディレクトリが渡されないときに返す
var errFlakeReportUsage = errors.New("usage: flakereport [--days N] <dir>")

func runFlakeReport(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 1 {
		return errFlakeReportUsage
	}
	return flakereport.Write(cmd.Writer, cmd.Args().First(), time.Now(), cmd.Int("days"))
}
