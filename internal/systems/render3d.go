package systems

import (
	"fmt"
	"image"
	"image/color"
	"sort"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/assets"
	"github.com/kijimaD/ruins/internal/colors"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/render3d"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// Render3DSystem は壁と床をローポリの3Dで描くレンダラである。
// 既存の RenderSpriteSystem と同じ ECS ワールドを読み、床タイルを水平クアッド、
// 壁タイルを箱、それ以外のエンティティをビルボードとして透視投影する。
// テクスチャは既存スプライトシートをそのまま流用する。Ebiten は深度バッファを持たないため、
// 各クアッドをカメラ空間の奥行きで並べ替える画家アルゴリズムで隠面を解く。
type Render3DSystem struct {
	// UseFOV は視界データに従い、隠れたタイルを描かず記憶タイルを減光する。
	// 本番のダンジョンでは true、部屋全体を見せたいデモでは false にする。
	// TODO: この切り替えは system でなく設定で保持する。設計は docs/design/260822112145.md
	UseFOV bool

	// 毎フレーム作り直さず使い回す描画バッファ。容量がフレーム間で保たれるので確保・コピー・GC を
	// 起こさない。Draw は単一ゴルーチンなので共有して安全。
	quads []r3quad
	verts []ebiten.Vertex
	inds  []uint16
}

// String は w.Renderer を満たす。
func (sys *Render3DSystem) String() string { return "Render3DSystem" }

// --- クアッド ---

type r3quad struct {
	p     [4]render3d.Vec
	uv    [4][2]float64
	atlas *ebiten.Image
	col   [3]float64 // 頂点色の乗算。テクスチャ面は灰色の減光、フラット面は平均色
	alpha [4]float64 // 頂点ごとのアルファ。既定は不透明の1。霜など半透明の重ねだけ1未満にする
	key   float64
	// depth は画家ソートの副キー。quad は元エンティティを持たないので、立て板を作るときにSpriteRender.Depth をここへ焼き込む
	depth int
	// remembered は記憶のマスから積んだか。色を抜いてセピアで染める
	remembered bool
	// silhouette は霧の中でも輪郭を残すか。見えているときだけ描く立つ物に付け、見えている敵が霧に消えないようにする
	silhouette bool
}

// keepsSilhouette は見えているときだけ描く立つ物の形か。形を省いた空の値はカメラを向く立て板。
func keepsSilhouette(shape rawschema.SpriteShape) bool {
	switch shape {
	case "", rawschema.Facing:
		return true
	case rawschema.Flat, rawschema.Inset, rawschema.Linked:
		return false
	}
	return false
}

// markRemembered は積んだクアッドを記憶のマスのものにする。
func markRemembered(quads []r3quad) {
	for i := range quads {
		quads[i].remembered = true
	}
}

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

// spriteRect は SpriteRender からアトラス画像と切り出し矩形を解決する。見つからなければ ok=false。
func (sys *Render3DSystem) spriteRect(world w.World, sr *gc.SpriteRender) (atlas *ebiten.Image, x, y, ww, hh float64, ok bool) {
	tex, rect, ok := world.Resources.Sprites.Rect(sr)
	if !ok {
		return nil, 0, 0, 0, 0, false
	}
	return tex.Image, float64(rect.Min.X), float64(rect.Min.Y), float64(rect.Dx()), float64(rect.Dy()), true
}

// scaleCol は色に係数を掛ける。面ごとのシェードを乗算色へ乗せるのに使う。
func scaleCol(c [3]float64, s float64) [3]float64 {
	return [3]float64{c[0] * s, c[1] * s, c[2] * s}
}

// opaque は4頂点とも不透明のアルファ
var opaque = [4]float64{1, 1, 1, 1}

func (sys *Render3DSystem) addQuad(out *[]r3quad, p0, p1, p2, p3 render3d.Vec, atlas *ebiten.Image, x, y, ww, hh float64, col [3]float64) {
	*out = append(*out, r3quad{
		p:     [4]render3d.Vec{p0, p1, p2, p3},
		uv:    [4][2]float64{{x, y}, {x + ww, y}, {x + ww, y + hh}, {x, y + hh}},
		atlas: atlas,
		col:   col,
		alpha: opaque,
	})
}

// addFlatQuad は面をスプライトの平均色でフラットに塗る。壁の側面に使う。真上視点用テクスチャを
// 垂直面へ引き伸ばす違和感を避け、新規アートなしでローポリらしい平板シェードにする。
func (sys *Render3DSystem) addFlatQuad(out *[]r3quad, p0, p1, p2, p3 render3d.Vec, atlas *ebiten.Image, x, y, ww, hh float64, col [3]float64) {
	c := avgSpriteColor(atlas, x, y, ww, hh)
	*out = append(*out, r3quad{
		p:     [4]render3d.Vec{p0, p1, p2, p3},
		uv:    [4][2]float64{{0, 0}, {0, 0}, {0, 0}, {0, 0}},
		atlas: whitePixel(),
		col:   [3]float64{c[0] * col[0], c[1] * col[1], c[2] * col[2]},
		alpha: opaque,
	})
}

type flatColorKey struct {
	atlas      *ebiten.Image
	x, y, w, h int
}

var (
	r3whiteImg  *ebiten.Image
	r3whiteOnce sync.Once
	r3flatColor sync.Map // flatColorKey -> [3]float64
)

// whitePixel はフラット塗り用の白1pxを返す。頂点色をそのまま出すために使う。
// アトラス配置に画素が左右されないよう unmanaged で作る。機構は components.Texture を参照
func whitePixel() *ebiten.Image {
	r3whiteOnce.Do(func() {
		r3whiteImg = ebiten.NewImageWithOptions(image.Rect(0, 0, 1, 1), &ebiten.NewImageOptions{Unmanaged: true})
		r3whiteImg.Fill(colors.White)
	})
	return r3whiteImg
}

// avgSpriteColor はアトラス上の矩形の平均色を 0..1 で返す。透明画素は除く。結果はキャッシュする。
func avgSpriteColor(atlas *ebiten.Image, x, y, w, h float64) [3]float64 {
	key := flatColorKey{atlas, int(x), int(y), int(w), int(h)}
	if v, ok := r3flatColor.Load(key); ok {
		if c, ok2 := v.([3]float64); ok2 {
			return c
		}
	}
	var sr, sg, sb, n float64
	for py := int(y); py < int(y+h); py++ {
		for px := int(x); px < int(x+w); px++ {
			cr, cg, cb, ca := atlas.At(px, py).RGBA()
			if ca == 0 {
				continue
			}
			sr += float64(cr >> 8)
			sg += float64(cg >> 8)
			sb += float64(cb >> 8)
			n++
		}
	}
	res := [3]float64{0.5, 0.5, 0.5}
	if n > 0 {
		res = [3]float64{sr / n / 255, sg / n / 255, sb / n / 255}
	}
	r3flatColor.Store(key, res)
	return res
}

// Draw は w.Renderer を満たす。3Dシーンを screen へ描く。
func (sys *Render3DSystem) Draw(world w.World, screen *ebiten.Image) error {
	quads, projector, fog, err := sys.buildScene(world)
	if err != nil {
		return err
	}
	return sys.emit(screen, quads, projector, fog)
}

// buildScene は投影と霧とクアッド列を組み立てる。Draw の幾何を1箇所に集約する。
func (sys *Render3DSystem) buildScene(world w.World) ([]r3quad, render3d.Projector, sceneFog, error) {
	projector, err := render3d.WorldProjector(world)
	if err != nil {
		return nil, render3d.Projector{}, sceneFog{}, err
	}
	fog, err := sys.fogOf(world)
	if err != nil {
		return nil, render3d.Projector{}, sceneFog{}, err
	}

	visTint := sys.visTintFunc(world)
	// 前フレームのバッファを [:0] で使い回す。追記で伸びた容量を最後に持ち越す。
	// 霧は場面の一番奥にあるので先頭に積み、並べ替えずに最初に描く
	quads := fog.collectBank(sys.quads[:0], projector, func(c consts.Coord[consts.Tile]) bool {
		_, _, visible := visTint(&gc.GridElement{Coord: c})
		return visible
	})
	back := len(quads)
	visTint = fog.clip(visTint)
	walls := render3d.BoxTileSet(world)
	quads = sys.collectTiles(world, quads, projector, visTint, walls)
	quads = sys.collectBillboards(world, quads, projector, visTint, walls, closedInsets(world), posesAt(world), linkedAt(world))
	// 状態従属の装飾もクアッドとして積み、深度ソートで手前の壁に隠させる
	quads = sys.collectDecorations(world, quads, projector)
	// 展開中キューブの野営エリアを囲むレーザー壁も状態従属の装飾として積む
	quads = sys.collectDeployField(world, quads, projector, fog)
	sortQuadsByDepth(quads[back:], projector.Depth)
	// 戻り値は sys.quads と同一スライス。emit がそのまま辿り、次フレームは [:0] で容量を使い回す
	sys.quads = quads
	return quads, projector, fog, nil
}

// deployFieldColor は展開エリアを囲むレーザー壁の色。強化マスを思わせる青。
var deployFieldColor = colors.Float3(colors.Blue4)

const (
	// deployFieldAlpha は壁の半透明度。エネルギー幕らしく向こうが透ける
	deployFieldAlpha = 0.45
	// deployFieldHeight は壁の高さ。建物ほど高くせず、囲いと分かる程度に立てる。単位はタイル幅
	deployFieldHeight = 0.6
)

// collectDeployField は展開中キューブの野営エリアを囲む青いレーザー壁を積む。エリアはキューブ中心の
// 縦横別半径 CubeDeployBaseRange の矩形。隣がエリア外の辺にだけ縦面を張り、外周だけを描く。
// エネルギー幕なので明るさに依らず一定の青で光らせ、visTint は掛けない。
func (sys *Render3DSystem) collectDeployField(world w.World, quads []r3quad, projector render3d.Projector, fog sceneFog) []r3quad {
	area := deployFieldArea(world)
	if len(area) == 0 {
		return quads
	}
	h := deployFieldHeight
	for tile := range area {
		if !projector.TileOnScreen(tile, h) || fog.outside(tile) {
			continue
		}
		fx, fz := float64(tile.X), float64(tile.Y)
		if !area[tile.Add(consts.Coord[consts.Tile]{X: 0, Y: -1})] {
			sys.addFieldWall(&quads, render3d.At(fx, 0, fz), render3d.At(fx+1, 0, fz), render3d.At(fx+1, h, fz), render3d.At(fx, h, fz))
		}
		if !area[tile.Add(consts.Coord[consts.Tile]{X: 0, Y: 1})] {
			sys.addFieldWall(&quads, render3d.At(fx, 0, fz+1), render3d.At(fx+1, 0, fz+1), render3d.At(fx+1, h, fz+1), render3d.At(fx, h, fz+1))
		}
		if !area[tile.Add(consts.Coord[consts.Tile]{X: -1, Y: 0})] {
			sys.addFieldWall(&quads, render3d.At(fx, 0, fz), render3d.At(fx, 0, fz+1), render3d.At(fx, h, fz+1), render3d.At(fx, h, fz))
		}
		if !area[tile.Add(consts.Coord[consts.Tile]{X: 1, Y: 0})] {
			sys.addFieldWall(&quads, render3d.At(fx+1, 0, fz), render3d.At(fx+1, 0, fz+1), render3d.At(fx+1, h, fz+1), render3d.At(fx+1, h, fz))
		}
	}
	return quads
}

// deployFieldArea は展開中の各キューブの野営矩形を合わせたタイル集合を返す。矩形はキューブ中心の
// 縦横別半径 CubeDeployBaseRange。レーザー壁の外周判定の元になる。
func deployFieldArea(world w.World) map[consts.Coord[consts.Tile]]bool {
	area := make(map[consts.Coord[consts.Tile]]bool)
	q := query.ActiveFilter2[gc.Deployed, gc.GridElement](world).Query()
	defer q.Close()
	for q.Next() {
		e := q.Entity()
		c := world.Components.GridElement.Get(e).Coord
		// 壁は展開時に凍結した範囲で描く。展開中にモジュールで範囲が伸びても野営の見た目は変えない
		r := world.Components.Deployed.Get(e).Range
		for dy := -r.Y; dy <= r.Y; dy++ {
			for dx := -r.X; dx <= r.X; dx++ {
				area[consts.Coord[consts.Tile]{X: c.X + dx, Y: c.Y + dy}] = true
			}
		}
	}
	return area
}

// addFieldWall はレーザー壁の縦面を1枚積む。白1pxを青の頂点色と半透明で塗り、エネルギー幕にする。
func (sys *Render3DSystem) addFieldWall(out *[]r3quad, p0, p1, p2, p3 render3d.Vec) {
	*out = append(*out, r3quad{
		p:     [4]render3d.Vec{p0, p1, p2, p3},
		uv:    [4][2]float64{{0, 0}, {0, 0}, {0, 0}, {0, 0}},
		atlas: whitePixel(),
		col:   deployFieldColor,
		alpha: [4]float64{deployFieldAlpha, deployFieldAlpha, deployFieldAlpha, deployFieldAlpha},
	})
}

// rememberedBrightness は記憶のマスの明るさの上限。色を抜いた明るさにセピアを掛けて、この明るさまで持ち上げる
const rememberedBrightness = 0.6

// rememberedColor は記憶タイルを染めるセピアの色。暗いだけの見えているタイルと明るさが同じでも記憶だと分ける。
// 記憶の明るさは視界の側で 1-DarknessRemembered に抑えてあり、夜の暗さを変えないよう描く側で割り戻して持ち上げる。
// 明るさの上限が1未満なので、乗算済みアルファの色が不透明度を超えない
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
func (sys *Render3DSystem) visTintFunc(world w.World) tintFunc {
	if !sys.UseFOV {
		return func(*gc.GridElement) ([3]float64, bool, bool) { return [3]float64{1, 1, 1}, true, true }
	}
	renderMap := computeTileRenderMap(world, query.GetVisionState(world).LightSourceCache)
	// タイルの受ける環境光が強いほど明るさを 1.0 超へ持ち上げ、乗算の天井を越えて晴天を明るく見せる。
	// 屋根の下は日照を減らして受けるので持ち上がらない
	return func(g *gc.GridElement) ([3]float64, bool, bool) {
		info := renderMap[*g]
		s, drawable, visible := sampleOf(info)
		if v, ok := info.(TileRenderVisible); ok {
			s = s.overbright(1 + dayOverbrightMax*smoothstep(dayOverbrightLow, dayOverbrightHigh, v.Ambient))
		}
		return s.tint(), drawable, visible
	}
}

// collectTiles は床と壁のクアッドを quads へ追記して返す。
func (sys *Render3DSystem) collectTiles(world w.World, quads []r3quad, projector render3d.Projector, visTint tintFunc, walls map[consts.Coord[consts.Tile]]bool) []r3quad {
	snow := sys.newSnowLayer(world)
	tileQ := query.ActiveFilter3[gc.SpriteRender, gc.GridElement, gc.Tile](world).Query()
	for tileQ.Next() {
		e := tileQ.Entity()
		g := world.Components.GridElement.Get(e)
		fx, fz := float64(g.X), float64(g.Y)
		// 画面に掛からない升はクアッドを積む前に落とす。壁は上へ伸びるので天面 WallHeight まで含める
		if !projector.TileOnScreen(g.Coord, render3d.WallHeight) {
			continue
		}
		sr := world.Components.SpriteRender.Get(e)
		atlas, ux, uy, uw, uh, ok := sys.spriteRect(world, sr)
		if !ok {
			continue
		}
		tint, vok, vis := visTint(g)
		if !vok {
			continue
		}
		start := len(quads)
		if render3d.IsBoxTileEntity(world, e) {
			sys.addWall(&quads, walls, g.Coord, fx, fz, atlas, ux, uy, uw, uh, tint)
		} else {
			sys.addQuad(&quads, render3d.At(fx, 0, fz), render3d.At(fx+1, 0, fz), render3d.At(fx+1, 0, fz+1), render3d.At(fx, 0, fz+1), atlas, ux, uy, uw, uh, tint)
			snow.add(&quads, world, e, g.Coord, tint)
		}
		if !vis {
			markRemembered(quads[start:])
		}
	}
	return quads
}

// snowLayer は1回の描画で地面に重ねる雪の層。雪の割合はその日の平均気温から決まり行ごとに同じなので、
// 行ごとに1回だけ求める
type snowLayer struct {
	sys            *Render3DSystem
	atlas          *ebiten.Image
	ux, uy, uw, uh float64
	ok             bool
	fractions      map[consts.Tile]float64
}

// newSnowLayer は雪の層の絵を raw の雪のタイルから引く。引けなければ雪を重ねない
func (sys *Render3DSystem) newSnowLayer(world w.World) *snowLayer {
	l := &snowLayer{sys: sys, fractions: map[consts.Tile]float64{}}
	row, err := raw.GetTile(world.Resources.RawMaster, consts.TileNameSnow)
	if err != nil {
		return l
	}
	sr := gc.SpriteRender{SpriteSheetName: row.SpriteRender.SpriteSheetName, SpriteKey: row.SpriteRender.SpriteKey}
	l.atlas, l.ux, l.uy, l.uw, l.uh, l.ok = sys.spriteRect(world, &sr)
	return l
}

// amount は地面 e に積もる雪の量を返す。通れて屋根の無い地面のときだけ正になり、タイルの解けやすさの分だけ減る
func (l *snowLayer) amount(world w.World, e ecs.Entity, c consts.Coord[consts.Tile]) float64 {
	if !world.Components.Passage.Has(e) || !world.Components.Passage.Get(e).Passable || !world.Components.TileEnvironment.Has(e) {
		return 0
	}
	env := world.Components.TileEnvironment.Get(e)
	if world.Resources.TileEnvDefs.Covered(env.Shelter) {
		return 0
	}
	f, ok := l.fractions[c.Y]
	if !ok {
		f = query.SnowFractionAt(world, c.Y)
		l.fractions[c.Y] = f
	}
	return query.SnowAmount(f, query.SnowRankAt(world, c.X, c.Y)) * float64(100-env.SnowMeltPercent) / 100
}

// add は地面 e の上に、積もる量を透明度にした雪の層を重ねる。雪の段で、地面より後、跡や床の模様より先に描く。
// 雪の絵は白に近く、日中の底上げで 1.0 を超えると影の色まで白に潰れるので、色味を保ったまま最大の成分を 1.0 に抑える
func (l *snowLayer) add(out *[]r3quad, world w.World, e ecs.Entity, c consts.Coord[consts.Tile], tint [3]float64) {
	if !l.ok {
		return
	}
	a := l.amount(world, e, c)
	if a <= 0 {
		return
	}
	if m := max(tint[0], tint[1], tint[2]); m > 1 {
		tint = scaleCol(tint, 1/m)
	}
	fx, fz := float64(c.X), float64(c.Y)
	l.sys.addQuad(out, render3d.At(fx, 0, fz), render3d.At(fx+1, 0, fz), render3d.At(fx+1, 0, fz+1), render3d.At(fx, 0, fz+1), l.atlas, l.ux, l.uy, l.uw, l.uh, tint)
	q := &(*out)[len(*out)-1]
	q.alpha = [4]float64{a, a, a, a}
	q.depth = rawschema.SpriteDepthSnow.Rank()
}

// addWall は壁1マスの天面と、隣が壁でない側だけの側面を積む。
func (sys *Render3DSystem) addWall(out *[]r3quad, walls map[consts.Coord[consts.Tile]]bool, c consts.Coord[consts.Tile], fx, fz float64, atlas *ebiten.Image, ux, uy, uw, uh float64, tint [3]float64) {
	// 天面は真上視点なので既存テクスチャをそのまま貼り、側面はフラット単色にする。
	// 面ごとのシェード 天面0.95・南北0.6・東西0.78 は疑似方向光源で、平板な側面に陰影を付けて立体に見せる
	sys.addQuad(out, render3d.At(fx, render3d.WallHeight, fz), render3d.At(fx+1, render3d.WallHeight, fz), render3d.At(fx+1, render3d.WallHeight, fz+1), render3d.At(fx, render3d.WallHeight, fz+1), atlas, ux, uy, uw, uh, scaleCol(tint, 0.95))
	if !walls[c.Add(consts.Coord[consts.Tile]{X: 0, Y: -1})] {
		sys.addFlatQuad(out, render3d.At(fx, 0, fz), render3d.At(fx+1, 0, fz), render3d.At(fx+1, render3d.WallHeight, fz), render3d.At(fx, render3d.WallHeight, fz), atlas, ux, uy, uw, uh, scaleCol(tint, 0.6))
	}
	if !walls[c.Add(consts.Coord[consts.Tile]{X: 0, Y: 1})] {
		sys.addFlatQuad(out, render3d.At(fx+1, 0, fz+1), render3d.At(fx, 0, fz+1), render3d.At(fx, render3d.WallHeight, fz+1), render3d.At(fx+1, render3d.WallHeight, fz+1), atlas, ux, uy, uw, uh, scaleCol(tint, 0.6))
	}
	if !walls[c.Add(consts.Coord[consts.Tile]{X: -1, Y: 0})] {
		sys.addFlatQuad(out, render3d.At(fx, 0, fz+1), render3d.At(fx, 0, fz), render3d.At(fx, render3d.WallHeight, fz), render3d.At(fx, render3d.WallHeight, fz+1), atlas, ux, uy, uw, uh, scaleCol(tint, 0.78))
	}
	if !walls[c.Add(consts.Coord[consts.Tile]{X: 1, Y: 0})] {
		sys.addFlatQuad(out, render3d.At(fx+1, 0, fz), render3d.At(fx+1, 0, fz+1), render3d.At(fx+1, render3d.WallHeight, fz+1), render3d.At(fx+1, render3d.WallHeight, fz), atlas, ux, uy, uw, uh, scaleCol(tint, 0.78))
	}
}

// collectBillboards はタイル以外のエンティティを SpriteRender.Shape の形で積む。省けばカメラを向く立て板、
// inset は壁にはめる板、facing は置き方 Pose に合わせて立てる閉じた板にし、Pose が無ければ立て板にする。flat は地面に寝かせる。
// linked は描けるマスの linked の隣へ中心から伸ばす格子の板にする
func (sys *Render3DSystem) collectBillboards(world w.World, quads []r3quad, projector render3d.Projector, visTint tintFunc, walls, insets map[consts.Coord[consts.Tile]]bool, poses map[consts.Coord[consts.Tile]]gc.Pose, linked map[consts.Coord[consts.Tile]]bool) []r3quad {
	right := projector.Right()
	// addObject は1つの物のクアッドを積む。どの形で抜けても、呼ぶ側が積んだ分にまとめて記憶の印を付けられる
	addObject := func(quads []r3quad, e ecs.Entity, g *gc.GridElement, sr *gc.SpriteRender, atlas *ebiten.Image, ux, uy, uw, uh float64, tint [3]float64, vis bool) []r3quad {
		fx, fz := float64(g.X), float64(g.Y)
		if sr.Shape == rawschema.Flat {
			// 地面に寝かせるものは床と同じく記憶エリアにも描く。ただし跡はプレイ中に増えるので、視界の外で増えた
			// 跡を見せないよう、見えているタイルにだけ描く
			if !vis && world.Components.Remains.Has(e) {
				return quads
			}
			// 奥行きが床と同値になるので、副キーの描画順で床の後に段の順に描く
			sys.addQuad(&quads, render3d.At(fx, 0, fz), render3d.At(fx+1, 0, fz), render3d.At(fx+1, 0, fz+1), render3d.At(fx, 0, fz+1), atlas, ux, uy, uw, uh, tint)
			quads[len(quads)-1].depth = sr.Depth.Rank()
			return quads
		}
		if sr.Shape == rawschema.Linked {
			// 壁と同じく動かない仕切りなので、記憶エリアにも描く。まだ見ていないマスの柵の在りかを板の伸び方で明かさないよう、
			// 描けるマスの隣だけをつなぐ
			known := func(n consts.Coord[consts.Tile]) bool {
				if !linked[n] {
					return false
				}
				_, ok, _ := visTint(&gc.GridElement{Coord: n})
				return ok
			}
			for _, s := range linkedSpans(g.Coord, known) {
				start := len(quads)
				if sr.Thickness > 0 {
					startCap, endCap := linkedCaps(g.Coord, s, known)
					sys.addSlab(&quads, projector, linkedSlabFaces(g.Coord, thickSpan(s, sr.Thickness), sr.Thickness, startCap, endCap), atlas, ux+uw*s.from, uy, uw*(s.to-s.from), uh, tint)
				} else {
					sys.addLinkedSpan(&quads, g.Coord, s, atlas, ux, uy, uw, uh, tint)
				}
				for i := start; i < len(quads); i++ {
					quads[i].depth = sr.Depth.Rank()
				}
			}
			return quads
		}
		if sr.Shape == rawschema.Inset {
			// 壁と同じく記憶エリアにも描く。視界の外の開け閉めを見せないよう、記憶エリアでは閉じた形にする
			if !vis || !world.Components.Passage.Has(e) || !world.Components.Passage.Get(e).Passable {
				sys.addSlab(&quads, projector, insetFaces(g.Coord, insetConnections(walls, insets, g.Coord)), atlas, ux, uy, uw, uh, tint)
				return quads
			}
			// 開いた扉は蝶番のある壁の側へ寄せるので、隣の閉じた扉とはつながらない
			sys.addSlab(&quads, projector, openInsetFaces(g.Coord, insetConnections(walls, nil, g.Coord)), atlas, ux, uy, uw, uh, tint)
			return quads
		}
		// 動体は今見えているタイルにだけ描く。フォグ内や記憶エリアの敵・アイテムは位置を見せない
		if !vis {
			return quads
		}
		if world.Components.Player.Has(e) {
			tint = withSelfMinBrightness(tint)
		}
		if f, ok := poses[g.Coord]; ok && sr.Shape == rawschema.Facing {
			drawn := func(n consts.Coord[consts.Tile]) bool {
				_, _, v := visTint(&gc.GridElement{Coord: n})
				return v && projector.TileOnScreen(n, render3d.BillboardHeight)
			}
			sys.addSlab(&quads, projector, facingFaces(g.Coord, f, poses, drawn), atlas, ux, uy, uw, uh, tint)
			return quads
		}
		base := render3d.At(fx+0.5, 0, fz+0.5)
		const bw = 0.45
		const bh = render3d.BillboardHeight
		b0 := render3d.Add(base, render3d.Scale(right, -bw))
		b1 := render3d.Add(base, render3d.Scale(right, bw))
		top := render3d.At(0, bh, 0)
		tl, tr := render3d.Add(b0, top), render3d.Add(b1, top)
		// 立て板の上下は SpriteRender.Depth で決める。同一タイルの立て板は4隅が一致して奥行きが
		// 同値になるので、この副キーが無いと走査順で前後がばらつく
		depth := sr.Depth.Rank()
		sys.addQuad(&quads, tl, tr, b1, b0, atlas, ux, uy, uw, uh, tint)
		quads[len(quads)-1].depth = depth
		return quads
	}
	objQ := query.ActiveFilter2[gc.SpriteRender, gc.GridElement](world).Without(ecs.C[gc.Tile]()).Query()
	for objQ.Next() {
		e := objQ.Entity()
		g := world.Components.GridElement.Get(e)
		// 立て板は上へ伸びるので天面 BillboardHeight まで含めて画面掛かりを判定する
		if !projector.TileOnScreen(g.Coord, render3d.BillboardHeight) {
			continue
		}
		sr := world.Components.SpriteRender.Get(e)
		atlas, ux, uy, uw, uh, ok := sys.spriteRect(world, sr)
		if !ok {
			continue
		}
		tint, vok, vis := visTint(g)
		if !vok {
			continue
		}
		start := len(quads)
		quads = addObject(quads, e, g, sr, atlas, ux, uy, uw, uh, tint, vis)
		switch {
		case !vis:
			markRemembered(quads[start:])
		case keepsSilhouette(sr.Shape):
			for i := range quads[start:] {
				quads[start+i].silhouette = true
			}
		}
	}
	return quads
}

// linkedAt は linked の置物がある座標の集合を返す
func linkedAt(world w.World) map[consts.Coord[consts.Tile]]bool {
	linked := map[consts.Coord[consts.Tile]]bool{}
	q := query.ActiveFilter2[gc.SpriteRender, gc.GridElement](world).Without(ecs.C[gc.Tile]()).Query()
	for q.Next() {
		if world.Components.SpriteRender.Get(q.Entity()).Shape == rawschema.Linked {
			linked[world.Components.GridElement.Get(q.Entity()).Coord] = true
		}
	}
	return linked
}

// linkedSpan はマスの中で板が占める範囲。northSouth なら x=0.5 の線を北から南へ、そうでなければ z=0.5 の線を西から東へ、
// from から to までを占める。絵も同じ割合で切り出す
type linkedSpan struct {
	northSouth bool
	from, to   float64
}

// linkedSpans はマス c の格子の板を返す。東西と南北の両方につなぐ隣 linked があれば、隣のある方向へだけ中心から端まで伸ばす。
// 片方の軸だけなら、その軸に沿ってマスの端から端まで渡す。隣が無ければ東西に渡す
func linkedSpans(c consts.Coord[consts.Tile], linked func(consts.Coord[consts.Tile]) bool) []linkedSpan {
	east, west := linked(c.Add(consts.East.Delta())), linked(c.Add(consts.West.Delta()))
	north, south := linked(c.Add(consts.North.Delta())), linked(c.Add(consts.South.Delta()))
	ew, ns := east || west, north || south
	switch {
	case ew && ns:
		var spans []linkedSpan
		if west {
			spans = append(spans, linkedSpan{from: 0, to: 0.5})
		}
		if east {
			spans = append(spans, linkedSpan{from: 0.5, to: 1})
		}
		if north {
			spans = append(spans, linkedSpan{northSouth: true, from: 0, to: 0.5})
		}
		if south {
			spans = append(spans, linkedSpan{northSouth: true, from: 0.5, to: 1})
		}
		return spans
	case ns:
		return []linkedSpan{{northSouth: true, from: 0, to: 1}}
	default:
		return []linkedSpan{{from: 0, to: 1}}
	}
}

// addLinkedSpan は格子の板を1枚積む。中身を塗らず絵だけを貼るので、絵の透けた所から向こうが見える
func (sys *Render3DSystem) addLinkedSpan(out *[]r3quad, c consts.Coord[consts.Tile], s linkedSpan, atlas *ebiten.Image, ux, uy, uw, uh float64, tint [3]float64) {
	const h = render3d.WallHeight
	at := func(along, y float64) render3d.Vec {
		if s.northSouth {
			return render3d.At(float64(c.X)+0.5, y, float64(c.Y)+along)
		}
		return render3d.At(float64(c.X)+along, y, float64(c.Y)+0.5)
	}
	sys.addQuad(out, at(s.from, h), at(s.to, h), at(s.to, 0), at(s.from, 0), atlas, ux+uw*s.from, uy, uw*(s.to-s.from), uh, tint)
}

// linkedCaps はマス c の板 s の始まりと終わりの端に、端の面を積むかを返す。端がマスの縁にあって、その向きに隣がつながらないときだけ積む
func linkedCaps(c consts.Coord[consts.Tile], s linkedSpan, linked func(consts.Coord[consts.Tile]) bool) (startCap, endCap bool) {
	startSide, endSide := consts.West, consts.East
	if s.northSouth {
		startSide, endSide = consts.North, consts.South
	}
	return s.from == 0 && !linked(c.Add(startSide.Delta())), s.to == 1 && !linked(c.Add(endSide.Delta()))
}

// thickSpan は厚み t の板 s の、中心で切れる端を t/2 だけ先へ伸ばす。角のマスの半分の板どうしが重なり、角の外側の隅が欠けない。
// 絵の範囲は伸ばす前の s から取る。linkedSpans が返す from と to は 0・0.5・1 のどれかで、0.5 の端が中心で切れる端である
func thickSpan(s linkedSpan, t float64) linkedSpan {
	if s.from == 0.5 {
		s.from -= t / 2
	}
	if s.to == 0.5 {
		s.to += t / 2
	}
	return s
}

// linkedSlabFaces はマス c の linked の板 s を、厚み t の箱にした面を返す。上面と端は平均色で塗り、正面と背面に絵を貼る。
// 端の面は、始まりの端は startCap、終わりの端は endCap のときだけ積む
func linkedSlabFaces(c consts.Coord[consts.Tile], s linkedSpan, t float64, startCap, endCap bool) []insetFace {
	const h = render3d.WallHeight
	z0, z1 := 0.5-t/2, 0.5+t/2
	a, b := s.from, s.to
	faces := []insetFace{
		{p: [4]render3d.Vec{render3d.At(a, h, z0), render3d.At(b, h, z0), render3d.At(b, h, z1), render3d.At(a, h, z1)}, flat: true},
		{p: [4]render3d.Vec{render3d.At(b, h, z0), render3d.At(a, h, z0), render3d.At(a, 0, z0), render3d.At(b, 0, z0)}, flat: true},
		{p: [4]render3d.Vec{render3d.At(a, h, z1), render3d.At(b, h, z1), render3d.At(b, 0, z1), render3d.At(a, 0, z1)}, flat: true},
	}
	if startCap {
		faces = append(faces, insetFace{p: [4]render3d.Vec{render3d.At(a, h, z0), render3d.At(a, h, z1), render3d.At(a, 0, z1), render3d.At(a, 0, z0)}, flat: true})
	}
	if endCap {
		faces = append(faces, insetFace{p: [4]render3d.Vec{render3d.At(b, h, z1), render3d.At(b, h, z0), render3d.At(b, 0, z0), render3d.At(b, 0, z1)}, flat: true})
	}
	// 絵の面は箱の面より後に積み、箱の面から少し浮かせる
	faces = append(faces,
		insetFace{p: [4]render3d.Vec{render3d.At(a, h, z1+facingLift), render3d.At(b, h, z1+facingLift), render3d.At(b, 0, z1+facingLift), render3d.At(a, 0, z1+facingLift)}},
		insetFace{p: [4]render3d.Vec{render3d.At(b, h, z0-facingLift), render3d.At(a, h, z0-facingLift), render3d.At(a, 0, z0-facingLift), render3d.At(b, 0, z0-facingLift)}},
	)
	for i := range faces {
		for j, v := range faces[i].p {
			if s.northSouth {
				v = turnQuarter(v)
			}
			faces[i].p[j] = render3d.At(v.X+float64(c.X), v.Y, v.Z+float64(c.Y))
		}
	}
	return faces
}

// insetThickness は壁にはめる置物の板の厚み
const insetThickness = 0.2

const (
	// facingThickness は向きを決めた置物の板の厚み。扉の板とそろえる
	facingThickness = insetThickness
	// facingGap は背の塞がりに寄せた板と背のあいだ。壁の面と重なってちらつかないよう少し離す
	facingGap = 0.02
	// facingLift は板の正面と背面から絵を浮かせる距離。奥行きの並べ替えで絵を板の面より後に描かせる
	facingLift = 0.01
)

// posesAt は置き方 Pose を持つエンティティの、座標ごとの置き方を返す。板の端を隣とつなぐのに使う
func posesAt(world w.World) map[consts.Coord[consts.Tile]]gc.Pose {
	poses := map[consts.Coord[consts.Tile]]gc.Pose{}
	q := query.ActiveFilter2[gc.Pose, gc.GridElement](world).Query()
	for q.Next() {
		poses[world.Components.GridElement.Get(q.Entity()).Coord] = *world.Components.Pose.Get(q.Entity())
	}
	return poses
}

// facingFaces は置き方 f の置物の面を返す。平均色で塗った閉じた6面の板の正面と背面に、外向きに絵を貼る。
// 同じ置き方の隣が描かれ drawn、接するときは、重なってちらつかないよう端を省く
func facingFaces(c consts.Coord[consts.Tile], f gc.Pose, poses map[consts.Coord[consts.Tile]]gc.Pose, drawn func(consts.Coord[consts.Tile]) bool) []insetFace {
	const h = render3d.WallHeight
	turns := quarterTurns(f.Facing)
	connected := func(side consts.Cardinal) bool {
		local := side.Delta()
		for range turns {
			local = consts.Coord[consts.Tile]{X: -local.Y, Y: local.X}
		}
		n, ok := poses[c.Add(local)]
		return ok && n.Facing == f.Facing && n.Anchor == f.Anchor && drawn(c.Add(local))
	}
	z0 := 0.5 - facingThickness/2
	if f.Anchor == gc.AnchorBack {
		z0 = facingGap
	}
	z1 := z0 + facingThickness
	faces := slab(z0, z1, !connected(consts.West), !connected(consts.East))
	for i := range faces {
		faces[i].flat = true
	}
	// 絵の面は箱の面より後に積む。カメラの前後方向に沿うと箱の表の面と表の絵の奥行きが同点になり、積んだ順に塗られるため
	faces = append(faces,
		insetFace{p: [4]render3d.Vec{render3d.At(0, 0, z1), render3d.At(1, 0, z1), render3d.At(1, 0, z0), render3d.At(0, 0, z0)}, flat: true},
		insetFace{p: [4]render3d.Vec{render3d.At(0, h, z1+facingLift), render3d.At(1, h, z1+facingLift), render3d.At(1, 0, z1+facingLift), render3d.At(0, 0, z1+facingLift)}},
		insetFace{p: [4]render3d.Vec{render3d.At(1, h, z0-facingLift), render3d.At(0, h, z0-facingLift), render3d.At(0, 0, z0-facingLift), render3d.At(1, 0, z0-facingLift)}},
	)
	for i := range faces {
		for j, v := range faces[i].p {
			for range turns {
				v = turnQuarter(v)
			}
			faces[i].p[j] = render3d.At(v.X+float64(c.X), v.Y, v.Z+float64(c.Y))
		}
	}
	return faces
}

// quarterTurns は南を向く板を向き dir へ回す90度の回数を返す
func quarterTurns(dir consts.Cardinal) int {
	switch dir {
	case consts.South:
		return 0
	case consts.West:
		return 1
	case consts.North:
		return 2
	case consts.East:
		return 3
	}
	panic(fmt.Sprintf("unknown cardinal: %d", int(dir)))
}

// insetFace は壁にはめる置物の1面。flat は絵を貼らず平均色で塗る面
type insetFace struct {
	p    [4]render3d.Vec
	flat bool
}

// closedInsets は閉じている壁にはめる置物の座標の集合を返す
func closedInsets(world w.World) map[consts.Coord[consts.Tile]]bool {
	insets := map[consts.Coord[consts.Tile]]bool{}
	// はめ込みは置物だけが持つ。種類で絞り、毎フレーム地面のタイルまで回さない
	q := query.ActiveFilter3[gc.SpriteRender, gc.GridElement, gc.Passage](world).With(ecs.C[gc.Prop]()).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		if world.Components.Passage.Get(q.Entity()).Passable {
			continue
		}
		if world.Components.SpriteRender.Get(q.Entity()).Shape == rawschema.Inset {
			insets[world.Components.GridElement.Get(q.Entity()).Coord] = true
		}
	}
	return insets
}

