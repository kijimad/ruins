package systems

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// WeatherFallSystem は今の天候で降る粒と、画面をかすませる幕を画面の座標で描く。
// プレイヤーが屋根の下に立つ時は描かない
type WeatherFallSystem struct {
	frame int // 描いたフレームの数。粒の位置はこれと粒の番号から導く
	verts []ebiten.Vertex
	inds  []uint16
}

// String はシステム名を返す
func (sys WeatherFallSystem) String() string {
	return "WeatherFallSystem"
}

const (
	// streakFrames は雨の筋の長さ。何フレーム分の進みを1本に伸ばすか
	streakFrames = 1.5
	// minFallScale と fallScaleRange は粒ごとの速さの倍率の幅。遠近の差に見せる
	minFallScale   = 0.6
	fallScaleRange = 0.8
)

var (
	flakeColor       = [4]float32{1, 1, 1, 0.9}
	flakeShadowColor = [4]float32{0.35, 0.42, 0.55, 0.45}
	streakColor      = [4]float32{0.75, 0.8, 0.9, 0.5}
)

// Draw は w.Renderer を満たす
func (sys *WeatherFallSystem) Draw(world w.World, screen *ebiten.Image) error {
	f := fallingAt(world)
	if !world.Resources.Config.DisableAnimation {
		sys.frame++
	}
	if f.Count == 0 {
		return nil
	}
	b := screen.Bounds()
	sw, sh := float64(b.Dx()), float64(b.Dy())

	verts := sys.verts[:0]
	inds := sys.inds[:0]
	if f.Veil > 0 {
		verts, inds = appendQuad(verts, inds, [4][2]float64{{0, 0}, {sw, 0}, {sw, sh}, {0, sh}}, [4]float32{1, 1, 1, float32(f.Veil)})
	}
	for i := range f.Count {
		x, y, k := fallPosition(i, sys.frame, f, sw, sh)
		switch f.Shape {
		case rawschema.Flake:
			// 速い粒ほど手前に見えるので大きく描く。明るい雪原でも見えるよう、右下に影を置く
			s := math.Round(2 + 2*(k-minFallScale)/fallScaleRange)
			verts, inds = appendQuad(verts, inds, [4][2]float64{{x + 1, y + 1}, {x + s + 1, y + 1}, {x + s + 1, y + s + 1}, {x + 1, y + s + 1}}, flakeShadowColor)
			verts, inds = appendQuad(verts, inds, [4][2]float64{{x, y}, {x + s, y}, {x + s, y + s}, {x, y + s}}, flakeColor)
		case rawschema.Streak:
			dx, dy := f.Drift*k*streakFrames, f.Speed*k*streakFrames
			// 進む向きに垂直な半画素ずつの幅を持たせる
			n := math.Hypot(dx, dy)
			px, py := -dy/n*0.5, dx/n*0.5
			verts, inds = appendQuad(verts, inds, [4][2]float64{{x - dx + px, y - dy + py}, {x - dx - px, y - dy - py}, {x - px, y - py}, {x + px, y + py}}, streakColor)
		}
	}
	screen.DrawTriangles(verts, inds, whitePixel(), nil)
	sys.verts = verts
	sys.inds = inds
	return nil
}

// fallingAt はプレイヤーの足元に今降る粒を返す。屋根に覆われていれば何も降らない
func fallingAt(world w.World) gc.WeatherFall {
	player, err := query.GetPlayerEntity(world)
	if err != nil || !world.Components.GridElement.Has(player) {
		return gc.WeatherFall{}
	}
	grid := world.Components.GridElement.Get(player)
	if shelter, _ := query.TileEnvironmentAt(world, grid.X, grid.Y); world.Resources.TileEnvDefs.Shelters[shelter].Covered {
		return gc.WeatherFall{}
	}
	return world.Resources.WeatherDefs.Kinds[query.GetWeather(world).Current].Fall
}

// fallPosition は i 番目の粒の frame での位置と速さの倍率を返す。初めの位置と倍率は番号のハッシュで決め、
// 進んだ分を画面の幅と高さで巻き戻す
func fallPosition(i, frame int, f gc.WeatherFall, sw, sh float64) (x, y, scale float64) {
	h := splitmix64(uint64(i))
	x0 := float64(h&0xffff) / 0x10000
	y0 := float64(h>>16&0xffff) / 0x10000
	scale = minFallScale + fallScaleRange*float64(h>>32&0xffff)/0x10000
	t := float64(frame)
	x = wrap(x0*sw+f.Drift*scale*t, sw)
	y = wrap(y0*sh+f.Speed*scale*t, sh)
	return x, y, scale
}

// wrap は v を 0 以上 size 未満へ巻き戻す
func wrap(v, size float64) float64 {
	v = math.Mod(v, size)
	if v < 0 {
		v += size
	}
	return v
}

// splitmix64 は番号を散らした64ビットの値にする
func splitmix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ x>>30) * 0xbf58476d1ce4e5b9
	x = (x ^ x>>27) * 0x94d049bb133111eb
	return x ^ x>>31
}

// appendQuad は4頂点の四角を単色で積む
func appendQuad(verts []ebiten.Vertex, inds []uint16, p [4][2]float64, c [4]float32) ([]ebiten.Vertex, []uint16) {
	b := uint16(len(verts))
	for _, q := range p {
		verts = append(verts, ebiten.Vertex{
			DstX: float32(q[0]), DstY: float32(q[1]),
			SrcX: 0.5, SrcY: 0.5,
			ColorR: c[0], ColorG: c[1], ColorB: c[2], ColorA: c[3],
		})
	}
	return verts, append(inds, b, b+1, b+2, b, b+2, b+3)
}
