package macroplan

import (
	"image"
	"image/color"
	"image/draw"

	"github.com/kijimaD/ruins/internal/colors"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
)

var (
	macroSeaColor     = colors.Blue3
	macroCrashColor   = colors.Red2
	macroResourceLow  = colors.Gray1
	macroResourceHigh = colors.White
)

// Layer は広域の表の陸のマスを何で塗るか
type Layer string

const (
	// LayerBiome は生物群系の行の色で塗る
	LayerBiome Layer = "biome"
	// LayerResource は資源の濃さを、薄い所ほど暗く、濃い所ほど明るく塗る
	LayerResource Layer = "resource"
	// LayerRegion はリージョンの行の色で塗る
	LayerRegion Layer = "region"
)

// Layers は塗り分けの一覧を返す
func Layers() []Layer {
	return []Layer{LayerBiome, LayerResource, LayerRegion}
}

// Render は広域の表を、墜落現場のある帯0から北へ bands 帯、1マスを cellPx 画素四方で描いた画像にする。bands と cellPx は1以上で、
// layer は Layers のどれか。陸は layer で選んだ値で、海は青で、墜落現場は赤で塗る。北の帯ほど上に描く。
// 生成の段が地形に合っているかを人が目で確かめるのに使う
func Render(raws rawschema.Raws, runSeed uint64, bands, cellPx int, layer Layer) *image.RGBA {
	crash := CrashSite(runSeed)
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
				paint(consts.Chunk(x), bandTop+consts.Chunk(r), cellColor(cell, layer))
			}
		}
	}
	paint(crash.X, crash.Y, macroCrashColor)
	return img
}

// cellColor は layer で塗るマスの色を返す
func cellColor(cell macroCell, layer Layer) color.Color {
	switch {
	case cell.biome == nil:
		return macroSeaColor
	case layer == LayerResource:
		return colors.LerpColor(macroResourceLow, macroResourceHigh, cell.resource())
	case layer == LayerRegion:
		return colors.MustPaletteColor(string(cell.region.Color))
	default:
		return colors.MustPaletteColor(string(cell.biome.Color))
	}
}
