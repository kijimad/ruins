package overworld

import (
	"image/color"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// マクロ地図の描画モデル。1チャンク=1セルの地形俯瞰を、描画基盤に依らない形で表す。
// 全画面の俯瞰図も HUD の右上地図も、この同じモデルを各自の基盤で描く。ピクセルの描き方は
// 共有せず、どのチャンクに何が立ちマーカーが表示範囲のどこに来るかというモデルだけを共有する。

// MacroMargin は帯の南北へ足す余白チャンク数。北はこの先の地形を先読みし、南は通った地形を見返せる。
// 全画面図も HUD もこの余白ぶん広い表示範囲を描く。
const MacroMargin consts.Chunk = 6

// MacroRange はマクロ地図の表示範囲。左上端の絶対チャンク座標と、表示範囲の列数・行数をチャンク単位で持つ。
type MacroRange struct {
	OriginX consts.Chunk // 表示範囲の左端の絶対チャンク列
	OriginY consts.Chunk // 表示範囲の上端の絶対チャンク行
	Cols    consts.Chunk // 表示範囲の列数。帯の Cols と同じ有界幅
	Rows    consts.Chunk // 表示範囲の行数
}

// FullBandRange は帯全体を覆う表示範囲を帯のプリミティブから組む。南北へ MacroMargin ぶん広げ、
// この先の地形を先読みできる。全画面の地形俯瞰図が使う。北は -Y なので北端は -northIndex。
func FullBandRange(northIndex, cols, rows consts.Chunk) MacroRange {
	return MacroRange{
		OriginX: 0,
		OriginY: -northIndex - MacroMargin,
		Cols:    max(cols, 1),
		Rows:    rows + 2*MacroMargin,
	}
}

// PlayerCenteredRange はプレイヤーの絶対チャンク行を中心に、南北へ radius チャンクぶんの表示範囲を組む。
// 横は帯全体を見せる。地図がプレイヤーを中心に南北を切り出すために使う。
func PlayerCenteredRange(centerRow, cols consts.Chunk, radius int) MacroRange {
	return MacroRange{
		OriginX: 0,
		OriginY: centerRow - consts.Chunk(radius),
		Cols:    max(cols, 1),
		Rows:    consts.Chunk(2*radius + 1),
	}
}

// MacroCell は表示範囲内1チャンクの表示情報。種別文字と、探索で開放済みかを持つ。色は文字から引く。
type MacroCell struct {
	Glyph      rune
	Color      color.RGBA // 記号の色
	HasColor   bool       // 記号の色が mapGlyphs にあったか
	Discovered bool       // このチャンクが探索で開放済みか。未開放は伏せてフォグにする
	Road       RoadDir    // このチャンクを通る道の接続方角。0 なら道なし。線分描画でセル中央から辺へ引く
}

// MacroView はマクロ地図の描画モデル。表示範囲内のチャンク格子と、マーカーの表示範囲ローカル座標を持つ。
type MacroView struct {
	Cells        [][]MacroCell               // [row][col] の種別文字格子
	PlayerCell   *plane.Coord[consts.Chunk]  // 表示範囲ローカル (列,行)。nil ならプレイヤーは表示範囲外か不在
	VehicleCells []plane.Coord[consts.Chunk] // 表示範囲ローカルの乗り物位置。表示範囲内のものだけ
}

// BuildMacroView は帯のプリミティブとプレイヤー・乗り物のタイル座標から、指定表示範囲の描画モデルを組む。
// chunkPlace を表示範囲の全チャンクへ適用し、マーカーはタイル座標をチャンク寸法で割って表示範囲ローカルへ移す。
// northIndex は帯ローカルなタイル座標を絶対チャンク行へ移すのに使う。X は有界なので列は割るだけ。
// discovered は開放済みチャンクの集合で、絶対チャンク座標をキーにする。含まれるチャンクだけを開放し、
// 残りはフォグで伏せる。nil や空集合は「まだ何も開放していない」を表す。Go の nil マップ読み取りは
// 安全に false を返すので、nil でも全チャンクがフォグになる。
func BuildMacroView(
	raws rawschema.Raws,
	runSeed uint64,
	northIndex, spawnRow consts.Chunk,
	chunkW, chunkH consts.Tile,
	area MacroRange,
	playerTile plane.Coord[consts.Tile],
	hasPlayer bool,
	vehicleTiles []plane.Coord[consts.Tile],
	discovered map[plane.Coord[consts.Chunk]]bool,
	wa gc.WideAreaParams,
) MacroView {
	cols := max(area.Cols, 1)
	rows := max(area.Rows, 1)

	// 道の接続方角を表示範囲で先に算出する。種別記号と同じく生成を伴わない純関数。
	// chunkPlace/道の有界カウントは帯の列数で、表示範囲の Cols がそれに相当する
	roads := buildRoadOverlay(raws, runSeed, area, cols, spawnRow, wa)

	colorOf := glyphColorMap(raws)
	cat := zoneCatalogFrom(raws)

	cells := make([][]MacroCell, rows)
	for cy := range rows {
		cells[cy] = make([]MacroCell, cols)
		for i := range cols {
			c := plane.Coord[consts.Chunk]{X: area.OriginX + i, Y: area.OriginY + cy}
			glyph := chunkPlace(raws, cat, runSeed, c, cols, spawnRow, wa)
			col, hasCol := colorOf[glyph]
			cells[cy][i] = MacroCell{
				Glyph:      glyph,
				Color:      col,
				HasColor:   hasCol,
				Discovered: discovered[c],
				Road:       roads[c],
			}
		}
	}

	toCell := func(t plane.Coord[consts.Tile]) (plane.Coord[consts.Chunk], bool) {
		return macroCellOf(t, northIndex, chunkW, chunkH, area)
	}

	view := MacroView{Cells: cells}
	if hasPlayer {
		if pc, ok := toCell(playerTile); ok {
			view.PlayerCell = &pc
		}
	}
	// 現在地と重なる乗り物は描かない。プレイヤーの向きポインタと被って見づらくなるため、
	// 同じセルではポインタだけを見せる
	for _, ct := range vehicleTiles {
		if cc, ok := toCell(ct); ok && (view.PlayerCell == nil || cc != *view.PlayerCell) {
			view.VehicleCells = append(view.VehicleCells, cc)
		}
	}
	return view
}

// macroCellOf は帯ローカルなタイル座標 t を、表示範囲 area のローカルのチャンクセルへ移す。表示範囲外なら false を返す
func macroCellOf(t plane.Coord[consts.Tile], northIndex consts.Chunk, chunkW, chunkH consts.Tile, area MacroRange) (plane.Coord[consts.Chunk], bool) {
	col := consts.Chunk(int(t.X)/int(chunkW)) - area.OriginX
	row := consts.Chunk(int(t.Y)/int(chunkH)) - northIndex - area.OriginY
	if col >= 0 && col < max(area.Cols, 1) && row >= 0 && row < max(area.Rows, 1) {
		return plane.Coord[consts.Chunk]{X: col, Y: row}, true
	}
	return plane.Coord[consts.Chunk]{}, false
}

// NestMark は俯瞰図に出す巣の、スポナーのタイルと巣として建てた施設の id
type NestMark struct {
	Tile     plane.Coord[consts.Tile]
	Facility rawschema.FacilityId
}

// MarkNests はスポナーのあるチャンクを、巣として建てる施設の記号にして開放する。巣は帯ができた後に現れるので、位置から決める記号の格子には出ない
func (v *MacroView) MarkNests(raws rawschema.Raws, northIndex consts.Chunk, chunkW, chunkH consts.Tile, area MacroRange, nests []NestMark) {
	for _, n := range nests {
		g, ok := glyphByID(raws, rawschema.MapGlyphId(n.Facility))
		if !ok {
			continue
		}
		c, ok := macroCellOf(n.Tile, northIndex, chunkW, chunkH, area)
		if !ok {
			continue
		}
		cell := &v.Cells[c.Y][c.X]
		cell.Glyph, cell.Color, cell.HasColor, cell.Discovered = g.Label, g.Color, true, true
	}
}

// Legend は表示範囲の開放済みのチャンクに出ている記号を、凡例の順に返す。未開放のチャンクの記号は伏せる
func (v MacroView) Legend(raws rawschema.Raws) []GlyphInfo {
	seen := map[rune]bool{}
	for _, row := range v.Cells {
		for _, c := range row {
			if c.Discovered {
				seen[c.Glyph] = true
			}
		}
	}
	var out []GlyphInfo
	for _, g := range LegendGlyphs(raws) {
		if seen[g.Label] {
			out = append(out, g)
		}
	}
	return out
}
