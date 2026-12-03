package cmd

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"sort"

	"github.com/kijimaD/ruins/internal/colors"
	"github.com/kijimaD/ruins/internal/maptemplate"
	"github.com/urfave/cli/v3"
)

// layoutCellSize はレイアウトの PNG の1マスの辺の長さ
const layoutCellSize = 8

// errNoLayoutArg はレイアウトの名前が渡されないときに返す
var errNoLayoutArg = errors.New("layout name is required")

// CmdLayoutPNG はレイアウトのテンプレートを展開し、マスを色で塗った PNG を書き出すサブコマンド
var CmdLayoutPNG = &cli.Command{
	Name:      "layoutpng",
	Usage:     "render a layout template as a png",
	ArgsUsage: "<template name>",
	Flags: []cli.Flag{
		&cli.StringFlag{Name: outFlag, Usage: "output png path", Value: "layout.png"},
		&cli.Uint64Flag{Name: "seed", Usage: "seed to pick variants and placements", Value: 1},
	},
	Action: runLayoutPNG,
}

func runLayoutPNG(_ context.Context, cmd *cli.Command) error {
	if !cmd.Args().Present() {
		return errNoLayoutArg
	}
	loader := maptemplate.NewTemplateLoader()
	if err := loader.RegisterAllChunks([]string{"levels/chunks", "levels/facilities", "levels/layouts"}); err != nil {
		return err
	}
	if err := loader.RegisterAllPalettes([]string{"levels/palettes"}); err != nil {
		return err
	}
	_, _, cells, err := loader.LoadTemplateByName(cmd.Args().First(), cmd.Uint64("seed"))
	if err != nil {
		return err
	}
	if err := writePNG(cmd.String(outFlag), renderLayout(cells, layoutCellSize)); err != nil {
		return err
	}
	return writeLegend(cmd.Writer, cells)
}

var (
	propColor = color.NRGBA(colors.Gray2)
	npcColor  = color.NRGBA(colors.Red3)
	// terrainColors は地形を塗り分ける明るめの色。1枚の図に出る地形へ名前の順に割り当てる
	terrainColors = []color.RGBA{
		colors.Gray6, colors.Tan4, colors.Olive4, colors.Green4, colors.Teal3, colors.Blue5, colors.Indigo4,
		colors.Orange5, colors.Peach5, colors.Pink3, colors.Amber3, colors.Slate5, colors.Gray8, colors.Tan3,
		colors.Olive3, colors.Cyan3, colors.Blue4, colors.Violet3, colors.Purple3, colors.Orange4, colors.Yellow3,
	}
)

// renderLayout はマスを地形の色で塗る。設置物はマスの内側の四角、NPC はマスの中央の点で示す。
func renderLayout(cells [][]maptemplate.MapCell, size int) *image.NRGBA {
	width := 0
	for _, row := range cells {
		width = max(width, len(row))
	}
	img := image.NewNRGBA(image.Rect(0, 0, width*size, len(cells)*size))
	byTerrain := terrainColorsOf(cells)
	for y, row := range cells {
		for x, c := range row {
			r := image.Rect(x*size, y*size, (x+1)*size, (y+1)*size)
			draw.Draw(img, r, image.NewUniform(byTerrain[c.Terrain]), image.Point{}, draw.Src)
			if c.Prop != "" {
				draw.Draw(img, r.Inset(size/4), image.NewUniform(propColor), image.Point{}, draw.Src)
			}
			if c.NPC != "" {
				draw.Draw(img, r.Inset(size*3/8), image.NewUniform(npcColor), image.Point{}, draw.Src)
			}
		}
	}
	return img
}

// terrainNames は図に出る地形の名前を、名前の順に返す
func terrainNames(cells [][]maptemplate.MapCell) []string {
	seen := map[string]bool{}
	for _, row := range cells {
		for _, c := range row {
			seen[c.Terrain] = true
		}
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// terrainColorsOf は図に出る地形へ、名前の順に terrainColors の色を割り当てる。
// 地形が terrainColors の数までなら色は重ならない。超えた分は先頭から使い回す。
// 色は図に出る地形の組で決まるので、同じ地形でも図によって色が変わる。対応は図ごとの凡例で見る
func terrainColorsOf(cells [][]maptemplate.MapCell) map[string]color.NRGBA {
	names := terrainNames(cells)
	byTerrain := make(map[string]color.NRGBA, len(names))
	for i, n := range names {
		byTerrain[n] = color.NRGBA(terrainColors[i%len(terrainColors)])
	}
	return byTerrain
}

// writeLegend は地形の名前と色の対応を、名前の順に書く。
func writeLegend(w io.Writer, cells [][]maptemplate.MapCell) error {
	byTerrain := terrainColorsOf(cells)
	for _, n := range terrainNames(cells) {
		c := byTerrain[n]
		if _, err := fmt.Fprintf(w, "#%02x%02x%02x %s\n", c.R, c.G, c.B, n); err != nil {
			return err
		}
	}
	return nil
}
