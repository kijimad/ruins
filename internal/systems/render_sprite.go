package systems

import (
	"cmp"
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
	// cube は地上のキューブの描き方。物を置く位置をここに聞く
	cube cubeView
}

// String は schedule.Drawer を満たす
func (sys *RenderSpriteSystem) String() string { return "RenderSpriteSystem" }

// 描く段。段の小さい順に描き、同じ段は SpriteRender.Depth の順に描く
const (
	drawLayerGround = iota + 1
	drawLayerVehicle
	drawLayerOnVehicle
	drawLayerShadow
	drawLayerStanding
	drawLayerFog
	drawLayerMarker
)

// spriteDraw は描く絵1枚。geo は絵の画素をタイル座標へ写し、画面への変換は描くときに spriteView が足す
type spriteDraw struct {
	img        *ebiten.Image
	geo        ebiten.GeoM
	tint       [3]float64
	alpha      float64
	remembered bool
	layer      int
	depth      int
}

// spriteView はタイル座標を画面へ写す変換。タイル (0,0) の北西の角が来る画面の位置と、1タイルの画面上の幅を持つ。
// lo と hi は描くタイルの矩形で、両端を含む
type spriteView struct {
	ox, oy float64
	tile   float64
	lo, hi plane.Coord[consts.Tile]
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

// Draw は schedule.Drawer を満たす。世界を screen へ描く
func (sys *RenderSpriteSystem) Draw(world w.World, screen *ebiten.Image) error {
	view, draws, err := sys.buildScene(world)
	if err != nil {
		return err
	}
	emitSprites(screen, view, draws)
	if world.Resources.Config.ShowMapDebug {
		drawAutotileNumbers(world, screen, view)
	}
	return nil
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
	walls := tallTileSet(world, view)

	draws := sys.draws[:0]
	draws = sys.collectTiles(world, draws, view, visTint)
	sys.cube.update(world)
	draws = sys.collectObjects(world, draws, view, visTint, walls, linkedAt(world))
	draws = sys.collectCubeDecks(world, draws, view, visTint)
	draws = collectShadows(world, draws, view, visTint)
	draws = collectFog(draws, view, fog, visTint)
	draws = sys.collectDecorations(world, draws)
	sortDraws(draws)
	sys.draws = draws
	return view, draws, nil
}

// sortDraws は描く物を段の順に、同じ段は SpriteRender.Depth の順に並べる。同じ段と Depth の物は積んだ順を保つ
func sortDraws(draws []spriteDraw) {
	slices.SortStableFunc(draws, func(a, b spriteDraw) int {
		return cmp.Or(cmp.Compare(a.layer, b.layer), cmp.Compare(a.depth, b.depth))
	})
}

// fitRect は w×h の絵をタイル座標の矩形へ写す。矩形は北西の角 (x, y) と幅 sw・高さ sh で表す
func fitRect(w, h int, x, y, sw, sh float64) ebiten.GeoM {
	var g ebiten.GeoM
	g.Scale(sw/float64(w), sh/float64(h))
	g.Translate(x, y)
	return g
}

// fitTile は絵をタイル c の1マスへ写す
func fitTile(img *ebiten.Image, c plane.Coord[consts.Tile]) ebiten.GeoM {
	b := img.Bounds()
	return fitRect(b.Dx(), b.Dy(), float64(c.X), float64(c.Y), 1, 1)
}

// spriteImage は SpriteRender の絵を返す。引けなければ nil
func spriteImage(world w.World, sr *gc.SpriteRender) *ebiten.Image {
	if sr == nil {
		return nil
	}
	return world.Resources.Sprites.Image(sr)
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
		img := spriteImage(world, sr)
		if img == nil {
			continue
		}
		draws = append(draws, spriteDraw{img: img, geo: fitTile(img, g.Coord), tint: tint, alpha: 1, remembered: !vis, layer: drawLayerGround, depth: sr.Depth.Rank()})
		draws = snow.add(draws, world, e, g.Coord, tint, !vis)
	}
	return draws
}

