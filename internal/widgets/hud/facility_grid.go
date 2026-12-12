package hud

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	theme "github.com/kijimaD/ruins/internal/widgets/theme"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
)

// FacilityCellKind は設備グリッドの1マスの見た目の種別。装着可否と下地色を分ける。
type FacilityCellKind int

// 設備グリッドのマス種別。装着可否と下地色を分ける
const (
	FacilityCellEmpty   FacilityCellKind = iota // 空き。装着できる
	FacilityCellUsed                            // 設備が装着されている
	FacilityCellBlocked                         // 壁や障害物。装着できない
	FacilityCellAddable                         // 車体の外の隣。枠を置き足せる
	FacilityCellOutside                         // 車体の外。何もできない
)

// FacilityCell は設備グリッドの1マス。下地の種別と、重ねるスプライトを持つ。
type FacilityCell struct {
	Kind FacilityCellKind
	Icon *ebiten.Image // 設備のスプライト。無ければ nil
}

// FacilityGridView は設備画面の描画に要る値。車体の各マスとカーソル、選択マスの説明を持つ。
// ドメインの判定は呼び出し側が済ませ、ここは見た目だけを受け取る。
type FacilityGridView struct {
	Cols, Rows           int
	Cells                []FacilityCell // 行優先で Cols*Rows 個
	CursorCol, CursorRow int
	Title                string
	Content              string // カーソルのマスの内容名
	Footer               string // 共通の操作説明
}

// 設備グリッドの寸法。1マスの辺と、下端から情報行を持ち上げる量
const (
	facilityGridCellPx      = 44 // 1マスの辺
	facilityContentBottomPx = 52 // 選択マスの内容名を下端から上げる量
	facilityFooterBottomPx  = 28 // 操作説明を下端から上げる量
)

// DrawFacilityGrid は設備画面のパネル・グリッド・カーソル・説明を cv へ描く。画面側は view を組んで渡すだけで、
// uicore の組み立てはここへ閉じる。
func DrawFacilityGrid(cv uicore.Canvas, rect image.Rectangle, face text.Face, view FacilityGridView) {
	Chrome{}.Panel(cv, rect)
	cv.DrawText(image.Pt(rect.Min.X+16, rect.Min.Y+12), view.Title, face, theme.TextPrimary)

	gridW := view.Cols * facilityGridCellPx
	gridH := view.Rows * facilityGridCellPx
	originX := rect.Min.X + (rect.Dx()-gridW)/2
	originY := rect.Min.Y + (rect.Dy()-gridH)/2
	for row := range view.Rows {
		for col := range view.Cols {
			cell := view.Cells[row*view.Cols+col]
			r := image.Rect(originX+col*facilityGridCellPx, originY+row*facilityGridCellPx,
				originX+(col+1)*facilityGridCellPx, originY+(row+1)*facilityGridCellPx)
			cv.FillRect(r.Inset(2), facilityCellColor(cell.Kind), uicore.RectOptions{Radius: 3})
			if cell.Icon != nil {
				cv.DrawImageRect(r.Inset(6), cell.Icon)
			}
			if col == view.CursorCol && row == view.CursorRow {
				cv.StrokeRect(r.Inset(1), 2, theme.HUDSlotSelectedBorder, uicore.RectOptions{Radius: 4})
			}
		}
	}

	cv.DrawText(image.Pt(rect.Min.X+16, rect.Max.Y-facilityContentBottomPx), view.Content, face, theme.TextPrimary)
	cv.DrawText(image.Pt(rect.Min.X+16, rect.Max.Y-facilityFooterBottomPx), view.Footer, face, theme.TextDisabled)
}

// facilityCellColor はマス種別ごとの下地色を返す
func facilityCellColor(kind FacilityCellKind) color.Color {
	switch kind {
	case FacilityCellUsed:
		return theme.StatusSuccess
	case FacilityCellBlocked:
		return theme.HUDGaugeBg
	case FacilityCellAddable:
		return theme.WindowActionBg
	case FacilityCellOutside:
		return theme.PanelBackground
	default:
		return theme.ListSelectedBg
	}
}