// connections は壁にはめる置物が、北・東・南・西の隣とつながるか
type connections struct {
	north, east, south, west bool
}

// alongX は、つながりから壁にはめる置物が東西に並ぶかを返す。東西のどちらかとつながるか、どの向きともつながらなければ東西に並べる
func (c connections) alongX() bool {
	return c.west || c.east || (!c.north && !c.south)
}

// insetConnections は c の置物が、隣の壁 walls か閉じている壁にはめる置物 insets とつながるかを返す
func insetConnections(walls, insets map[consts.Coord[consts.Tile]]bool, c consts.Coord[consts.Tile]) connections {
	at := func(dx, dy consts.Tile) bool {
		n := c.Add(consts.Coord[consts.Tile]{X: dx, Y: dy})
		return walls[n] || insets[n]
	}
	return connections{north: at(0, -1), east: at(1, 0), south: at(0, 1), west: at(-1, 0)}
}

// insetFaces は閉じた壁にはめる置物の面を返す。つながる向きに並ぶ板にし、つながりが無ければ東西に並べ、
// つながる端を省く。南北の板は東西の板をタイルの中心で回して作る
func insetFaces(c consts.Coord[consts.Tile], conn connections) []insetFace {
	alongX := conn.alongX()
	var faces []insetFace
	if alongX {
		faces = slab(0.5-insetThickness/2, 0.5+insetThickness/2, !conn.west, !conn.east)
	} else {
		faces = slab(0.5-insetThickness/2, 0.5+insetThickness/2, !conn.north, !conn.south)
	}
	for i := range faces {
		for j, v := range faces[i].p {
			if !alongX {
				v = turnQuarter(v)
			}
			faces[i].p[j] = render3d.At(v.X+float64(c.X), v.Y, v.Z+float64(c.Y))
		}
	}
	return faces
}

