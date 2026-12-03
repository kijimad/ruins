package systems

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// WeatherScreenSystem は今の天候で降る粒と、画面をかすませる幕と、稲光を画面の座標で描く。
// 地上の外と、プレイヤーが屋根の下に立つ時は描かない
type WeatherScreenSystem struct {
	frame int // 描いたフレームの数。粒の位置と稲光の時はこれから導く
	verts []ebiten.Vertex
	inds  []uint16
}

// String はシステム名を返す
func (sys WeatherScreenSystem) String() string {
	return "WeatherScreenSystem"
}

const (
	// fallPixel は粒を置く格子の画素。絵の1画素に合わせ、粒をこの格子に揃えて描く
	fallPixel = 2.0
	// fallStepFrames は粒を動かす間隔。毎フレーム動かさず、コマ送りに見せる
	fallStepFrames = 4
	// streakFrames は雨の筋の長さ。何フレーム分の進みを1本に伸ばすか
	streakFrames = 1.5
	// minFallScale と fallScaleRange は粒ごとの速さの倍率の幅。遠近の差に見せる
	minFallScale   = 0.6
	fallScaleRange = 0.8
	// nearFallScale より速い粒は手前に見えるので、2画素四方で描く
	nearFallScale = 1.1
	// flashFrames と flickerFrom と flickerTo は稲光の光り方。最初に強く光り、少し置いてもう1度弱く光る
	flashFrames = 3
	flickerFrom = 6
	flickerTo   = 9
)

var (
	flakeColor       = [4]float32{1, 1, 1, 0.9}
	flakeShadowColor = [4]float32{0.35, 0.42, 0.55, 0.45}
	streakColor      = [4]float32{0.7, 0.78, 0.9, 0.6}
)

// Draw は w.Renderer を満たす
func (sys *WeatherScreenSystem) Draw(world w.World, screen *ebiten.Image) error {
	fall, flash := weatherAt(world)
	veil := fall.Veil
	// golden では稲光を光らせない。光る時が raw の間隔で動き、絵が変わるため
	if !world.Resources.Config.DisableAnimation {
		sys.frame++
		veil = min(1, veil+flashAmount(flash, sys.frame))
	}
	if fall.Count == 0 && veil == 0 {
		return nil
	}
	b := screen.Bounds()
	sw, sh := float64(b.Dx()), float64(b.Dy())

	verts := sys.verts[:0]
	inds := sys.inds[:0]
	// uint16 の頂点の番号の上限を跨ぐ前に描いて空ける
	add := func(x, y, ww, hh float64, c [4]float32) {
		if len(verts)+4 > maxVertsPerBatch {
			screen.DrawTriangles(verts, inds, whitePixel(), nil)
			verts, inds = verts[:0], inds[:0]
		}
		verts, inds = appendQuad(verts, inds, x, y, ww, hh, c)
	}
	if veil > 0 {
		add(0, 0, sw, sh, [4]float32{1, 1, 1, float32(veil)})
	}
	step := sys.frame - sys.frame%fallStepFrames
	for i := range fall.Count {
		x, y, k := fallPosition(i, step, fall, sw, sh)
		switch fall.Shape {
		case rawschema.Flake:
			s := fallPixel
			if k > nearFallScale {
				s *= 2
			}
			x, y = snapPixel(x), snapPixel(y)
			// 明るい雪原でも見えるよう、右下に影を置く
			add(x+fallPixel, y+fallPixel, s, s, flakeShadowColor)
			add(x, y, s, s, flakeColor)
		case rawschema.Streak:
			// 斜めの筋も格子の上の階段にして、絵の画素と揃える
			dx, dy := fall.Drift*k*streakFrames, fall.Speed*k*streakFrames
			n := max(2, int(math.Hypot(dx, dy)/fallPixel))
			for j := range n {
				r := float64(j) / float64(n)
				add(snapPixel(x-dx*r), snapPixel(y-dy*r), fallPixel, fallPixel, streakColor)
			}
		}
	}
	screen.DrawTriangles(verts, inds, whitePixel(), nil)
	sys.verts = verts
	sys.inds = inds
	return nil
}

// weatherAt はプレイヤーの足元に今降る粒と稲光を返す。地上の外か、屋根に覆われていれば何も描かない。
// 地上の外で描かないのは、視界の計算が地上の外で天候を効かせないことに揃えるため
func weatherAt(world w.World) (gc.WeatherFall, gc.WeatherFlash) {
	if !query.IsOnOverworld(world) {
		return gc.WeatherFall{}, gc.WeatherFlash{}
	}
	player, err := query.GetPlayerEntity(world)
	if err != nil || !world.Components.GridElement.Has(player) {
		return gc.WeatherFall{}, gc.WeatherFlash{}
	}
	grid := world.Components.GridElement.Get(player)
	if shelter, _ := query.TileEnvironmentAt(world, grid.X, grid.Y); world.Resources.TileEnvDefs.Shelters[shelter].Covered {
		return gc.WeatherFall{}, gc.WeatherFlash{}
	}
	def := world.Resources.WeatherDefs.Kinds[query.GetWeather(world).Current]
	return def.Fall, def.Flash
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

// flashAmount は frame で稲光が画面を白くする濃さを返す。Interval のフレームごとの区切りに1度、
// 区切りの番号のハッシュで決めた時に光る
func flashAmount(f gc.WeatherFlash, frame int) float64 {
	if f.Interval <= flickerTo {
		return 0
	}
	window := frame / f.Interval
	start := window*f.Interval + int(splitmix64(uint64(window))%uint64(f.Interval-flickerTo))
	switch d := frame - start; {
	case d >= 0 && d < flashFrames:
		return f.Strength
	case d >= flickerFrom && d < flickerTo:
		return f.Strength / 2
	}
	return 0
}

// snapPixel は v を粒の格子へ切り下げる
func snapPixel(v float64) float64 {
	return math.Floor(v/fallPixel) * fallPixel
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

// appendQuad は左上 x, y から幅 ww と高さ hh の四角を単色で積む
func appendQuad(verts []ebiten.Vertex, inds []uint16, x, y, ww, hh float64, c [4]float32) ([]ebiten.Vertex, []uint16) {
	b := uint16(len(verts))
	for _, q := range [4][2]float64{{x, y}, {x + ww, y}, {x + ww, y + hh}, {x, y + hh}} {
		verts = append(verts, ebiten.Vertex{
			DstX: float32(q[0]), DstY: float32(q[1]),
			SrcX: 0.5, SrcY: 0.5,
			ColorR: c[0], ColorG: c[1], ColorB: c[2], ColorA: c[3],
		})
	}
	return verts, append(inds, b, b+1, b+2, b, b+2, b+3)
}
