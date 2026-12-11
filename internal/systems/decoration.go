package systems

import (
	"image"
	"slices"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	text "github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/kijimaD/ruins/internal/colors"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/geometry"
	"github.com/kijimaD/ruins/internal/render3d"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// decorationMarkerColor は地面に置く印の色
var decorationMarkerColor = colors.Green3

// 状態従属・視点相対のヒントはここで毎フレーム導出して描く。プレイヤーの移動で出没するので
// エンティティ化すると生成削除が絶えず視点状態が ECS に漏れるため、導出のまま扱う。イベントで生じて
// 残す装飾は血痕・破片・撃破エフェクトのように SpriteRender と GridElement を持つエンティティを
// spawn し、collectBillboards と VisualEffectSystem が描く。

// itemMarkerProximity はマーカーを出すチェビシェフ距離の上限。
// 隣接だけだと真上に来ないと気づけないので、少し離れていても漁る価値のあるマスを見せる。
const itemMarkerProximity = 2

// collectDecorations は状態従属の装飾クアッドを quads へ足す。今は収納マーカーだけを扱い、
// itemMarkerTiles が返すマスのうち視界内のものへマーカーのビルボードを立てる。
func (sys *Render3DSystem) collectDecorations(world w.World, quads []r3quad, projector render3d.Projector) []r3quad {
	player, err := query.GetPlayerEntity(world)
	if err != nil || !world.Components.GridElement.Has(player) {
		return quads
	}
	pc := world.Components.GridElement.Get(player).Coord
	near := func(c consts.Coord[consts.Tile]) bool {
		return geometry.ChebyshevDistance(pc, c) <= itemMarkerProximity
	}
	markers := itemMarkerTiles(world, near)

	// 1枚でも要るときだけ画像を焼く。対象が無ければフォントに触れず、UI リソース無しの world でも通る
	var img *ebiten.Image
	var iw, ih int
	for dy := -itemMarkerProximity; dy <= itemMarkerProximity; dy++ {
		for dx := -itemMarkerProximity; dx <= itemMarkerProximity; dx++ {
			c := consts.Coord[consts.Tile]{X: pc.X + consts.Tile(dx), Y: pc.Y + consts.Tile(dy)}
			if !markers[c] {
				continue
			}
			if !query.IsInVision(world, pc, c) {
				continue
			}
			if img == nil {
				img = itemMarkerImage(world.Resources.UIResources.Text.SplashFontFace)
				iw, ih = img.Bounds().Dx(), img.Bounds().Dy()
				if iw == 0 || ih == 0 {
					return quads
				}
			}
			// 視界内のマスにしか出さないので満照 tint で浮かせる
			height := render3d.BillboardHeight * itemMarkerHeightRatio
			quads = sys.appendTileBillboard(world, quads, projector, c, img, iw, ih, height, [3]float64{1, 1, 1})
		}
	}
	return quads
}

// itemMarkerTiles はマーカーを出すマスを返す。対象は「中身のある収納」か「異なる品種が2つ以上重なったマス」。
// 空の収納には出さず、手に入る物がある合図にそろえる。
// 同種スタックは1スプライトと個数表示で見えて隠れないので出さず、異なる品種が重なって下が隠れたマスだけを指す。
// 品種数はスタック同一性で束ねたスタック数として導出する。within は調べるマスを絞る述語。
func itemMarkerTiles(world w.World, within func(consts.Coord[consts.Tile]) bool) map[consts.Coord[consts.Tile]]bool {
	markers := map[consts.Coord[consts.Tile]]bool{}

	// 拾えるフィールドアイテムをマスごとに集める。Item を持つフィールド物が拾える物
	itemsByTile := map[consts.Coord[consts.Tile]][]ecs.Entity{}
	itemQuery := query.ActiveFilter2[gc.LocationOnField, gc.GridElement](world).With(ecs.C[gc.Item]()).Query()
	for itemQuery.Next() {
		e := itemQuery.Entity()
		c := world.Components.GridElement.Get(e).Coord
		if within(c) {
			itemsByTile[c] = append(itemsByTile[c], e)
		}
	}
	for c, items := range itemsByTile {
		if len(query.GroupStacks(world, items)) >= 2 {
			markers[c] = true
		}
	}

	stQuery := query.ActiveFilter2[gc.Interactable, gc.GridElement](world).Query()
	for stQuery.Next() {
		e := stQuery.Entity()
		c := world.Components.GridElement.Get(e).Coord
		if !within(c) {
			continue
		}
		if !slices.Contains(world.Components.Interactable.Get(e).Interactions, gc.InteractionStorage) {
			continue
		}
		if query.HasStorageItems(world, e) {
			markers[c] = true
		}
	}
	return markers
}

// itemMarkerGlyph はマーカーに出す汎用記号。中身や重なりがあることの合図。
const itemMarkerGlyph = "!"

// itemMarkerHeightRatio はマーカー高をビルボード高の何割にするか。奥行きやズームで見かけの比率を保つ。
const itemMarkerHeightRatio = 0.65

var (
	itemMarkerImg     *ebiten.Image
	itemMarkerImgOnce sync.Once
)

// itemMarkerImage は縁取り済みの記号を1枚の画像へ焼いて返す。text 描画は共有グリフキャッシュを
// 触るので一度だけ行い、以降はこの画像を拡大して重ねる。
func itemMarkerImage(face text.Face) *ebiten.Image {
	itemMarkerImgOnce.Do(func() {
		gw, gh := uicore.MeasureText(itemMarkerGlyph, face)
		// 細い記号でも太く見えるよう縁取りを太めに敷く
		const outline = 3
		const pad = outline + 1
		// 緑のアイテムとも黒縁で分離される蛍光緑にして目立たせる
		markerColor := decorationMarkerColor
		img := ebiten.NewImage(gw+pad*2, gh+pad*2)
		cv := uicore.NewEbitenCanvas(img)
		for dy := -outline; dy <= outline; dy++ {
			for dx := -outline; dx <= outline; dx++ {
				if dx == 0 && dy == 0 {
					continue
				}
				cv.DrawText(image.Pt(pad+dx, pad+dy), itemMarkerGlyph, face, theme.HUDTextOutline)
			}
		}
		cv.DrawText(image.Pt(pad, pad), itemMarkerGlyph, face, markerColor)
		itemMarkerImg = img
	})
	return itemMarkerImg
}

// appendTileBillboard はマスのビルボード右上隅を基準に、画像1枚をカメラ正面の板として quads へ足す。
// ワールド空間の板なので emit の深度ソートで手前の壁に隠れる。height はビルボード高に対する実寸で、
// 投影後の見かけの大きさは奥行きやズームに追従する。col は乗算 tint。導出系の装飾はこの幾何を共有する。
func (sys *Render3DSystem) appendTileBillboard(world w.World, quads []r3quad, projector render3d.Projector, c consts.Coord[consts.Tile], img *ebiten.Image, iw, ih int, height float64, col [3]float64) []r3quad {
	// collectBillboards と同じ幾何でビルボード右上隅の world 座標を組む
	const bw = 0.45
	right := projector.Right()
	up := render3d.At(0, 1, 0)
	// 車体の設備の上の印は、設備と一緒に回した位置に立てる。落ちている物の印は物と同じく回さない
	bx, bz := float64(c.X)+0.5, float64(c.Y)+0.5
	if xf, ok := sys.bodyXf[c]; ok {
		if f, has := query.FacilityAt(world, c); has && movesWithBody(world, f) {
			bx, bz = xf.apply(bx, bz)
		}
	}
	corner := render3d.Add(
		render3d.Add(render3d.At(bx, 0, bz), render3d.Scale(right, bw)),
		render3d.At(0, render3d.BillboardHeight, 0),
	)
	fw := height * float64(iw) / float64(ih)
	tr := corner
	tl := render3d.Add(corner, render3d.Scale(right, -fw))
	br := render3d.Add(corner, render3d.Scale(up, -height))
	bl := render3d.Add(tl, render3d.Scale(up, -height))
	sys.addQuad(&quads, tl, tr, br, bl, img, 0, 0, float64(iw), float64(ih), col)
	return quads
}
