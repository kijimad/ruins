package maptemplate

import (
	"fmt"
	"io/fs"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPaletteLoader_Load_不正なTOMLはパースエラー(t *testing.T) {
	t.Parallel()
	loader := NewPaletteLoader()
	_, err := loader.Load(strings.NewReader("this is = not [valid toml"))

	var decodeErr *toml.DecodeError
	require.ErrorAs(t, err, &decodeErr)
}

func TestPaletteLoader_Load_Propsのキーが2文字以上はエラー(t *testing.T) {
	t.Parallel()
	content := `[palette]
id = "invalid_props"
description = "無効なPropsキー"

[palette.props]
"TT" = { id = "table", tile = "floor" }
`
	loader := NewPaletteLoader()
	_, err := loader.Load(strings.NewReader(content))

	require.ErrorIs(t, err, errPaletteKeyNotSingleChar)
}

func TestPaletteLoader_Load_NPCsのキーが2文字以上はエラー(t *testing.T) {
	t.Parallel()
	content := `[palette]
id = "invalid_npcs"
description = "無効なNPCsキー"

[palette.npcs]
"GG" = { id = "guard", tile = "floor" }
`
	loader := NewPaletteLoader()
	_, err := loader.Load(strings.NewReader(content))

	require.ErrorIs(t, err, errPaletteKeyNotSingleChar)
}

func TestPalette_GetNPC(t *testing.T) {
	t.Parallel()
	palette := &Palette{
		ID: "test",
		NPCs: map[string]PaletteEntry{
			"G": {ID: "guard", Tile: "floor"},
		},
	}

	t.Run("存在するNPCのIDを取得できる", func(t *testing.T) {
		t.Parallel()
		npc, ok := palette.GetNPC("G")
		assert.True(t, ok)
		assert.Equal(t, "guard", npc)
	})

	t.Run("存在しないNPCはfalseを返す", func(t *testing.T) {
		t.Parallel()
		npc, ok := palette.GetNPC("X")
		assert.False(t, ok)
		assert.Empty(t, npc)
	})
}

func TestResolveMapCells_NPC文字をNPCとして解決する(t *testing.T) {
	t.Parallel()
	palette := &Palette{
		ID:      "npc_pal",
		Terrain: map[string]string{".": "floor"},
		NPCs: map[string]PaletteEntry{
			"G": {ID: "guard", Tile: "floor"},
		},
	}

	cells := ResolveMapCells(".G\n..", palette, rand.New(rand.NewPCG(1, 1)))

	require.Len(t, cells, 2)
	require.Len(t, cells[0], 2)
	assert.Equal(t, "floor", cells[0][1].Terrain)
	assert.Equal(t, "guard", cells[0][1].NPC)
}

func TestFormatResolvedMap_NPC付きセルを整形する(t *testing.T) {
	t.Parallel()
	cells := [][]MapCell{
		{
			{Terrain: "floor"},
			{Terrain: "floor", NPC: "guard"},
			{Terrain: "floor", Prop: "table", NPC: "merchant"},
		},
	}

	got := FormatResolvedMap(cells)

	assert.Equal(t, "floor floor::guard floor:table:merchant", got)
}

func TestTemplateLoader_Load_不正なTOMLはパースエラー(t *testing.T) {
	t.Parallel()
	loader := NewTemplateLoader()
	_, err := loader.Load(strings.NewReader("this is = not [valid toml"))

	var decodeErr *toml.DecodeError
	require.ErrorAs(t, err, &decodeErr)
}

func TestTemplateLoader_Load_幅が数値でない名前はエラー(t *testing.T) {
	t.Parallel()
	content := `[[chunk]]
name = "axb_room"
weight = 1
map = "x"
`
	loader := NewTemplateLoader()
	_, err := loader.Load(strings.NewReader(content))

	require.ErrorIs(t, err, errInvalidWidth)
}

func TestTemplateLoader_Load_高さが数値でない名前はエラー(t *testing.T) {
	t.Parallel()
	content := `[[chunk]]
name = "5xb_room"
weight = 1
map = "x"
`
	loader := NewTemplateLoader()
	_, err := loader.Load(strings.NewReader(content))

	require.ErrorIs(t, err, errInvalidHeight)
}

func TestTemplateLoader_Load_空白のみのマップ行はエラー(t *testing.T) {
	t.Parallel()
	content := `[[chunk]]
name = "1x1_room"
weight = 1
map = " "
`
	loader := NewTemplateLoader()
	_, err := loader.Load(strings.NewReader(content))

	require.ErrorIs(t, err, errMapRowEmpty)
}

func TestTemplateLoader_LoadChunk_存在しないファイルはエラー(t *testing.T) {
	t.Parallel()
	loader := NewTemplateLoader()
	err := loader.LoadChunk("levels/chunks/nonexistent.toml")

	require.ErrorIs(t, err, fs.ErrNotExist)
}

func TestTemplateLoader_RegisterAllChunks_存在しないディレクトリはエラー(t *testing.T) {
	t.Parallel()
	loader := NewTemplateLoader()
	err := loader.RegisterAllChunks([]string{"levels/nonexistent_dir"})

	require.ErrorIs(t, err, fs.ErrNotExist)
}

func TestTemplateLoader_RegisterAllPalettes_存在しないディレクトリはエラー(t *testing.T) {
	t.Parallel()
	loader := NewTemplateLoader()
	err := loader.RegisterAllPalettes([]string{"levels/nonexistent_dir"})

	require.ErrorIs(t, err, fs.ErrNotExist)
}

func TestTemplateLoader_LoadTemplateByName_未登録パレット参照はエラー(t *testing.T) {
	t.Parallel()
	loader := NewTemplateLoader()
	loader.RegisterChunk(&ChunkTemplate{
		Name:     "3x1_room",
		Weight:   100,
		Size:     Size{W: 3, H: 1},
		Map:      "...",
		Palettes: []string{"unregistered"},
	})

	_, _, _, err := loader.LoadTemplateByName("3x1_room", 0)

	require.ErrorIs(t, err, errPaletteNotFound)
}

func TestTemplateLoader_validatePalettesDisjoint(t *testing.T) {
	t.Parallel()
	// newLoader は絵ごとのパレットの並びから loader を組む。絵の名前は 3x1_a, 3x1_b の順に付ける
	newLoader := func(chunkPalettes ...[]string) *TemplateLoader {
		loader := NewTemplateLoader()
		loader.RegisterPalette(&Palette{ID: "base", Terrain: map[string]string{".": "floor"}, Props: map[string]PaletteEntry{"D": {ID: "red_drum", Tile: "floor"}}})
		loader.RegisterPalette(&Palette{ID: "other_chars", Terrain: map[string]string{",": "dirt"}})
		loader.RegisterPalette(&Palette{ID: "same_kind", Terrain: map[string]string{".": "dirt"}})
		loader.RegisterPalette(&Palette{ID: "cross_kind", Items: map[string]ItemEntry{"D": {ItemGroup: "food"}}})
		loader.RegisterPalette(&Palette{ID: "third", Terrain: map[string]string{".": "grass_green"}})
		loader.RegisterPalette(&Palette{ID: "loot_on_prop", Props: map[string]PaletteEntry{"q": {ID: "wooden_crate", Tile: "floor"}}, Items: map[string]ItemEntry{"q": {ItemGroup: "food"}}})
		for i, palettes := range chunkPalettes {
			loader.RegisterChunk(&ChunkTemplate{Name: fmt.Sprintf("3x1_%c", 'a'+i), Weight: 100, Size: Size{W: 3, H: 1}, Map: "...", Palettes: palettes})
		}
		return loader
	}

	t.Run("別の文字だけを持つパレットは重ねられる", func(t *testing.T) {
		t.Parallel()
		loader := newLoader([]string{"base", "other_chars"})
		require.NoError(t, loader.validatePalettesDisjoint())
	})
	t.Run("1つのパレットの中で戦利品を家具に重ねた文字は重ねられる", func(t *testing.T) {
		t.Parallel()
		loader := newLoader([]string{"base", "loot_on_prop"})
		require.NoError(t, loader.validatePalettesDisjoint())
	})
	t.Run("同じ分類の同じ文字はエラー", func(t *testing.T) {
		t.Parallel()
		loader := newLoader([]string{"base", "same_kind"})
		require.ErrorIs(t, loader.validatePalettesDisjoint(), errPaletteCharOverlap)
	})
	t.Run("分類が違っても同じ文字はエラー", func(t *testing.T) {
		t.Parallel()
		loader := newLoader([]string{"base", "cross_kind"})
		require.ErrorIs(t, loader.validatePalettesDisjoint(), errPaletteCharOverlap)
	})
	t.Run("同じパレットを2回並べるとエラー", func(t *testing.T) {
		t.Parallel()
		loader := newLoader([]string{"other_chars", "other_chars"})
		assert.Equal(t, "chunk 3x1_a: palettes share a char: \",\" in other_chars and other_chars", loader.validatePalettesDisjoint().Error())
	})
	t.Run("重なりを全て絵の名前の順で返す", func(t *testing.T) {
		t.Parallel()
		loader := newLoader([]string{"base", "same_kind"}, []string{"base", "same_kind"})
		assert.Equal(t, "chunk 3x1_a: palettes share a char: \".\" in base and same_kind\nchunk 3x1_b: palettes share a char: \".\" in base and same_kind", loader.validatePalettesDisjoint().Error())
	})
	t.Run("3つが重なると最初に定めたパレットと並べて返す", func(t *testing.T) {
		t.Parallel()
		loader := newLoader([]string{"base", "same_kind", "third"})
		assert.Equal(t, "chunk 3x1_a: palettes share a char: \".\" in base and same_kind\nchunk 3x1_a: palettes share a char: \".\" in base and third", loader.validatePalettesDisjoint().Error())
	})
	t.Run("登録されていないパレットはエラー", func(t *testing.T) {
		t.Parallel()
		loader := newLoader([]string{"unregistered"})
		require.ErrorIs(t, loader.validatePalettesDisjoint(), errPaletteNotFound)
	})
}

func TestTemplateLoader_selectChunkByWeight_候補名が空はエラー(t *testing.T) {
	t.Parallel()
	loader := NewTemplateLoader()
	rng := rand.New(rand.NewPCG(1, 1))

	_, err := loader.selectChunkByWeight(nil, rng)

	require.ErrorIs(t, err, errNoChunkCandidate)
}

func TestTemplateLoader_selectChunkByWeightFromList_候補が空はエラー(t *testing.T) {
	t.Parallel()
	loader := NewTemplateLoader()
	rng := rand.New(rand.NewPCG(1, 1))

	_, err := loader.selectChunkByWeightFromList(nil, rng)

	require.ErrorIs(t, err, errNoChunkCandidate)
}

func TestTemplateLoader_selectChunkByWeightFromList_重み合計が0はエラー(t *testing.T) {
	t.Parallel()
	loader := NewTemplateLoader()
	rng := rand.New(rand.NewPCG(1, 1))
	candidates := []*ChunkTemplate{
		{Name: "3x1_zero", Size: Size{W: 3, H: 1}, Map: "...", Weight: 0},
	}

	_, err := loader.selectChunkByWeightFromList(candidates, rng)

	require.ErrorIs(t, err, errNoChunkCandidate)
}

func TestChunkTemplate_ExpandWithPlacements_placementのIDが空はエラー(t *testing.T) {
	t.Parallel()
	loader := NewTemplateLoader()
	loader.RegisterChunk(&ChunkTemplate{
		Name:   "2x2_child",
		Weight: 100,
		Size:   Size{W: 2, H: 2},
		Map:    "..\n..",
	})

	parent := &ChunkTemplate{
		Name:   "2x2_parent",
		Weight: 100,
		Size:   Size{W: 2, H: 2},
		Map:    "@@\n@@",
		Placements: []ChunkPlacement{
			{Chunks: []string{"2x2_child"}},
		},
	}

	_, err := parent.ExpandWithPlacements(loader, 0)

	require.ErrorIs(t, err, errPlacementIDMissing)
}

func TestChunkTemplate_ExpandWithPlacements_未展開のプレースホルダが残るとエラー(t *testing.T) {
	t.Parallel()
	loader := NewTemplateLoader()
	loader.RegisterChunk(&ChunkTemplate{
		Name:   "2x2_child",
		Weight: 100,
		Size:   Size{W: 2, H: 2},
		Map:    "..\n..",
	})

	// 左上の '@' はどのplacement領域にも属さないため展開後も残る
	parent := &ChunkTemplate{
		Name:   "4x2_parent",
		Weight: 100,
		Size:   Size{W: 4, H: 2},
		Map:    "@.AA\n..AA",
		Placements: []ChunkPlacement{
			{ID: "A", Chunks: []string{"2x2_child"}},
		},
	}

	_, err := parent.ExpandWithPlacements(loader, 0)

	require.ErrorIs(t, err, errPlaceholderRemains)
}

func TestFindAllPlaceholderRegionsByID_IDが1文字でないとエラー(t *testing.T) {
	t.Parallel()
	lines := []string{"AA", "AA"}

	_, err := findAllPlaceholderRegionsByID(lines, "AB")

	require.ErrorIs(t, err, errIdentifierNotSingleChar)
}

func TestValidateRectangle_矩形領域が範囲外はエラー(t *testing.T) {
	t.Parallel()

	t.Run("高さ方向が範囲外", func(t *testing.T) {
		t.Parallel()
		lines := []string{"AA"}
		err := validateRectangle(lines, "A", 0, 0, 2, 2, placeholderChar, 'A')
		require.ErrorIs(t, err, errRegionIncomplete)
	})

	t.Run("幅方向が範囲外", func(t *testing.T) {
		t.Parallel()
		lines := []string{"A", "A"}
		err := validateRectangle(lines, "A", 0, 0, 2, 2, placeholderChar, 'A')
		require.ErrorIs(t, err, errRegionIncomplete)
	})
}
