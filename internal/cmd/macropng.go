package cmd

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"

	"github.com/kijimaD/ruins/internal/loader"
	"github.com/kijimaD/ruins/internal/overworld/macroplan"
	"github.com/urfave/cli/v3"
)

const (
	bandsFlag  = "bands"
	cellPxFlag = "cell-px"
	layerFlag  = "layer"
)

const (
	// maxMacroBands は1枚に描く計画の帯の数の上限
	maxMacroBands = 20
	// maxCellPx は1マスの画素の数の上限
	maxCellPx = 16
)

var (
	// errMacroRange は帯の数や1マスの画素の数が範囲の外のときに返す
	errMacroRange = errors.New("bands or cell-px out of range")
	// errMacroLayer は塗り分けの名前が知らないものだったときに返す
	errMacroLayer = errors.New("unknown layer")
)

// CmdMacroPNG は広域の表を、墜落現場の帯から北へ、生物群系の色か資源の濃さで描いた PNG を書き出すサブコマンド。
// 地形と気候と資源の段の自然さを人が目で確かめるための開発用の道具で、書き出した画像はリポジトリに入れない
var CmdMacroPNG = &cli.Command{
	Name:  "macropng",
	Usage: "render the wide-area plan from the crash site band northward as a png colored by biome or resource",
	Flags: []cli.Flag{
		&cli.StringFlag{Name: outFlag, Usage: outPNGUsage, Value: filepath.Join(os.TempDir(), "macro.png")},
		&cli.Uint64Flag{Name: seedFlag, Usage: "overworld run seed. random when omitted"},
		&cli.IntFlag{Name: bandsFlag, Usage: "plan bands to render north from the crash site band, 1 to 20", Value: 4},
		&cli.IntFlag{Name: cellPxFlag, Usage: "pixels per cell, 1 to 16", Value: 4},
		&cli.StringFlag{Name: layerFlag, Usage: fmt.Sprintf("what to color land by, one of %v", macroplan.Layers()), Value: string(macroplan.LayerBiome)},
	},
	Action: runMacroPNG,
}

func runMacroPNG(_ context.Context, cmd *cli.Command) error {
	seed := cmd.Uint64(seedFlag)
	if !cmd.IsSet(seedFlag) {
		seed = rand.Uint64()
	}
	bands, cellPx := cmd.Int(bandsFlag), cmd.Int(cellPxFlag)
	if bands < 1 || bands > maxMacroBands || cellPx < 1 || cellPx > maxCellPx {
		return fmt.Errorf("%w: bands must be 1 to %d, cell-px must be 1 to %d: bands=%d cell-px=%d", errMacroRange, maxMacroBands, maxCellPx, bands, cellPx)
	}
	layer := macroplan.Layer(cmd.String(layerFlag))
	if !slices.Contains(macroplan.Layers(), layer) {
		return fmt.Errorf("%w: layer must be one of %v: layer=%s", errMacroLayer, macroplan.Layers(), layer)
	}
	raws, err := loader.LoadRaws()
	if err != nil {
		return err
	}
	out := cmd.String(outFlag)
	if err := writePNG(out, macroplan.Render(raws, seed, bands, cellPx, layer)); err != nil {
		return err
	}
	_, err = fmt.Fprintf(cmd.Writer, "seed: %d\nout: %s\n", seed, out)
	return err
}
