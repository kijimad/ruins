package colors

import (
	"image/color"
	"math"
)

// rgb は 0xRRGGBB から不透明な色を作る
func rgb(v uint64) color.RGBA {
	return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}
}

// LerpColor は2色を t で線形補間する。t は 0 で a、1 で b になり、不透明さも補間する。
// ゲージの塗りや気温表示の色を比率で連続に変えるのに使う。
// t は 0 から 1 に収め、NaN は 0 とみなす。外れた t で uint8 が折り返し、別の色になるのを防ぐ
func LerpColor(a, b color.RGBA, t float64) color.RGBA {
	if math.IsNaN(t) {
		t = 0
	}
	t = min(max(t, 0), 1)
	lerp := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t) }
	return color.RGBA{lerp(a.R, b.R), lerp(a.G, b.G), lerp(a.B, b.B), lerp(a.A, b.A)}
}

// パレットはゲームで使う色の全て。ほかの色は、ここの色に不透明さを変えるか、2色の間を補間して作る。
// 色相ごとに数字で明るさの段を付け、数字が小さいほど暗い。
// raw は名前の小文字で色を引くので、色を足したら paletteNames にも足す
var (
	Black = rgb(0x000000)
	Gray1 = rgb(0x141418)
	Gray2 = rgb(0x222226)
	Gray3 = rgb(0x3c3c42)
	Gray4 = rgb(0x646468)
	Gray5 = rgb(0x828286)
	Gray6 = rgb(0xaaaaac)
	Gray7 = rgb(0xc8c8ca)
	Gray8 = rgb(0xe1e1e1)
	Gray9 = rgb(0xf5f5f5)
	White = rgb(0xffffff)

	Slate1 = rgb(0x0e121e)
	Slate2 = rgb(0x282e3c)
	Slate3 = rgb(0x42586e)
	Slate4 = rgb(0x646c82)
	Slate5 = rgb(0xb4b8c8)

	Red1 = rgb(0x5a1214)
	Red2 = rgb(0xaa2832)
	Red3 = rgb(0xeb322d)
	Red4 = rgb(0xff5f5f)

	Orange2 = rgb(0xaf6e3c)
	Orange3 = rgb(0xff7d37)
	Orange4 = rgb(0xffaa5a)
	Orange5 = rgb(0xffcd91)

	Amber2 = rgb(0xcda02d)
	Amber3 = rgb(0xffc832)

	Yellow3 = rgb(0xfff03c)
	Yellow5 = rgb(0xfffae1)

	Olive2 = rgb(0x6e8c46)
	Olive3 = rgb(0x96a555)
	Olive4 = rgb(0xc8c869)

	Green1 = rgb(0x2e3b2e)
	Green2 = rgb(0x288250)
	Green3 = rgb(0x50e655)
	Green4 = rgb(0x82cd78)

	Teal3 = rgb(0x5ac8d7)
	Cyan3 = rgb(0x46ebf5)

	Blue2 = rgb(0x285ae6)
	Blue3 = rgb(0x468cdc)
	Blue4 = rgb(0x5fb4f5)
	Blue5 = rgb(0x96c3ff)

	Indigo3 = rgb(0x6e78c8)
	Indigo4 = rgb(0x919bdc)

	Violet3  = rgb(0x9673dc)
	Purple2  = rgb(0x78288c)
	Purple3  = rgb(0xbe6eff)
	Magenta3 = rgb(0xf046dc)

	Pink2  = rgb(0xd24678)
	Pink3  = rgb(0xeb699b)
	Peach5 = rgb(0xffcdb9)

	Brown1 = rgb(0x14120f)
	Brown2 = rgb(0x6e645a)
	Tan3   = rgb(0xa0916e)
	Tan4   = rgb(0xcdc1a5)
)

// paletteNames はパレットの色を raw で引く名前へ対応させる
var paletteNames = map[string]color.RGBA{
	"black": Black, "gray1": Gray1, "gray2": Gray2, "gray3": Gray3, "gray4": Gray4, "gray5": Gray5,
	"gray6": Gray6, "gray7": Gray7, "gray8": Gray8, "gray9": Gray9, "white": White,
	"slate1": Slate1, "slate2": Slate2, "slate3": Slate3, "slate4": Slate4, "slate5": Slate5,
	"red1": Red1, "red2": Red2, "red3": Red3, "red4": Red4,
	"orange2": Orange2, "orange3": Orange3, "orange4": Orange4, "orange5": Orange5,
	"amber2": Amber2, "amber3": Amber3,
	"yellow3": Yellow3, "yellow5": Yellow5,
	"olive2": Olive2, "olive3": Olive3, "olive4": Olive4,
	"green1": Green1, "green2": Green2, "green3": Green3, "green4": Green4,
	"teal3": Teal3, "cyan3": Cyan3,
	"blue2": Blue2, "blue3": Blue3, "blue4": Blue4, "blue5": Blue5,
	"indigo3": Indigo3, "indigo4": Indigo4,
	"violet3": Violet3, "purple2": Purple2, "purple3": Purple3, "magenta3": Magenta3,
	"pink2": Pink2, "pink3": Pink3, "peach5": Peach5,
	"brown1": Brown1, "brown2": Brown2, "tan3": Tan3, "tan4": Tan4,
}

// MustPaletteColor は名前のパレットの色を返す。無い名前は panic する。raw の色は CUE の列挙で縛り、
// 列挙とパレットの名前がそろうことはテストで確かめるので、無い名前は作りの誤りになる
func MustPaletteColor(name string) color.RGBA {
	c, ok := paletteNames[name]
	if !ok {
		panic("palette color not found: " + name)
	}
	return c
}

// PaletteNames はパレットの色の名前を全て返す。順は決まっていない
func PaletteNames() []string {
	names := make([]string, 0, len(paletteNames))
	for n := range paletteNames {
		names = append(names, n)
	}
	return names
}

// WithAlpha は c の不透明さを a にした色を返す。赤・緑・青は変えない。
// color.RGBA は乗算済みの型だが、ここでは乗算しない。直書きしていた頃の色と同じ見え方を保つため。
// 半透明の白はそのため白を足し込む見え方になる。乗算した色が要るなら別の関数を足す
func WithAlpha(c color.RGBA, a uint8) color.RGBA {
	c.A = a
	return c
}

// Float3 は c の赤・緑・青を 0..1 で返す。頂点の色や光の色に掛けるのに使う
func Float3(c color.RGBA) [3]float64 {
	return [3]float64{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255}
}
