package hud

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
)

// MapGridStyle はチャンク俯瞰グリッドを描くのに地図ごとに変わる値。寸法とフォントを持つ。
// 色と乗り物・ポインタの意匠は地図で揃えるため DrawMapGrid が共通に決め、ここには持たせない。
type MapGridStyle struct {
	OriginX, OriginY int       // グリッド左上のピクセル
	CellPx           int       // 1セルの辺
	MinGlyphPx       int       // セル辺がこれ以上のときセル記号を重ねる。0 なら常に描く。乗り物と現在地の印は閾値によらず常に描く
	GlyphFace        text.Face // セル記号と乗り物に使うフォント
}

// DrawMapGrid はチャンク俯瞰の格子・道・乗り物・現在地ポインタを cv へ描く。ミニマップと全画面図が
// 同じ見た目になるよう描画をここへ一本化する。見出しや凡例のような地図外の chrome は含めない。
func DrawMapGrid(cv uicore.Canvas, view overworld.MacroView, style MapGridStyle) {
	drawGlyph := style.CellPx >= style.MinGlyphPx
	for row := range view.Cells {
		for col, cell := range view.Cells[row] {
			// 未開放チャンクは描かず地を透かしてフォグにする。探索で徐々に開く
			if !cell.Discovered {
				continue
			}
			x := style.OriginX + col*style.CellPx
			y := style.OriginY + row*style.CellPx
			cellColor := theme.OverworldMapUnknownGlyph
			if cell.HasColor {
				cellColor = cell.Color
			}
			cv.FillRect(image.Rect(x, y, x+style.CellPx, y+style.CellPx), cellColor, uicore.RectOptions{})
			if cell.Road.Any() {
				drawMapRoad(cv, x, y, style.CellPx, cell.Road)
			}
			if drawGlyph {
				drawCenteredGlyph(cv, string(cell.Glyph), style.GlyphFace, x, y, style.CellPx, theme.OverworldMapGlyphText)
			}
		}
	}
	// 乗り物のチャンク位置。現在地と重なるものは BuildMacroView が落とすのでここは描くだけ
	for _, c := range view.VehicleCells {
		x := style.OriginX + int(c.X)*style.CellPx
		y := style.OriginY + int(c.Y)*style.CellPx
		drawVehicleMarker(cv, style.GlyphFace, x, y, style.CellPx)
	}
	// 現在地。北を指す針で示す
	if view.PlayerCell != nil {
		cx := float64(style.OriginX + int(view.PlayerCell.X)*style.CellPx + style.CellPx/2)
		cy := float64(style.OriginY + int(view.PlayerCell.Y)*style.CellPx + style.CellPx/2)
		drawPlayerMarker(cv, cx, cy, float64(style.CellPx))
	}
}

// 現在地マーカーの各頂点のセル辺への比。中央から前後の針先までの距離と、中央の半幅
const (
	playerMarkerTip  = 0.42 // 中央から前後の針先までの距離
	playerMarkerHalf = 0.22 // 中央(y=0)の半幅。前後の三角はこの左右2点を共有底辺にする
)

// drawPlayerMarker は現在地を上下対称の二色針で描く。中央で背中合わせの2つの三角を並べ、
// 北を指す針先を金、南をシルバーにする
func drawPlayerMarker(cv uicore.Canvas, cx, cy, cell float64) {
	// 中央原点のローカル頂点。y は下向きなので前方(北)は負
	fwd := [2]float64{0, -cell * playerMarkerTip} // 前方の針先
	back := [2]float64{0, cell * playerMarkerTip} // 後方の針先
	left := [2]float64{-cell * playerMarkerHalf, 0}
	right := [2]float64{cell * playerMarkerHalf, 0}

	at := func(v [2]float64) [2]float32 {
		return [2]float32{float32(cx + v[0]), float32(cy + v[1])}
	}
	cv.FillTriangle(at(fwd), at(left), at(right), theme.OverworldMapMarkerFront)
	cv.FillTriangle(at(back), at(left), at(right), theme.OverworldMapMarkerBack)
}

// DrawMapLegend は記号 glyphs の色・種別名の対応を地図の下へ並べて描く。色見本に格子と同じ記号を重ね、
// 地図上の1文字から凡例を引けるようにする。全画面図の下部 chrome。top は並べ始める y ピクセル。
func DrawMapLegend(cv uicore.Canvas, glyphs []overworld.GlyphInfo, translate func(msgid string) string, face, glyphFace text.Face, top int) {
	const swatch = 14
	x, y := 8, top
	for _, g := range glyphs {
		cv.FillRect(image.Rect(x, y, x+swatch, y+swatch), g.Color, uicore.RectOptions{})
		drawCenteredGlyph(cv, string(g.Label), glyphFace, x, y, swatch, theme.OverworldMapGlyphText)
		cv.DrawText(image.Pt(x+20, y-2), translate(g.Name), face, theme.TextPrimary)
		// 1項目120px幅で並べ、モーダル幅に収まる右端720pxを超えたら次の行へ折り返す
		x += 120
		if x > 720 {
			x, y = 8, y+22
		}
	}
}

// drawMapRoad はチャンクセルを通る道を接続方角ごとに、セル中央から辺の中点へ細い矩形で引く。
// 太さはセル辺の1/5で最低1px。縮小地図でも街道の走りが読める。
func drawMapRoad(cv uicore.Canvas, x, y, cell int, road overworld.RoadDir) {
	t := max(cell/5, 1)
	half := t / 2
	ccx, ccy := x+cell/2, y+cell/2
	// 水平の道は横帯 bandTop..bandTop+t、垂直の道は縦帯 bandLeft..bandLeft+t を共有する。西と東は
	// 中央で重なり、image.Rect の Max 排他で t が奇数でも隙間なく接する。南北も同じ
	bandTop := ccy - half
	bandLeft := ccx - half
	col := theme.OverworldMapRoad
	if road&overworld.RoadW != 0 {
		cv.FillRect(image.Rect(x, bandTop, ccx+half, bandTop+t), col, uicore.RectOptions{})
	}
	if road&overworld.RoadE != 0 {
		cv.FillRect(image.Rect(bandLeft, bandTop, x+cell, bandTop+t), col, uicore.RectOptions{})
	}
	if road&overworld.RoadN != 0 {
		cv.FillRect(image.Rect(bandLeft, y, bandLeft+t, ccy+half), col, uicore.RectOptions{})
	}
	if road&overworld.RoadS != 0 {
		cv.FillRect(image.Rect(bandLeft, bandTop, bandLeft+t, y+cell), col, uicore.RectOptions{})
	}
}

// drawVehicleMarker は乗り物のチャンク位置を IconVehicle で描く。地形色に埋もれないよう暗い縁取りを
// 上下左右へ1pxずらして先に敷いてから本体を重ねる。
func drawVehicleMarker(cv uicore.Canvas, face text.Face, x, y, cell int) {
	for _, off := range [][2]int{{-1, 0}, {1, 0}, {0, -1}, {0, 1}} {
		drawCenteredGlyph(cv, consts.IconVehicle, face, x+off[0], y+off[1], cell, theme.OverworldMapVehicleOutline)
	}
	drawCenteredGlyph(cv, consts.IconVehicle, face, x, y, cell, theme.OverworldMapVehicleMarker)
}