// tallTileSet は描く矩形の中で、描画の段が高さのあるもの taller のタイルの座標を集める。扉がつながる壁を探すのに使う
func tallTileSet(world w.World, view spriteView) map[plane.Coord[consts.Tile]]bool {
	walls := map[plane.Coord[consts.Tile]]bool{}
	q := query.ActiveFilter2[gc.GridElement, gc.SpriteRender](world).With(ecs.C[gc.Tile]()).Query()
	for q.Next() {
		g, sr := q.Get()
		if sr.Depth == rawschema.SpriteDepthTaller && view.contains(g.Coord) {
			walls[g.Coord] = true
		}
	}
	return walls
}

// collectObjects はタイル以外の物を SpriteRender.Shape の形で積む。
// 動かない仕切りの inset と linked と、地面に寝かせる flat は記憶のマスにも描き、それ以外は今見えているマスにだけ描く
func (sys *RenderSpriteSystem) collectObjects(world w.World, draws []spriteDraw, view spriteView, visTint tintFunc, walls, linked map[plane.Coord[consts.Tile]]bool) []spriteDraw {
	q := query.ActiveFilter2[gc.SpriteRender, gc.GridElement](world).Without(ecs.C[gc.Tile]()).Query()
	for q.Next() {
		e := q.Entity()
		if sys.cube.drawsAsDeck(world, e) {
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
		img := spriteImage(world, sr)
		if img == nil {
			continue
		}
		d := spriteDraw{img: img, geo: fitTile(img, g.Coord), tint: tint, alpha: 1, remembered: !vis, layer: drawLayerStanding, depth: sr.Depth.Rank()}
		xf, onBody := sys.cube.carried(world, e, g.Coord)
		switch sr.Shape {
		case rawschema.Flat:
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
		case rawschema.Linked:
			// まだ見ていないマスの柵の在りかを板の伸び方で明かさないよう、描けるマスの隣だけをつなぐ
			known := func(n plane.Coord[consts.Tile]) bool {
				if !linked[n] {
					return false
				}
				_, ok, _ := visTint(&gc.GridElement{Coord: n})
				return ok
			}
			for _, s := range linkedSpans(g.Coord, known) {
				span := d
				span.img, span.geo = linkedSpanSprite(img, g.Coord, s)
				draws = append(draws, span)
			}
		case rawschema.Inset:
			// 視界の外の開け閉めを見せないよう、記憶のマスでは閉じた形にする
			if vis && world.Components.Passage.Has(e) && world.Components.Passage.Get(e).Passable {
				b := img.Bounds()
				d.geo = openInsetGeoM(b.Dx(), b.Dy(), g.Coord, insetConnections(walls, g.Coord))
			}
			draws = append(draws, d)
		case "", rawschema.Facing:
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
			draws = append(draws, d)
		}
	}
	return draws
}

// collectCubeDecks は各キューブの車体のマスに、そこに置いた枠の絵を床として敷く。上に設備と人が乗るよう甲板の段で描く
func (sys *RenderSpriteSystem) collectCubeDecks(world w.World, draws []spriteDraw, view spriteView, visTint tintFunc) []spriteDraw {
	var ge gc.GridElement
	for _, c := range sys.cube.deckTiles() {
		if !view.contains(c) {
			continue
		}
		ge.Coord = c
		tint, ok, vis := visTint(&ge)
		if !ok {
			continue
		}
		xf := sys.cube.at(c)
		img := spriteImage(world, &xf.floor)
		if img == nil {
			continue
		}
		geo := fitTile(img, c)
		geo.Concat(xf.geoM())
		draws = append(draws, spriteDraw{img: img, geo: geo, tint: tint, alpha: 1, remembered: !vis, layer: drawLayerVehicle, depth: rawschema.SpriteDepthRug.Rank()})
	}
	return draws
}

// 足元に落とす影の色の濃さ
const (
	wallShadowAlpha  = 80.0 / 255
	moverShadowAlpha = 120.0 / 255
)

// collectShadows は今見えているマスの、高さのある物の足元と、床に面した壁の南に影を積む
func collectShadows(world w.World, draws []spriteDraw, view spriteView, visTint tintFunc) []spriteDraw {
	visible := func(g *gc.GridElement) bool {
		_, _, v := visTint(g)
		return v
	}
	shadow := func(x, y, sw, sh, alpha float64) spriteDraw {
		return spriteDraw{img: whitePixel(), geo: fitRect(1, 1, x, y, sw, sh), alpha: alpha, layer: drawLayerShadow}
	}
	mq := query.ActiveFilter2[gc.SpriteRender, gc.GridElement](world).Query()
	for mq.Next() {
		e := mq.Entity()
		if !world.Components.TurnBased.Has(e) && !world.Components.Prop.Has(e) {
			continue
		}
		sr, g := mq.Get()
		if sr.Depth.Rank() <= rawschema.SpriteDepthRug.Rank() || !view.contains(g.Coord) || !visible(g) {
			continue
		}
		draws = append(draws, shadow(float64(g.X)+0.125, float64(g.Y)+0.5, 0.75, 0.5, moverShadowAlpha))
	}

	floors := map[plane.Coord[consts.Tile]]ecs.Entity{}
	tq := query.ActiveFilter3[gc.GridElement, gc.SpriteRender, gc.Tile](world).Query()
	for tq.Next() {
		g := world.Components.GridElement.Get(tq.Entity())
		if view.contains(g.Coord) {
			floors[g.Coord] = tq.Entity()
		}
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
		below, ok := floors[g.Add(consts.South.Delta())]
		if !ok || world.Components.SpriteRender.Get(below).Depth != rawschema.SpriteDepthFloor || isWall(world, below) {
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
			draws = append(draws, spriteDraw{img: whitePixel(), geo: fitRect(1, 1, float64(x), float64(y), 1, 1), tint: fog.color, alpha: a, layer: drawLayerFog})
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

// lumaWeights は色から明るさを取り出す重み
var lumaWeights = [3]float64{0.299, 0.587, 0.114}

// sepiaColorM は乗算色 tint を掛けた色から明るさを取り出し、記憶のセピアで染める色行列を返す
func sepiaColorM(tint [3]float64, alpha float64) colorm.ColorM {
	var cm colorm.ColorM
	for i := range 3 {
		for j := range 3 {
			cm.SetElement(i, j, rememberedColor[i]*lumaWeights[j]*tint[j])
		}
	}
	cm.SetElement(3, 3, alpha)
	return cm
}

// emitSprites は並べ終えた描く物を順に screen へ描く。記憶のマスは色行列でセピアに染め、それ以外は乗算色を掛ける
func emitSprites(screen *ebiten.Image, view spriteView, draws []spriteDraw) {
	var toScreen ebiten.GeoM
	toScreen.Scale(view.tile, view.tile)
	toScreen.Translate(view.ox, view.oy)
	op := &ebiten.DrawImageOptions{}
	for i := range draws {
		d := &draws[i]
		geo := d.geo
		geo.Concat(toScreen)
		if d.remembered {
			colorm.DrawImage(screen, d.img, sepiaColorM(d.tint, d.alpha), &colorm.DrawImageOptions{GeoM: geo})
			continue
		}
		op.GeoM = geo
		op.ColorScale.Reset()
		op.ColorScale.Scale(float32(d.tint[0]), float32(d.tint[1]), float32(d.tint[2]), 1)
		op.ColorScale.ScaleAlpha(float32(d.alpha))
		screen.DrawImage(d.img, op)
	}
}

// drawAutotileNumbers はデバッグ用に、オートタイルの添字をタイルの左上に出す。オートタイルの絵は名前の末尾に数の添字を持つ
func drawAutotileNumbers(world w.World, screen *ebiten.Image, view spriteView) {
	q := query.ActiveFilter3[gc.SpriteRender, gc.GridElement, gc.Tile](world).Query()
	for q.Next() {
		sr, g, _ := q.Get()
		if sr.SpriteSheetName != "tile" || !view.contains(g.Coord) {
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