// openInsetGap は開いた扉の板と脇の壁のあいだ。壁の面と重なってちらつかないよう少し離す
const openInsetGap = 0.08

// openInsetFaces は開いた扉の面を返す。閉じた板を90度回して開口部と直角に立て、つながる壁の脇へ寄せる。
// 東西に並ぶ扉は東だけとつながるとき東、それ以外は西の脇へ寄せ、南北に並ぶ扉は南だけとつながるとき南、それ以外は北へ寄せる
func openInsetFaces(c consts.Coord[consts.Tile], conn connections) []insetFace {
	alongX := conn.alongX()
	first, second := conn.west, conn.east
	if !alongX {
		first, second = conn.north, conn.south
	}
	shift := openInsetGap + insetThickness/2 - 0.5
	if second && !first {
		shift = -shift
	}
	faces := slab(0.5-insetThickness/2, 0.5+insetThickness/2, true, true)
	for i := range faces {
		for j, v := range faces[i].p {
			v = turnQuarter(v)
			v.X += shift
			if !alongX {
				v = turnQuarter(v)
			}
			faces[i].p[j] = render3d.At(v.X+float64(c.X), v.Y, v.Z+float64(c.Y))
		}
	}
	return faces
}

// slab は z0..z1 に東西に立つ板の面を、タイルの北西の角を原点に返す。南北の2面に絵を貼り、天面と東西の端は平均色で塗る。
// westEnd と eastEnd は西と東の端を描くか。面は外から見て左上から時計回りに張る
func slab(z0, z1 float64, westEnd, eastEnd bool) []insetFace {
	const h = render3d.WallHeight
	faces := []insetFace{
		{p: [4]render3d.Vec{render3d.At(0, h, z0), render3d.At(1, h, z0), render3d.At(1, h, z1), render3d.At(0, h, z1)}, flat: true},
		{p: [4]render3d.Vec{render3d.At(1, h, z0), render3d.At(0, h, z0), render3d.At(0, 0, z0), render3d.At(1, 0, z0)}},
		{p: [4]render3d.Vec{render3d.At(0, h, z1), render3d.At(1, h, z1), render3d.At(1, 0, z1), render3d.At(0, 0, z1)}},
	}
	if westEnd {
		faces = append(faces, insetFace{p: [4]render3d.Vec{render3d.At(0, h, z0), render3d.At(0, h, z1), render3d.At(0, 0, z1), render3d.At(0, 0, z0)}, flat: true})
	}
	if eastEnd {
		faces = append(faces, insetFace{p: [4]render3d.Vec{render3d.At(1, h, z1), render3d.At(1, h, z0), render3d.At(1, 0, z0), render3d.At(1, 0, z1)}, flat: true})
	}
	return faces
}

