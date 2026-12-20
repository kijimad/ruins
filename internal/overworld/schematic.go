package overworld

import (
	"cmp"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/kijimaD/ruins/internal/colors"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// チャンクマップ表記は、1チャンク=1建物という縮尺に合わせ、各チャンクを「そこが何の種別の
// 場所か」の1文字で表す俯瞰図。1チャンク=1記号で場所の種別を示す。生成は (runSeed, 座標) の
// 純関数なので、ECS のタイルを生成せず種別だけを算出できる。

// GlyphInfo は種別マップ上の1文字表記と、凡例に出す名前と色。記号・名前・色を1レコードに同梱し、
// UI 側が記号ごとに別の色表を持って二重定義でずれるのを防ぐ。UI の着色や凡例に使う。
type GlyphInfo struct {
	Label rune
	Name  string
	Color color.RGBA
}

// 俯瞰図の記号は尺度の違う2層の語彙でできている。両者は対等な兄弟ではなく、市街地以外の粗い層と
// 市街地の中の細かい層という入れ子の関係にある。地図はチャンクの種別に応じてどちらかの記号を1つ選ぶ。
//   - チャンク尺度。市街地以外のチャンクを1記号で表す。集落とランドマークは raw の行の id を記号の id に使い、
//     持ち主の行を持たない荒れ地は、記号の行の chunk が指す。地図の表示専用で、生成には関与しない。
//   - 施設 id: 建物尺度。市街地チャンクの中の1建物の種別。住宅・商店・診療所など。表示だけでなく
//     市街地生成の重み抽選にも使う。
// 地図は市街地チャンクを施設 id の記号で、それ以外をチャンク尺度の記号で描く。凡例 LegendGlyphs は
// チャンク尺度に続けて建物尺度を並べ、2層を1つの表にする。

// placeUnknownGlyph は mapGlyphs に記号が無いときの保険の記号。
const placeUnknownGlyph rune = '?'

// toGlyphInfo は mapGlyphs 行を GlyphInfo へ変換する。
func toGlyphInfo(mg rawschema.MapGlyph) GlyphInfo {
	label, _ := utf8.DecodeRuneInString(mg.Glyph)
	return GlyphInfo{Label: label, Name: mg.Name, Color: colors.MustPaletteColor(string(mg.Color))}
}

// glyphByID は種別 id から地図記号を引く。
func glyphByID(raws rawschema.Raws, id rawschema.MapGlyphId) (GlyphInfo, bool) {
	mg, ok := raw.GetMapGlyph(raws, id)
	if !ok {
		return GlyphInfo{}, false
	}
	return toGlyphInfo(mg), true
}

// LegendGlyphs は俯瞰図の全記号を凡例順に返す。
func LegendGlyphs(raws rawschema.Raws) []GlyphInfo {
	mgs := raw.PtrSlice(raws.MapGlyphs)
	sorted := make([]rawschema.MapGlyph, len(mgs))
	copy(sorted, mgs)
	slices.SortStableFunc(sorted, func(a, b rawschema.MapGlyph) int { return cmp.Compare(a.Order, b.Order) })
	out := make([]GlyphInfo, 0, len(sorted))
	for _, mg := range sorted {
		out = append(out, toGlyphInfo(mg))
	}
	return out
}

// glyphColorMap は記号 rune から色への表を返す。
func glyphColorMap(raws rawschema.Raws) map[rune]color.RGBA {
	glyphs := LegendGlyphs(raws)
	table := make(map[rune]color.RGBA, len(glyphs))
	for _, g := range glyphs {
		table[g.Label] = g.Color
	}
	return table
}

// chunkType は1チャンクの場所の種別。全チャンクがいずれか1つに分類され、暗黙の既定を持たない。
// 特徴的な地物が当たらないチャンクは消極的な「残り」でなく、明示的に荒れ地に分類される。
// 実体は文字列。%v やログで数値でなく種別名が出て、デバッグで読みやすい。専用の String は要らない。
type chunkType string

const (
	chunkWasteland  chunkType = "wasteland"  // 荒れ地。特徴的な地物が無い開けた地形
	chunkSettlement chunkType = "settlement" // 集落。民家・農家
	chunkRoad       chunkType = "road"       // 道。区域・集落・墜落現場をつなぐ道が通り、他の地物を置かない
	chunkUrban      chunkType = "urban"      // 市街地。建物チャンク
	chunkLandmark   chunkType = "landmark"   // 自然の点在ランドマーク
	chunkCrashSite  chunkType = "crash_site" // 宇宙船が墜落した開始の現場
)

// chunkTypeAt は c の種別を返す純関数。全チャンクを漏れなく分類し、当たる地物が無ければ明示的に
// 荒れ地を返す。優先度は墜落現場 > 市街地 > 道 > 集落 > 点在ランドマーク > 荒れ地。道と集落は計画区間の計画から引き、重ならない。
// 地図も生成もこの分類を唯一の源にするので、地図の記号と実体が食い違わない。spawnRow は開始の行で、開始チャンクを決める
func chunkTypeAt(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, wa gc.WideAreaParams) chunkType {
	kind, _ := classifyChunk(raws, runSeed, c, cols, spawnRow, wa)
	return kind
}

// classifyChunk は c の種別と、市街地ならその区域を返す。区域を引き直さずに使いたい呼び出し側が使う
func classifyChunk(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, wa gc.WideAreaParams) (chunkType, districtSite) {
	if c == spawnChunkOf(cols, spawnRow) {
		return chunkCrashSite, districtSite{}
	}
	if r, ok := districtAt(raws, runSeed, c, cols, spawnRow, wa); ok {
		return chunkUrban, r
	}
	plan := planAt(raws, runSeed, c.Y, cols, spawnRow, wa)
	if _, ok := plan.roads[c]; ok {
		return chunkRoad, districtSite{}
	}
	if plan.settlements[c] != 0 {
		return chunkSettlement, districtSite{}
	}
	if !plan.reserved[c] && !isLake(raws, runSeed, c, cols, spawnRow, wa) && placementOf(raws, rawschema.PointFeatureKindLandmark, wa).At(runSeed, c, cols) {
		if _, ok := landmarkKindAt(raws, runSeed, c, spawnRow, wa); ok {
			return chunkLandmark, districtSite{}
		}
	}
	return chunkWasteland, districtSite{}
}

// chunkPlace は1チャンクの種別を地図記号で返す純関数。
func chunkPlace(raws rawschema.Raws, cat zoneCatalog, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, wa gc.WideAreaParams) rune {
	switch chunkTypeAt(raws, runSeed, c, cols, spawnRow, wa) {
	case chunkCrashSite:
		if g, ok := glyphByID(raws, rawschema.MapGlyphId(crashSiteAt(raws, runSeed, c).Id)); ok {
			return g.Label
		}
		return placeUnknownGlyph
	case chunkUrban:
		r, _ := districtAt(raws, runSeed, c, cols, spawnRow, wa)
		if !r.builds(r.local(c)) {
			return chunkGlyph(raws, rawschema.GlyphChunkWasteland)
		}
		if g, ok := glyphByID(raws, rawschema.MapGlyphId(urbanFacilityAt(raws, cat, r, c, spawnRow, wa))); ok {
			return g.Label
		}
		return placeUnknownGlyph
	case chunkSettlement:
		if g, ok := glyphByID(raws, rawschema.MapGlyphId(settlementAt(raws, runSeed, c, wa).Id)); ok {
			return g.Label
		}
		return placeUnknownGlyph
	case chunkLandmark:
		kind, _ := landmarkKindAt(raws, runSeed, c, spawnRow, wa)
		if g, ok := glyphByID(raws, rawschema.MapGlyphId(kind)); ok {
			return g.Label
		}
		return placeUnknownGlyph
	case chunkWasteland:
		return chunkGlyph(raws, terrainGlyphChunk(raws, runSeed, c, cols, spawnRow, wa))
	case chunkRoad:
		return chunkGlyph(raws, rawschema.GlyphChunkWasteland)
	}
	return placeUnknownGlyph
}

// terrainGlyphChunk は持ち主の行を持たないチャンク c の記号の種類を、下地の地形から返す
func terrainGlyphChunk(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, wa gc.WideAreaParams) rawschema.GlyphChunk {
	switch t, _ := shownTerrainAt(raws, runSeed, c, cols, spawnRow, wa); t {
	case terrainForest:
		return rawschema.GlyphChunkForest
	case terrainLake:
		return rawschema.GlyphChunkLake
	case terrainOpen:
	}
	return rawschema.GlyphChunkWasteland
}

// chunkGlyph は持ち主の行を持たないチャンクの種類の記号を引く。未登録は保険の記号。
func chunkGlyph(raws rawschema.Raws, chunk rawschema.GlyphChunk) rune {
	if mg, ok := raw.GetChunkGlyph(raws, chunk); ok {
		return toGlyphInfo(mg).Label
	}
	return placeUnknownGlyph
}

// SchematicLegend は俯瞰図の文字と意味の対応表を返す。凡例をテストログや画面に添える。
func SchematicLegend(raws rawschema.Raws) string {
	glyphs := LegendGlyphs(raws)
	parts := make([]string, 0, len(glyphs))
	for _, g := range glyphs {
		parts = append(parts, fmt.Sprintf("%c %s", g.Label, g.Name))
	}
	return strings.Join(parts, "  ")
}
