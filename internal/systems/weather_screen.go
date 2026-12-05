package systems

import (
	"image/color"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/colors"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// WeatherScreenSystem は今の天候で降る粒と、画面をかすませる幕と、稲光を画面の座標で描く。
// 地上の外と、プレイヤーが屋根の下に立つ時は描かない。粒の位置と稲光の時は Update の回数から導く
type WeatherScreenSystem struct {
	quads []weatherQuad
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
	// fallStepFrames は粒を動かす間隔。Update の回数で数え、毎回は動かさずコマ送りに見せる
	fallStepFrames = 4
	// streakFrames は雨の筋の長さ。何フレーム分の進みを1本に伸ばすか
	streakFrames = 1.5
	// minFallScale と fallScaleRange は粒ごとの速さの倍率の幅。遠近の差に見せる
	minFallScale   = 0.6
	fallScaleRange = 0.8
	// minFallLight は粒と幕の明るさの下限。夜に暗くしすぎると雪が灰色になり、灰に見える
	minFallLight = 0.6
	// nearFallScale より速い粒は手前に見えるので、2画素四方で描く
	nearFallScale = 1.1
	// flashFrames と flickerFrom と flickerTo は稲光の光り方。最初に強く光り、少し置いてもう1度弱く光る
	flashFrames = 3
	flickerFrom = 6
	flickerTo   = 9
	// fallSlopePerWindSpeed は風速 1 m/s ごとに増える、粒の進む向きの傾き。横の動きを落ちる速さで割った値。
	// 落ちる速さは見た目のために天候ごとに決めた値なので、横の動きでなく傾きを風速に比例させ、雨でも雪でも同じ風なら同じ角度に見せる
	fallSlopePerWindSpeed = 0.04
)

var (
	// veilColor は吹雪の幕の色
	veilColor = colors.White
	// boltColor は稲光の色
	boltColor = colors.White
	// flakeColor と flakeShadowColor は雪の粒とその右下の縁。縁は灰色にすると灰に見えるので冷たい青にする
	flakeColor       = vertexColor(colors.White, 0.9)
	flakeShadowColor = vertexColor(colors.Blue5, 0.45)
	// streakColor と streakShadowColor は雨の筋とその右の縁。筋は色味で灰色の地面と分け、暗い縁で白い雪原でも形を出す
	streakColor       = vertexColor(colors.Blue5, 0.75)
	streakShadowColor = vertexColor(colors.Slate2, 0.35)
)

// vertexColor は c を不透明さ a の頂点の色にする
func vertexColor(c color.RGBA, a float32) [4]float32 {
	f := colors.Float3(c)
	return [4]float32{float32(f[0]), float32(f[1]), float32(f[2]), a}
}

// Draw は w.Renderer を満たす
func (sys *WeatherScreenSystem) Draw(world w.World, screen *ebiten.Image) error {
	fall, flash := weatherAt(world)
	// Draw は表示のフレームごとに呼ばれるので、描いた回数でなく Update の回数で進める。速さが画面のリフレッシュレートで変わらない
	bolt, step := boltAndStep(!world.Resources.Config.DisableAnimation, int(ebiten.Tick()), flash)
	if fall.Count == 0 && fall.Veil == 0 && bolt == 0 {
		return nil
	}
	b := screen.Bounds()
	sys.quads = appendWeatherQuads(sys.quads[:0], fall, bolt, step, weatherLight(world), float64(b.Dx()), float64(b.Dy()))

	verts := sys.verts[:0]
	inds := sys.inds[:0]
	for _, q := range sys.quads {
		// uint16 の頂点の番号の上限を跨ぐ前に描いて空ける
		if len(verts)+4 > maxVertsPerBatch {
			screen.DrawTriangles(verts, inds, whitePixel(), nil)
			verts, inds = verts[:0], inds[:0]
		}
		verts, inds = appendQuad(verts, inds, q)
	}
	if len(inds) > 0 {
		screen.DrawTriangles(verts, inds, whitePixel(), nil)
	}
	sys.verts = verts
	sys.inds = inds
	return nil
}

// boltAndStep は tick での稲光の濃さと、粒を動かすフレームを返す。動かさない時は粒を止め、稲光も光らせない。
// 光らせると、golden の絵が raw の間隔しだいで変わるため
func boltAndStep(animate bool, tick int, flash gc.WeatherFlash) (bolt float64, step int) {
	if !animate {
		return 0, 0
	}
	return flashAmount(flash, tick), tick - tick%fallStepFrames
}

// screenFall は画面に降る粒の形と、風で横へ流れる速さ
type screenFall struct {
	gc.WeatherFall
	Drift float64 // Update 1回に横へ進む画素。正で右
}

// weatherQuad は画面に塗る単色の四角
type weatherQuad struct {
	x, y, w, h float64
	c          [4]float32
}

// appendWeatherQuads は幕と稲光と粒の四角を out に積む。幕と稲光は画面全体を覆い、粒はその上に重ねる。
// 幕と粒の色には light を掛ける。稲光は自ら光るので掛けない
func appendWeatherQuads(out []weatherQuad, fall screenFall, bolt float64, step int, light [3]float64, sw, sh float64) []weatherQuad {
	if fall.Veil > 0 {
		out = append(out, weatherQuad{0, 0, sw, sh, lit(vertexColor(veilColor, float32(fall.Veil)), light)})
	}
	if bolt > 0 {
		out = append(out, weatherQuad{0, 0, sw, sh, vertexColor(boltColor, float32(bolt))})
	}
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
			out = append(out,
				weatherQuad{x + fallPixel, y + fallPixel, s, s, lit(flakeShadowColor, light)},
				weatherQuad{x, y, s, s, lit(flakeColor, light)})
		case rawschema.Streak:
			// 斜めの筋も格子の上の階段にして、絵の画素と揃える
			dx, dy := fall.Drift*k*streakFrames, fall.Speed*k*streakFrames
			n := max(2, int(math.Hypot(dx, dy)/fallPixel))
			var buf [32][2]float64
			cells := buf[:0]
			for j := range n {
				r := float64(j) / float64(n)
				c := [2]float64{snapPixel(x - dx*r), snapPixel(y - dy*r)}
				if len(cells) > 0 && cells[len(cells)-1] == c {
					continue
				}
				cells = append(cells, c)
			}
			// 縁は全て先に積んで筋の下に敷く。斜めの筋は同じ行に2マス並ぶことがあり、筋のマスに当たる縁は積まない
			for _, c := range cells {
				if slices.Contains(cells, [2]float64{c[0] + fallPixel, c[1]}) {
					continue
				}
				out = append(out, weatherQuad{c[0] + fallPixel, c[1], fallPixel, fallPixel, lit(streakShadowColor, light)})
			}
			for _, c := range cells {
				out = append(out, weatherQuad{c[0], c[1], fallPixel, fallPixel, lit(streakColor, light)})
			}
		}
	}
	return out
}

