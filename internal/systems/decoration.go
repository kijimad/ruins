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
	"github.com/kijimaD/ruins/internal/engine/plane"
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
// spawn し、RenderSpriteSystem と VisualEffectSystem が描く。

// itemMarkerProximity はマーカーを出すチェビシェフ距離の上限。
// 隣接だけだと真上に来ないと気づけないので、少し離れていても漁る価値のあるマスを見せる。
const itemMarkerProximity = 2

// collectDecorations は状態従属の装飾を描く物の列へ足す。今は収納の印だけを扱い、
// itemMarkerTiles が返すマスのうち視界内のものの右上の角に印を描く
func (sys *RenderSpriteSystem) collectDecorations(world w.World, draws []spriteDraw) []spriteDraw {
	player, err := query.GetPlayerEntity(world)
	if err != nil || !world.Components.GridElement.Has(player) {
		return draws
	}
	pc := world.Components.GridElement.Get(player).Coord
	near := func(c plane.Coord[consts.Tile]) bool {
		return plane.Chebyshev(pc, c) <= itemMarkerProximity
	}
	markers := itemMarkerTiles(world, near)

	// 1枚でも要るときだけ画像を作る。対象が無ければフォントに触れず、UI リソース無しの world でも通る
	var img *ebiten.Image
	for dy := -itemMarkerProximity; dy <= itemMarkerProximity; dy++ {
		for dx := -itemMarkerProximity; dx <= itemMarkerProximity; dx++ {
			c := plane.Coord[consts.Tile]{X: pc.X + consts.Tile(dx), Y: pc.Y + consts.Tile(dy)}
			if !markers[c] || !query.IsInVision(world, pc, c) {
				continue
			}
			if img == nil {
				img = itemMarkerImage(world.Resources.UIResources.Text.SplashFontFace)
				if img.Bounds().Empty() {
					return draws
				}
			}
			src := img.Bounds()
			geo := itemMarkerGeoM(src.Dx(), src.Dy(), c)
			if xf, ok := sys.vehicle.markerAt(c); ok {
				geo.Concat(xf.geoM())
			}
			// 視界内のマスにしか出さないので満照で浮かせる
			draws = append(draws, spriteDraw{atlas: img, src: src, geo: geo, tint: [3]float64{1, 1, 1}, alpha: 1, layer: drawLayerMarker})
		}
	}
	return draws
}

// itemMarkerGeoM は w×h の印の絵を、マス c の右上の角に高さ itemMarkerHeight で写す
func itemMarkerGeoM(w, h int, c plane.Coord[consts.Tile]) ebiten.GeoM {
	fw := itemMarkerHeight * float64(w) / float64(h)
	return fitRect(w, h, float64(c.X)+1-fw, float64(c.Y), fw, itemMarkerHeight)
}

// itemMarkerTiles はマーカーを出すマスを返す。対象は「中身のある収納」か「異なる品種が2つ以上重なったマス」。
// 空の収納には出さず、手に入る物がある合図にそろえる。
// 同種スタックは1スプライトと個数表示で見えて隠れないので出さず、異なる品種が重なって下が隠れたマスだけを指す。
// 品種数はスタック同一性で束ねたスタック数として導出する。within は調べるマスを絞る述語。
func itemMarkerTiles(world w.World, within func(plane.Coord[consts.Tile]) bool) map[plane.Coord[consts.Tile]]bool {
	markers := map[plane.Coord[consts.Tile]]bool{}

	// 拾えるフィールドアイテムをマスごとに集める。Item を持つフィールド物が拾える物
	itemsByTile := map[plane.Coord[consts.Tile]][]ecs.Entity{}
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

// itemMarkerHeight は印の高さ。単位はタイル
const itemMarkerHeight = 0.65

var (
	itemMarkerImg     *ebiten.Image
	itemMarkerImgOnce sync.Once
)

// itemMarkerImage は縁取り済みの記号を1枚の画像へ焼いて返す。text 描画は共有グリフキャッシュを
// 触るので一度だけ行い、以降はこの画像を写して重ねる。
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
