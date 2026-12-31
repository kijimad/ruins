package systems

import (
	"cmp"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/colorm"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/tileview"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// RenderSpriteSystem はタイル世界を真上から描くレンダラである。
//
// 描く物を spriteDraw の列に集め、段と SpriteRender.Depth の順に並べてから描く。光の色と明るさは絵ごとに
// 乗算色で掛け、記憶のマスは色を抜いてセピアで染め、視界の端は霧の色を重ねる。まだ見ていないマスは描かない。
type RenderSpriteSystem struct {
	// FollowCamera は Camera の位置とズーム率で写すか。地図生成の可視化が地図全体を画面に収めるのに使う。
	// 偽ならフィールドの描画として、重ねる表示と同じ tileview.WorldProjector で等倍に写す
	FollowCamera bool

	// draws はフレームごとに作り直す描く物の列。容量をフレーム間で使い回す
	draws []spriteDraw
	// verts は描くときにまとめる頂点の列。容量をフレーム間で使い回す
	verts []ebiten.Vertex
	// inds は verts を三角形に組む添字の列。容量をフレーム間で使い回す
	inds []uint16
	// vehicle は地上の乗り物の描き方。物を置く位置をここに聞く
	vehicle vehicleView
}

// String は schedule.Drawer を満たす
func (sys *RenderSpriteSystem) String() string { return "RenderSpriteSystem" }

// 描く段。段の小さい順に描き、同じ段は SpriteRender.Depth の順に描く
const (
	drawLayerGround = iota + 1
	drawLayerVehicle
	drawLayerOnVehicle
	drawLayerShadow
	drawLayerOutline
	drawLayerStanding
	drawLayerFog
	drawLayerMarker
)

// spriteDraw は描く絵1枚
type spriteDraw struct {
	// atlas は絵を含む画像
	atlas *ebiten.Image
	// src は atlas の中の絵の矩形
	src image.Rectangle
	// geo は src の左上を原点とする絵の画素をタイル座標へ写す。画面への変換は描くときに spriteView が足す
	geo ebiten.GeoM
	// tint は絵に掛ける乗算色
	tint [3]float64
	// alpha は不透明度
	alpha float64
	// remembered は記憶のマスの絵か。真ならセピアに染める
	remembered bool
	// layer は描く段で、drawLayer の定数のどれか
	layer int
	// depth は同じ段の中で描く順。SpriteRender.Depth の Rank
	depth int
}

// spriteView はタイル座標を画面へ写す変換と、描くタイルの矩形
type spriteView struct {
	// ox はタイル (0,0) の北西の角が来る画面の x
	ox float64
	// oy はタイル (0,0) の北西の角が来る画面の y
	oy float64
	// tile は1タイルの画面上の幅
	tile float64
	// lo は描くタイルの矩形の北西の角。矩形に含む
	lo plane.Coord[consts.Tile]
	// hi は描くタイルの矩形の南東の角。矩形に含む
	hi plane.Coord[consts.Tile]
}

// viewMargin は描くタイルの矩形を画面に掛かるタイルより広げる幅。向き直る車体のマスは元のマスの外へはみ出す
const viewMargin consts.Tile = 2

// projectorView は平行投影から写し方を作る
func projectorView(p tileview.Projector) spriteView {
	o := p.TileCorners(plane.Coord[consts.Tile]{})[0]
	lo, hi := p.VisibleTiles()
	m := plane.Coord[consts.Tile]{X: viewMargin, Y: viewMargin}
	return spriteView{ox: float64(o.X), oy: float64(o.Y), tile: float64(consts.TileSize), lo: lo.Sub(m), hi: hi.Add(m)}
}

// cameraView は Camera の位置とズーム率から写し方を作る。カメラの位置が画面の中心に来る
func cameraView(camera gc.Camera, sw, sh int) spriteView {
	scale := camera.Scale
	if scale <= 0 {
		scale = 1
	}
	ts := float64(consts.TileSize) * scale
	ox := float64(sw)/2 - float64(camera.Pos.X)*scale
	oy := float64(sh)/2 - float64(camera.Pos.Y)*scale
	tileAt := func(px, py float64) plane.Coord[consts.Tile] {
		return plane.Coord[consts.Tile]{X: consts.Tile(math.Floor((px - ox) / ts)), Y: consts.Tile(math.Floor((py - oy) / ts))}
	}
	m := plane.Coord[consts.Tile]{X: viewMargin, Y: viewMargin}
	return spriteView{ox: ox, oy: oy, tile: ts, lo: tileAt(0, 0).Sub(m), hi: tileAt(float64(sw), float64(sh)).Add(m)}
}

// contains はタイル c が描く矩形に入るかを返す
func (v spriteView) contains(c plane.Coord[consts.Tile]) bool {
	return c.X >= v.lo.X && c.X <= v.hi.X && c.Y >= v.lo.Y && c.Y <= v.hi.Y
}

// Draw は schedule.Drawer を満たす。世界を screen へ描く
func (sys *RenderSpriteSystem) Draw(world w.World, screen *ebiten.Image) error {
	view, draws, err := sys.buildScene(world)
	if err != nil {
		return err
	}
	sys.emit(screen, view, draws)
	if world.Resources.Config.ShowMapDebug {
		drawAutotileNumbers(world, screen, view)
	}
	return nil
}

// viewOf は今の描画の写し方を返す
func (sys *RenderSpriteSystem) viewOf(world w.World) (spriteView, error) {
	if sys.FollowCamera {
		sw, sh := world.Resources.GetScreenDimensions()
		camera := query.GetPlayerCamera(world)
		if camera == nil {
			return cameraView(gc.Camera{Scale: 1}, sw, sh), nil
		}
		return cameraView(*camera, sw, sh), nil
	}
	p, err := tileview.WorldProjector(world)
	if err != nil {
		return spriteView{}, err
	}
	return projectorView(p), nil
}

// buildScene は写し方と、並べ終えた描く物の列を組む
func (sys *RenderSpriteSystem) buildScene(world w.World) (spriteView, []spriteDraw, error) {
	view, err := sys.viewOf(world)
	if err != nil {
		return spriteView{}, nil, err
	}
	fog, err := fogOf(world)
	if err != nil {
		return spriteView{}, nil, err
	}
	visTint := fog.clip(visTintFunc(world))
	tiles, walls := tilesInView(world, view)

	draws := sys.draws[:0]
	draws = sys.collectTiles(world, draws, view, visTint)
	sys.vehicle.update(world)
	draws = sys.collectObjects(world, draws, view, visTint, walls, linkedAt(world, view))
	draws = sys.collectVehicleDecks(world, draws, view, visTint)
	draws = sys.collectShadows(world, draws, view, visTint, tiles)
	draws = collectFog(draws, view, fog, visTint)
	draws = sys.collectDecorations(world, draws)
	sortDraws(draws)
	sys.draws = draws
	return view, draws, nil
}

// sortDraws は描く物を段の順に、同じ段は SpriteRender.Depth の順に並べる。同じ段と Depth では記憶のマスの物を先にし、
// 残りは積んだ順を保つ。記憶のマスと見えているマスは、向き直りの途中の甲板を除いて重ならず、重なっても見えている側が上に来るので、
// まとめて描けるよう寄せても見た目は崩れない
func sortDraws(draws []spriteDraw) {
	slices.SortStableFunc(draws, func(a, b spriteDraw) int {
		return cmp.Or(cmp.Compare(a.layer, b.layer), cmp.Compare(a.depth, b.depth), -compareBool(a.remembered, b.remembered))
	})
}

// compareBool は偽を真より小さいとして比べる
func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	default:
		return -1
	}
}