// lit は色 c の赤・緑・青に light を掛ける。不透明さは変えない
func lit(c [4]float32, light [3]float64) [4]float32 {
	return [4]float32{c[0] * float32(light[0]), c[1] * float32(light[1]), c[2] * float32(light[2]), c[3]}
}

// weatherLight は粒と幕に掛ける明るさを返す。霧と同じく地上の日照と環境光の色を掛け、夜は暗くする。
// 真夜中でも降っていることが分かるよう、minFallLight より暗くしない
func weatherLight(world w.World) [3]float64 {
	defs := world.Resources.CalendarDefs
	gt := query.GetGameTime(world)
	c := scaleCol(overworldAmbientColor(defs, gt), overworldDaylight(defs, gt))
	for i := range c {
		c[i] = max(c[i], minFallLight)
	}
	return c
}

// weatherAt はプレイヤーの足元に今降る粒と稲光を返す。粒の横の動きは天候の風速から求める。地上の外か、屋根に覆われていれば何も描かない。
// 地上の外で描かないのは、視界の計算が地上の外で天候を効かせないことに揃えるため
func weatherAt(world w.World) (screenFall, gc.WeatherFlash) {
	if !query.IsOnOverworld(world) {
		return screenFall{}, gc.WeatherFlash{}
	}
	// 何も降らず光らない天候では、全タイルを走査する屋根の判定まで進まない
	def := world.Resources.WeatherDefs.Kinds[query.GetWeather(world).Current]
	if def.Fall.Count == 0 && def.Fall.Veil == 0 && def.Flash.Interval == 0 {
		return screenFall{}, gc.WeatherFlash{}
	}
	player, err := query.GetPlayerEntity(world)
	if err != nil || !world.Components.GridElement.Has(player) {
		return screenFall{}, gc.WeatherFlash{}
	}
	grid := world.Components.GridElement.Get(player)
	if env := query.TileEnvironmentAt(world, grid.X, grid.Y); world.Resources.TileEnvDefs.Covered(env.Shelter) {
		return screenFall{}, gc.WeatherFlash{}
	}
	return screenFall{WeatherFall: def.Fall, Drift: def.Fall.Speed * def.WindSpeed * fallSlopePerWindSpeed}, def.Flash
}

// fallPosition は i 番目の粒の frame での位置と速さの倍率を返す。初めの位置と倍率は番号のハッシュで決め、
// 進んだ分を画面の幅と高さで巻き戻す
func fallPosition(i, frame int, f screenFall, sw, sh float64) (x, y, scale float64) {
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
	// 0 にごく近い負の数へ size を足すと、丸めで size ちょうどになる
	if v >= size {
		return 0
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

// appendQuad は四角を三角形2枚の頂点として積む
func appendQuad(verts []ebiten.Vertex, inds []uint16, q weatherQuad) ([]ebiten.Vertex, []uint16) {
	b := uint16(len(verts))
	for _, p := range [4][2]float64{{q.x, q.y}, {q.x + q.w, q.y}, {q.x + q.w, q.y + q.h}, {q.x, q.y + q.h}} {
		verts = append(verts, ebiten.Vertex{
			DstX: float32(p[0]), DstY: float32(p[1]),
			SrcX: 0.5, SrcY: 0.5,
			ColorR: q.c[0], ColorG: q.c[1], ColorB: q.c[2], ColorA: q.c[3],
		})
	}
	return verts, append(inds, b, b+1, b+2, b, b+2, b+3)
}
