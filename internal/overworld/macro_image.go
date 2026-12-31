package overworld

import (
	"image"
	"image/color"
	"image/draw"

	"github.com/kijimaD/ruins/internal/colors"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
)

var (
	macroSeaColor   = colors.Blue3
	macroCrashColor = colors.Red2
)

// RenderMacro は広域の表を、墜落現場のある帯0から北へ bands 帯、1マスを cellPx 画素四方で描いた画像にする。bands と cellPx は1以上。
// 陸は生物群系の行の色で、海は青で、墜落現場は赤で塗る。北の帯ほど上に描く。生成の段が地形に合っているかを人が目で確かめるのに使う
func RenderMacro(raws rawschema.Raws, runSeed uint64, bands, cellPx int) *image.RGBA {
	crash := macroCrashSite(runSeed)
	rows := consts.Chunk(bands) * macroBandRows
	img := image.NewRGBA(image.Rect(0, 0, int(macroCols)*cellPx, int(rows)*cellPx))
	top := macroBandTop(bands - 1)
	paint := func(x, y consts.Chunk, c color.Color) {
		px, py := int(x)*cellPx, int(y-top)*cellPx
		draw.Draw(img, image.Rect(px, py, px+cellPx, py+cellPx), image.NewUniform(c), image.Point{}, draw.Src)
	}
	for k := range bands {
		band := planMacroBand(raws, runSeed, k, crash.Y)
		bandTop := macroBandTop(k)
		for r, row := range band.cells {
			for x, cell := range row {
				var c color.Color = macroSeaColor
				if cell.biome != nil {
					c = colors.MustPaletteColor(string(cell.biome.Color))
				}
				paint(consts.Chunk(x), bandTop+consts.Chunk(r), c)
			}
		}
	}
	paint(crash.X, crash.Y, macroCrashColor)
	return img
}
