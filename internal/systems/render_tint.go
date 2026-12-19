package systems

import (
	"image"
	"image/color"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/colors"
	gc "github.com/kijimaD/ruins/internal/components"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// dayOverbright* はタイルが受ける環境光が強いほどタイルの明るさを乗算の天井 1.0 超へ持ち上げる帯。
// テクスチャ本来の明るさを越えて晴天らしく明るく見せる。dayOverbrightLow 以下では持ち上げない。
// vision.go の lightFadeHigh と同じ環境光のスケールの値で、役割ごとに段階が分かれる。
// まず環境光 lightFadeHigh までに光源の寄与を消し、そこからさらに明るい dayOverbrightHigh に向けて日中の底上げが最大になる。
const (
	dayOverbrightMax  = 0.3
	dayOverbrightLow  = 0.6
	dayOverbrightHigh = 0.95
)

// tintFunc はタイルへ乗せる乗算色 tint と描画状態を返す。tint は明るさと光源色を合成済み。
// drawable はタイルを描くか、visible は今まさに見えているか。動体は visible のときだけ描く。
type tintFunc func(*gc.GridElement) (tint [3]float64, drawable, visible bool)

// normalizeLight は光源色を最大成分で正規化した乗算色にする。明るさは bright が持つので、
// ここでは色味だけを表す。無色や未設定は {1,1,1} を返す。
func normalizeLight(c color.RGBA) [3]float64 {
	m := max(c.R, max(c.G, c.B))
	if c.A == 0 || m == 0 {
		return [3]float64{1, 1, 1}
	}
	f := 1.0 / float64(m)
	return [3]float64{float64(c.R) * f, float64(c.G) * f, float64(c.B) * f}
}

// scaleCol は色に係数を掛ける
func scaleCol(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

var (
	whiteImg     *ebiten.Image
	whiteImgOnce sync.Once
)

// whitePixel は単色で塗るための白1pxを返す。アトラス配置に画素が左右されないよう unmanaged で作る。
// 機構は components.Texture を参照
func whitePixel() *ebiten.Image {
	whiteImgOnce.Do(func() {
		whiteImg = ebiten.NewImageWithOptions(image.Rect(0, 0, 1, 1), &ebiten.NewImageOptions{Unmanaged: true})
		whiteImg.Fill(colors.White)
	})
	return whiteImg
}

// rememberedBrightness は記憶のマスの明るさの上限。色を抜いた明るさにセピアを掛けて、この明るさまで持ち上げる
const rememberedBrightness = 0.6

// rememberedColor は記憶タイルを染めるセピアの色。暗いだけの見えているタイルと明るさが同じでも記憶だと分ける。
// 記憶の明るさは視界の側で 1-DarknessRemembered に抑えてあり、夜の暗さを変えないよう描く側で割り戻して持ち上げる
var rememberedColor = scaleCol(colors.Float3(colors.Orange5), rememberedBrightness/(1-float64(DarknessRemembered)))

// selfMinBrightness は自分の姿の明るさの下限。真っ暗でも自分の居場所を見失わない
const selfMinBrightness = 0.6

// withSelfMinBrightness は乗算色の最も明るい成分が自分の姿の下限に届かなければ、色味を保って下限まで持ち上げる
func withSelfMinBrightness(c [3]float64) [3]float64 {
	m := max(c[0], c[1], c[2])
	if m >= selfMinBrightness {
		return c
	}
	if m == 0 {
		return [3]float64{selfMinBrightness, selfMinBrightness, selfMinBrightness}
	}
	return scaleCol(c, selfMinBrightness/m)
}

// lightSample は解決済みの明るさと色。フィルタ列で乗算色まで変換する。
type lightSample struct {
	brightness float64    // 0..1 の明るさ。overbright で 1.0 を超えうる
	color      [3]float64 // 光源色の乗算色。無色なら {1,1,1}
}

// sampleOf はタイルの描画情報から明るさと色のサンプルを起こす。可視は Darkness を 1-d の
// 明るさへ、LightColor を色味へ反映する。記憶は visible=false、未探索は drawable=false。
func sampleOf(info TileRenderInfo) (s lightSample, drawable, visible bool) {
	switch v := info.(type) {
	case TileRenderVisible:
		return lightSample{1 - float64(v.Darkness), normalizeLight(v.LightColor)}, true, true
	case TileRenderRemembered:
		return lightSample{1 - float64(v.Darkness), [3]float64{1, 1, 1}}, true, false
	default:
		return lightSample{}, false, false
	}
}

// overbright は明るさを boost 倍に持ち上げる。
func (s lightSample) overbright(boost float64) lightSample {
	s.brightness *= boost
	return s
}

// tint はサンプルを乗算色にする。
func (s lightSample) tint() [3]float64 {
	return scaleCol(s.color, s.brightness)
}

// visTintFunc はタイルへ乗せる乗算色 tint を返す関数を作る。隠れタイルは drawable=false。
// タイルの受ける環境光が強いほど明るさを 1.0 超へ持ち上げ、乗算の天井を越えて晴天を明るく見せる。
// 屋根の下は日照を減らして受けるので持ち上がらない
func visTintFunc(world w.World) tintFunc {
	renderMap := computeTileRenderMap(world, query.GetVisionState(world).LightSourceCache)
	return func(g *gc.GridElement) ([3]float64, bool, bool) {
		info := renderMap[*g]
		s, drawable, visible := sampleOf(info)
		if v, ok := info.(TileRenderVisible); ok {
			s = s.overbright(1 + dayOverbrightMax*smoothstep(dayOverbrightLow, dayOverbrightHigh, v.Ambient))
		}
		return s.tint(), drawable, visible
	}
}