// fitRect は w×h の絵をタイル座標の矩形へ写す。矩形は北西の角 (x, y) と幅 sw・高さ sh で表す
func fitRect(w, h int, x, y, sw, sh float64) ebiten.GeoM {
	var g ebiten.GeoM
	g.Scale(sw/float64(w), sh/float64(h))
	g.Translate(x, y)
	return g
}

// fitTile は矩形 src の絵をタイル c の1マスへ写す
func fitTile(src image.Rectangle, c plane.Coord[consts.Tile]) ebiten.GeoM {
	return fitRect(src.Dx(), src.Dy(), float64(c.X), float64(c.Y), 1, 1)
}

// spriteRect は SpriteRender の絵を含む画像と、その中の絵の矩形を返す。引けなければ ok=false
func spriteRect(world w.World, sr *gc.SpriteRender) (*ebiten.Image, image.Rectangle, bool) {
	if sr == nil {
		return nil, image.Rectangle{}, false
	}
	tex, rect, ok := world.Resources.Sprites.Rect(sr)
	if !ok || tex.Image == nil {
		return nil, image.Rectangle{}, false
	}
	return tex.Image, rect, true
}

// collectTiles は床と壁のタイルと、地面に積もる雪を積む
func (sys *RenderSpriteSystem) collectTiles(world w.World, draws []spriteDraw, view spriteView, visTint tintFunc) []spriteDraw {
	snow := newSnowLayer(world)
	q := query.ActiveFilter3[gc.SpriteRender, gc.GridElement, gc.Tile](world).Query()
	for q.Next() {
		e := q.Entity()
		g := world.Components.GridElement.Get(e)
		if !view.contains(g.Coord) {
			continue
		}
		tint, ok, vis := visTint(g)
		if !ok {
			continue
		}
		sr := world.Components.SpriteRender.Get(e)
		atlas, src, ok := spriteRect(world, sr)
		if !ok {
			continue
		}
		draws = append(draws, spriteDraw{atlas: atlas, src: src, geo: fitTile(src, g.Coord), tint: tint, alpha: 1, remembered: !vis, layer: drawLayerGround, depth: sr.Depth.Rank()})
		draws = snow.add(draws, world, e, g.Coord, tint, !vis)
	}
	return draws
}