// turnQuarter はタイルの中の点を中心で90度回す。西の端が北へ、東の端が南へ来る。裏返らないので面の張り順が保たれる
func turnQuarter(v render3d.Vec) render3d.Vec {
	return render3d.At(1-v.Z, v.Y, v.X)
}

// faceShade は面の向きから陰影を返す。天面0.95・東西0.78・南北0.6は壁の箱と同じ疑似方向光源
func faceShade(p [4]render3d.Vec) float64 {
	switch {
	case p[0].Y == p[1].Y && p[1].Y == p[2].Y:
		return 0.95
	case p[0].X == p[1].X && p[1].X == p[2].X:
		return 0.78
	default:
		return 0.6
	}
}

// addSlab は板の面を積む。絵を貼る面はカメラに背を向けていれば積まない。板の表と裏の絵はカメラの前後方向に沿うと
// 奥行きが同点になり、裏の絵が表の上に描かれるため
func (sys *Render3DSystem) addSlab(out *[]r3quad, projector render3d.Projector, faces []insetFace, atlas *ebiten.Image, ux, uy, uw, uh float64, tint [3]float64) {
	for _, f := range faces {
		// 絵を貼る面は立て板と同じ明るさにし、平均色の面にだけ陰影を付ける
		if f.flat {
			sys.addFlatQuad(out, f.p[0], f.p[1], f.p[2], f.p[3], atlas, ux, uy, uw, uh, scaleCol(tint, faceShade(f.p)))
			continue
		}
		if !projector.FacesCamera(f.p) {
			continue
		}
		sys.addQuad(out, f.p[0], f.p[1], f.p[2], f.p[3], atlas, ux, uy, uw, uh, tint)
	}
}

