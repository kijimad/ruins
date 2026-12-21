package overworld

import (
	"image/color"
	"strings"
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGlyphInfo_凡例の全記号に色が設定されている は、記号を足して色を付け忘れるとゼロ値の透明黒に
// なる退行を定義元で捕らえる。色は GlyphInfo が記号と同居して持ち、UI 側はこれを引き写すだけ。
func TestGlyphInfo_凡例の全記号に色が設定されている(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	glyphs := LegendGlyphs(raws)
	require.NotEmpty(t, glyphs, "凡例記号が定義されている")
	for _, g := range glyphs {
		assert.NotEqualf(t, color.RGBA{}, g.Color, "%s(%c) に色が設定されている", g.Name, g.Label)
	}
}

// findUrbanChunk は市街地の建物チャンクになる seed と座標を探す。
func findUrbanChunk(t *testing.T, raws rawschema.Raws, rows consts.Chunk) (uint64, plane.Coord[consts.Chunk]) {
	t.Helper()
	cat := zoneCatalogFrom(raws)
	for s := uint64(1); s < 500; s++ {
		for y := range rows {
			for x := range consts.Chunk(12) {
				c := plane.Coord[consts.Chunk]{X: x, Y: y}
				if r, ok := districtAt(raws, s, c, rows, 0, DefaultGenParams(raws).WideArea); ok && urbanFacilityAt(raws, cat, r, c, 0, DefaultGenParams(raws).WideArea) != "" {
					return s, c
				}
			}
		}
	}
	require.Fail(t, "前提: 市街地チャンクを持つ seed が見つかる")
	return 0, plane.Coord[consts.Chunk]{}
}

func TestChunkPlace_市街地の建物チャンクは施設種別の文字を返す(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	cat := zoneCatalogFrom(raws)
	const rows consts.Chunk = 9
	seed, c := findUrbanChunk(t, raws, rows)
	r, ok := districtAt(raws, seed, c, rows, 0, DefaultGenParams(raws).WideArea)
	require.True(t, ok, "前提: 市街地チャンク")
	kind := urbanFacilityAt(raws, cat, r, c, 0, DefaultGenParams(raws).WideArea)

	g, ok := glyphByID(raws, rawschema.MapGlyphId(kind))
	require.True(t, ok, "施設 %q の記号が mapGlyphs にある", kind)
	assert.Equal(t, g.Label, chunkPlace(raws, cat, seed, c, rows, 0, DefaultGenParams(raws).WideArea), "建物チャンクは施設種別の文字を返す")
}

func TestChunkPlace_純関数で決定的(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	cat := zoneCatalogFrom(raws)
	const rows consts.Chunk = 9
	seed, c := findUrbanChunk(t, raws, rows)
	first := chunkPlace(raws, cat, seed, c, rows, 0, DefaultGenParams(raws).WideArea)
	for range 5 {
		assert.Equal(t, first, chunkPlace(raws, cat, seed, c, rows, 0, DefaultGenParams(raws).WideArea), "同じ引数なら毎回同じ文字")
	}
}

func TestChunkPlace_集落が地物の文字で出る(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	cat := zoneCatalogFrom(raws)
	const rows consts.Chunk = 9

	dwelling, ok := glyphByID(raws, "dwelling")
	require.True(t, ok)
	found := false
	for s := uint64(1); s < 400 && !found; s++ {
		for y := range rows {
			for x := range consts.Chunk(8) {
				c := plane.Coord[consts.Chunk]{X: x, Y: y}
				// 市街地に上書きされないチャンクだけ見る
				if _, ok := districtAt(raws, s, c, rows, 0, DefaultGenParams(raws).WideArea); ok {
					continue
				}
				found = found || chunkPlace(raws, cat, s, c, rows, 0, DefaultGenParams(raws).WideArea) == dwelling.Label
			}
		}
	}
	assert.True(t, found, "民家の集落が民家の文字で出る")
}

func TestSchematicLegend_全ての記号を含む(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	legend := SchematicLegend(raws)
	for _, g := range LegendGlyphs(raws) {
		assert.Truef(t, strings.ContainsRune(legend, g.Label), "凡例に %s(%c) がある", g.Name, g.Label)
	}
}

func TestChunkPlace_全チャンクが登録済みの記号を引く(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	cat := zoneCatalogFrom(raws)
	const rows consts.Chunk = 9
	for s := uint64(1); s < 100; s++ {
		for y := range rows {
			for x := range consts.Chunk(12) {
				c := plane.Coord[consts.Chunk]{X: x, Y: y}
				require.NotEqualf(t, placeUnknownGlyph, chunkPlace(raws, cat, s, c, rows, 0, DefaultGenParams(raws).WideArea), "seed=%d c=%v", s, c)
			}
		}
	}
}