// tilesInView は描く矩形の中のタイルを座標ごとに集め、描画の段が高さのあるもの taller のタイルの座標を walls に集める。
// walls は扉がつながる壁を探すのに、tiles は壁の影を落とす床を探すのに使う。矩形の南の端の壁は南隣が引けず影を落とさないが、
// 矩形は画面より viewMargin だけ広いので画面には出ない
func tilesInView(world w.World, view spriteView) (map[plane.Coord[consts.Tile]]ecs.Entity, map[plane.Coord[consts.Tile]]bool) {
	tiles := map[plane.Coord[consts.Tile]]ecs.Entity{}
	walls := map[plane.Coord[consts.Tile]]bool{}
	q := query.ActiveFilter2[gc.GridElement, gc.SpriteRender](world).With(ecs.C[gc.Tile]()).Query()
	for q.Next() {
		g, sr := q.Get()
		if !view.contains(g.Coord) {
			continue
		}
		tiles[g.Coord] = q.Entity()
		if sr.Depth == rawschema.SpriteDepthTaller {
			walls[g.Coord] = true
		}
	}
	return tiles, walls
}

// collectObjects はタイル以外の物を SpriteRender.Shape の形で積む。段が床の模様か跡の物は形を見ずに地面の段に描く。
// 動かない仕切りの inset と linked と、地面の段の物は記憶のマスにも描き、それ以外は今見えているマスにだけ描く
func (sys *RenderSpriteSystem) collectObjects(world w.World, draws []spriteDraw, view spriteView, visTint tintFunc, walls, linked map[plane.Coord[consts.Tile]]bool) []spriteDraw {
	q := query.ActiveFilter2[gc.SpriteRender, gc.GridElement](world).Without(ecs.C[gc.Tile]()).Query()
	for q.Next() {
		e := q.Entity()
		if sys.vehicle.drawsAsDeck(world, e) {
			continue
		}
		g := world.Components.GridElement.Get(e)
		if !view.contains(g.Coord) {
			continue
		}
		tint, ok, vis := visTint(g)
		if !ok {
			continue
		}
		sr := query.SpriteOf(world, e)
		atlas, src, ok := spriteRect(world, sr)
		if !ok {
			continue
		}
		d := spriteDraw{atlas: atlas, src: src, geo: fitTile(src, g.Coord), tint: tint, alpha: 1, remembered: !vis, layer: drawLayerStanding, depth: sr.Depth.Rank()}
		xf, onBody := sys.vehicle.carried(world, e, g.Coord)
		if sr.Depth == rawschema.SpriteDepthDecal || sr.Depth == rawschema.SpriteDepthRemains {
			// 跡はプレイ中に増えるので、視界の外で増えた跡を見せないよう、見えているタイルにだけ描く
			if !vis && world.Components.Remains.Has(e) {
				continue
			}
			d.layer = drawLayerGround
			if onBody {
				d.geo.Concat(xf.geoM())
				d.layer = drawLayerOnVehicle
			}
			draws = append(draws, d)
			continue
		}
		switch sr.Shape {
		case rawschema.Linked:
			// まだ見ていないマスの柵の在りかを板の伸び方で明かさないよう、描けるマスの隣だけをつなぐ
			var ge gc.GridElement
			known := func(n plane.Coord[consts.Tile]) bool {
				if !linked[n] {
					return false
				}
				ge.Coord = n
				_, ok, _ := visTint(&ge)
				return ok
			}
			for _, s := range linkedSpans(g.Coord, known) {
				span := d
				span.src, span.geo = linkedSpanSprite(src, g.Coord, s)
				draws = append(draws, span)
			}
		case rawschema.Inset:
			// 開け閉めで絵が差し替わるので、記憶のマスでも今の開閉で描く。絵と形を揃えるため、開いていれば記憶のマスでも板にする
			if world.Components.Passage.Has(e) && world.Components.Passage.Get(e).Passable {
				d.geo = openInsetGeoM(src.Dx(), src.Dy(), g.Coord, insetConnections(walls, g.Coord))
			}
			draws = append(draws, d)
		case "":
			// 動く物や拾える物は、記憶のマスに描くと今の在りかを見せてしまう
			if !vis {
				continue
			}
			if world.Components.Player.Has(e) {
				d.tint = withSelfMinBrightness(tint)
			}
			if onBody {
				d.geo.Concat(xf.geoM())
			}
			if outlined(world, e) {
				draws = appendOutline(draws, d, world.Resources.Sprites.Silhouette(sr.SpriteSheetName))
			}
			draws = append(draws, d)
		}
	}
	return draws
}