// sortQuadsByDepth はカメラ空間の奥行きでクアッドを安定ソートする。画家アルゴリズムの前段。
// クアッドを物理的に並べ替えるので、続く emit は連続アクセスで辿れる。添字ソートは emit が
// ランダムアクセスになりキャッシュミスで却って遅くなるため採らない。
func sortQuadsByDepth(quads []r3quad, depth func(render3d.Vec) float64) {
	for i := range quads {
		q := &quads[i]
		c := render3d.Vec{}
		for _, p := range q.p {
			c = render3d.Add(c, p)
		}
		q.key = depth(render3d.Scale(c, 0.25))
	}
	// 奥行きが同値のときは depth で割る。同一タイルの立て板はここで前後が確定する。
	// 大きい depth を後に描いて手前にし、プレイヤーを足元のアイテムより必ず上へ出す
	sort.SliceStable(quads, func(i, j int) bool {
		if quads[i].key != quads[j].key {
			return quads[i].key < quads[j].key
		}
		return quads[i].depth < quads[j].depth
	})
}

// sceneShader は3Dの場面を描くシェーダを返す。頂点の Custom1 が1なら記憶のマスとしてセピアに染め、Custom0 の濃さで霧の色へ寄せる。
// Ebiten は1回の描画に1つのシェーダしか使えないので、頂点の値で効き目を切り替えて1つにまとめる
var sceneShader = sync.OnceValues(func() (*ebiten.Shader, error) {
	src, err := assets.FS.ReadFile("file/shaders/scene.kage")
	if err != nil {
		return nil, fmt.Errorf("read scene shader: %w", err)
	}
	return ebiten.NewShader(src)
})

// emit は buildScene が並べた順にクアッドを辿り、アトラスが変わる境目でバッチに分けて描く。
// 頂点ごとに霧の濃さと記憶の印を持たせ、シェーダで記憶をセピアに染めてから霧の色へ寄せる。頂点バッファはフレーム間で使い回す。
func (sys *Render3DSystem) emit(screen *ebiten.Image, quads []r3quad, projector render3d.Projector, fog sceneFog) error {
	shader, err := sceneShader()
	if err != nil {
		return err
	}
	op := &ebiten.DrawTrianglesShaderOptions{Uniforms: map[string]any{
		"FogColor": []float32{float32(fog.color[0]), float32(fog.color[1]), float32(fog.color[2])},
		"Sepia":    []float32{float32(rememberedColor[0]), float32(rememberedColor[1]), float32(rememberedColor[2])},
	}}

	verts := sys.verts[:0]
	inds := sys.inds[:0]
	var curAtlas *ebiten.Image
	flush := func() {
		if len(inds) == 0 || curAtlas == nil {
			return
		}
		op.Images[0] = curAtlas
		screen.DrawTrianglesShader(verts, inds, shader, op)
		verts = verts[:0]
		inds = inds[:0]
	}
	for i := range quads {
		q := &quads[i]
		// アトラス切り替え、または uint16 の頂点インデックス上限を跨ぐ前に flush する。
		// 同一スプライトシートのタイルが大量に積まれても 65535 を超えると黙って描画化けするため
		if q.atlas != curAtlas || len(verts)+4 > maxVertsPerBatch {
			flush()
			curAtlas = q.atlas
		}
		sys.emitQuad(&verts, &inds, q, projector.Point, fog)
	}
	flush()
	sys.verts = verts
	sys.inds = inds
	return nil
}