// collectVehicleDecks は各乗り物の車体のマスに、そこに置いた枠の絵を床として敷く。上に設備と人が乗るよう甲板の段で描く
func (sys *RenderSpriteSystem) collectVehicleDecks(world w.World, draws []spriteDraw, view spriteView, visTint tintFunc) []spriteDraw {
	var ge gc.GridElement
	for _, c := range sys.vehicle.deckTiles() {
		if !view.contains(c) {
			continue
		}
		ge.Coord = c
		tint, ok, vis := visTint(&ge)
		if !ok {
			continue
		}
		xf := sys.vehicle.at(c)
		atlas, src, ok := spriteRect(world, &xf.floor)
		if !ok {
			continue
		}
		geo := xf.floorGeoM(src, c)
		alpha := 1.0
		if xf.missing {
			alpha = missingPartAlpha
		}
		draws = append(draws, spriteDraw{atlas: atlas, src: src, geo: geo, tint: tint, alpha: alpha, remembered: !vis, layer: drawLayerVehicle, depth: rawschema.SpriteDepthRug.Rank()})
	}
	return draws
}

// missingPartAlpha は欠けた部品の絵を車体のマスに敷く濃さ。車体がそこにあることだけを見せる
const missingPartAlpha = 0.3

// 足元に落とす影の色の濃さ
const (
	wallShadowAlpha  = 80.0 / 255
	moverShadowAlpha = 120.0 / 255
)

// collectShadows は今見えているマスの、高さのある物の足元と、床に面した壁の南に影を積む。
// 甲板として描く枠は床なので影を落とさず、車体と一緒に回る設備の影は設備と一緒に回す。tiles は描く矩形の中のタイル
func (sys *RenderSpriteSystem) collectShadows(world w.World, draws []spriteDraw, view spriteView, visTint tintFunc, tiles map[plane.Coord[consts.Tile]]ecs.Entity) []spriteDraw {
	visible := func(g *gc.GridElement) bool {
		_, _, v := visTint(g)
		return v
	}
	shadow := func(x, y, sw, sh, alpha float64) spriteDraw {
		return spriteDraw{atlas: whitePixel(), src: whitePixelRect, geo: fitRect(1, 1, x, y, sw, sh), alpha: alpha, layer: drawLayerShadow}
	}
	mq := query.ActiveFilter2[gc.SpriteRender, gc.GridElement](world).Query()
	for mq.Next() {
		e := mq.Entity()
		if !world.Components.TurnBased.Has(e) && !world.Components.Prop.Has(e) {
			continue
		}
		if sys.vehicle.drawsAsDeck(world, e) {
			continue
		}
		sr, g := mq.Get()
		if sr.Depth.Rank() <= rawschema.SpriteDepthRug.Rank() || !view.contains(g.Coord) || !visible(g) {
			continue
		}
		d := shadow(float64(g.X)+0.125, float64(g.Y)+0.5, 0.75, 0.5, moverShadowAlpha)
		if xf, ok := sys.vehicle.carried(world, e, g.Coord); ok {
			d.geo.Concat(xf.geoM())
		}
		draws = append(draws, d)
	}

	wq := query.ActiveFilter4[gc.SpriteRender, gc.GridElement, gc.Passage, gc.Visibility](world).Without(ecs.C[gc.Dead]()).Query()
	for wq.Next() {
		sr, g, passage, visibility := wq.Get()
		if passage.Passable || visibility.SeeThrough || sr.Depth.Rank() <= rawschema.SpriteDepthRug.Rank() {
			continue
		}
		if !view.contains(g.Coord) || !visible(g) {
			continue
		}
		// 見えていない南のマスに影を落とすと、まだ見ていないマスが床だと明かしてしまう
		south := gc.GridElement{Coord: g.Add(consts.South.Delta())}
		below, ok := tiles[south.Coord]
		if _, onDeck := sys.vehicle.tiles[south.Coord]; onDeck {
			continue
		}
		if !ok || !visible(&south) || world.Components.SpriteRender.Get(below).Depth != rawschema.SpriteDepthFloor || isWall(world, below) {
			continue
		}
		draws = append(draws, shadow(float64(g.X), float64(g.Y)+1, 1, 0.5, wallShadowAlpha))
	}
	return draws
}

// collectFog は今見えているマスに、霧の濃さを不透明度にした霧の色の四角を重ねる
func collectFog(draws []spriteDraw, view spriteView, fog sceneFog, visTint tintFunc) []spriteDraw {
	if !fog.enabled {
		return draws
	}
	var ge gc.GridElement
	for y := view.lo.Y; y <= view.hi.Y; y++ {
		for x := view.lo.X; x <= view.hi.X; x++ {
			ge.Coord = plane.Coord[consts.Tile]{X: x, Y: y}
			a := fog.amount(ge.Coord)
			if a <= 0 {
				continue
			}
			if _, _, v := visTint(&ge); !v {
				continue
			}
			draws = append(draws, spriteDraw{atlas: whitePixel(), src: whitePixelRect, geo: fitRect(1, 1, float64(x), float64(y), 1, 1), tint: fog.color, alpha: a, layer: drawLayerFog})
		}
	}
	return draws
}

// isWall は e が見通せず通れない地形か置物かを返す
func isWall(world w.World, e ecs.Entity) bool {
	if !world.Components.Passage.Has(e) || !world.Components.Visibility.Has(e) {
		return false
	}
	return !world.Components.Passage.Get(e).Passable && !world.Components.Visibility.Get(e).SeeThrough
}

// whitePixelRect は whitePixel の矩形
var whitePixelRect = image.Rect(0, 0, 1, 1)

// lumaWeights は色から明るさを取り出す重み
var lumaWeights = [3]float64{0.299, 0.587, 0.114}