// maxVertsPerBatch は1回の DrawTriangles へ積む頂点数の上限。インデックスが uint16 なので 65535 まで。
const maxVertsPerBatch = 65535

// emitQuad は1クアッドを三角形2枚として頂点バッファへ積む。画面外の頂点があれば捨てる。
func (sys *Render3DSystem) emitQuad(verts *[]ebiten.Vertex, inds *[]uint16, q *r3quad, project func(render3d.Vec) (consts.Coord[consts.ScreenPixel], bool), fog sceneFog) {
	var sp [4]consts.Coord[consts.ScreenPixel]
	for k, p := range q.p {
		screenPos, ok := project(p)
		if !ok {
			return
		}
		sp[k] = screenPos
	}
	b := uint16(len(*verts))
	cr, cg, cb := float32(q.col[0]), float32(q.col[1]), float32(q.col[2])
	var sepia float32
	if q.remembered {
		sepia = 1
	}
	// 記憶のマスは今見えていないので霧もかけず、セピアだけにする
	fogMax := 1.0
	switch {
	case q.remembered:
		fogMax = 0
	case q.silhouette:
		fogMax = silhouetteFogMax
	}
	for k := range 4 {
		*verts = append(*verts, ebiten.Vertex{
			DstX: float32(sp[k].X), DstY: float32(sp[k].Y),
			SrcX: float32(q.uv[k][0]), SrcY: float32(q.uv[k][1]),
			ColorR: cr, ColorG: cg, ColorB: cb, ColorA: float32(q.alpha[k]),
			Custom0: float32(min(fog.amount(q.p[k]), fogMax)),
			Custom1: sepia,
		})
	}
	*inds = append(*inds, b, b+1, b+2, b, b+2, b+3)
}