// sepiaColorM は色を抜いた明るさを記憶のセピアで染める色行列。乗算色は頂点の色で後から掛かる
var sepiaColorM = func() colorm.ColorM {
	var cm colorm.ColorM
	for i := range 3 {
		for j := range 3 {
			cm.SetElement(i, j, rememberedColor[i]*lumaWeights[j])
		}
	}
	return cm
}()

// emit は並べ終えた描く物を、同じ画像と同じ記憶の印が続く間は頂点をまとめて1回で描く。記憶のマスは色行列でセピアに染める。
// 絵ごとに描くと描画の命令が描く物の数だけ積まれ、まとめられない
func (sys *RenderSpriteSystem) emit(screen *ebiten.Image, view spriteView, draws []spriteDraw) {
	sys.batch(view, draws, func(atlas *ebiten.Image, remembered bool, verts []ebiten.Vertex, inds []uint16) {
		if remembered {
			colorm.DrawTriangles(screen, verts, inds, atlas, sepiaColorM, &colorm.DrawTrianglesOptions{ColorScaleMode: ebiten.ColorScaleModePremultipliedAlpha})
			return
		}
		screen.DrawTriangles(verts, inds, atlas, &ebiten.DrawTrianglesOptions{ColorScaleMode: ebiten.ColorScaleModePremultipliedAlpha})
	})
}

// batch は描く物を画面の頂点にし、画像か記憶の印が変わるか、頂点が maxVertsPerBatch を超える手前で区切って flush へ渡す。
// 頂点の色は乗算色に不透明度を掛けた値にする
func (sys *RenderSpriteSystem) batch(view spriteView, draws []spriteDraw, flush func(atlas *ebiten.Image, remembered bool, verts []ebiten.Vertex, inds []uint16)) {
	var toScreen ebiten.GeoM
	toScreen.Scale(view.tile, view.tile)
	toScreen.Translate(view.ox, view.oy)

	verts, inds := sys.verts[:0], sys.inds[:0]
	var atlas *ebiten.Image
	var remembered bool
	send := func() {
		if len(inds) > 0 {
			flush(atlas, remembered, verts, inds)
		}
		verts, inds = verts[:0], inds[:0]
	}
	for i := range draws {
		d := &draws[i]
		if d.atlas != atlas || d.remembered != remembered || len(verts)+4 > maxVertsPerBatch {
			send()
			atlas, remembered = d.atlas, d.remembered
		}
		geo := d.geo
		geo.Concat(toScreen)
		w, h := float64(d.src.Dx()), float64(d.src.Dy())
		r, g, b, a := float32(d.tint[0]*d.alpha), float32(d.tint[1]*d.alpha), float32(d.tint[2]*d.alpha), float32(d.alpha)
		base := uint16(len(verts))
		for _, p := range [4][2]float64{{0, 0}, {w, 0}, {w, h}, {0, h}} {
			x, y := geo.Apply(p[0], p[1])
			verts = append(verts, ebiten.Vertex{
				DstX: float32(x), DstY: float32(y),
				SrcX: float32(d.src.Min.X) + float32(p[0]), SrcY: float32(d.src.Min.Y) + float32(p[1]),
				ColorR: r, ColorG: g, ColorB: b, ColorA: a,
			})
		}
		inds = append(inds, base, base+1, base+2, base, base+2, base+3)
	}
	send()
	sys.verts, sys.inds = verts, inds
}

// drawAutotileNumbers はデバッグ用に、オートタイルの添字をタイルの左上に出す。オートタイルの絵は名前の末尾に数の添字を持つ
func drawAutotileNumbers(world w.World, screen *ebiten.Image, view spriteView) {
	q := query.ActiveFilter3[gc.SpriteRender, gc.GridElement, gc.Tile](world).Query()
	for q.Next() {
		sr, g, _ := q.Get()
		if !view.contains(g.Coord) {
			continue
		}
		_, n, ok := strings.CutLast(sr.SpriteKey, "_")
		if !ok {
			continue
		}
		if _, err := strconv.Atoi(n); err != nil {
			continue
		}
		x := view.ox + float64(g.X)*view.tile
		y := view.oy + float64(g.Y)*view.tile
		ebitenutil.DebugPrintAt(screen, n, int(x), int(y))
	}
}
