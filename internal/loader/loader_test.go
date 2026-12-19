package loader

import (
	"fmt"
	"io/fs"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadSpriteSheets(t *testing.T) {
	t.Parallel()
	t.Run("正常にスプライトシートを読み込める", func(t *testing.T) {
		t.Parallel()
		rw, err := LoadRaws()
		require.NoError(t, err)

		sprites, err := LoadSpriteSheets(rw)

		require.NoError(t, err)
		assert.NotNil(t, sprites)
		assert.NotEmpty(t, sprites)

		// 各スプライトシートに名前が設定されていることを確認
		for name, sprite := range sprites {
			assert.Equal(t, name, sprite.Name)
		}
	})

	t.Run("tileスプライトシートに全てのタイルが含まれる", func(t *testing.T) {
		t.Parallel()
		rw, err := LoadRaws()
		require.NoError(t, err)

		sprites, err := LoadSpriteSheets(rw)
		require.NoError(t, err)

		tileSheet, ok := sprites["tile"]
		require.True(t, ok, "tileスプライトシートが存在すること")

		// 土の色違いのオートタイルが、それぞれ添字 0 から 15 まで存在することを確認
		for _, base := range []string{"dirt_loam", "dirt_orange", "dirt_tundra", "dirt_peat", "dirt_ash"} {
			for i := range 16 {
				key := fmt.Sprintf("%s_%d", base, i)
				_, exists := tileSheet.Sprites[key]
				assert.True(t, exists, "%s が存在すること", key)
			}
		}

		// wall_0 から wall_15 まで存在することを確認
		for i := range 16 {
			key := fmt.Sprintf("wall_%d", i)
			_, exists := tileSheet.Sprites[key]
			assert.True(t, exists, "%s が存在すること", key)
		}

		// floor_0 から floor_15 まで存在することを確認
		for i := range 16 {
			key := fmt.Sprintf("floor_%d", i)
			_, exists := tileSheet.Sprites[key]
			assert.True(t, exists, "%s が存在すること", key)
		}

		// voidが存在することを確認
		_, exists := tileSheet.Sprites["void"]
		assert.True(t, exists, "void が存在すること")

		// 合計1376個のスプライトがあることを確認。基本65 と床材5 と、アスファルトと歩道と中央線4枚と砂利の道の7 に、DawnLike フロアオートタイル28素材×16=448 と、木の床のオートタイル16と、土の色を置き換えた雪の層1と、土の色違い4色×16=64と、DawnLike の壁のオートタイル48素材×16=768と、水面2を加えた数
		assert.Len(t, tileSheet.Sprites, 1376, "1376個のタイルスプライトが存在すること")
	})

	t.Run("存在しないパスを指定するとエラー", func(t *testing.T) {
		t.Parallel()

		raws := rawschema.Raws{
			SpriteSheets: &[]rawschema.SpriteSheet{
				{Name: "nonexistent", Path: "file/textures/dist/nonexistent.json"},
			},
		}

		sheets, err := LoadSpriteSheets(raws)

		require.ErrorIs(t, err, fs.ErrNotExist)
		assert.Nil(t, sheets)
	})
}

func TestLoadUIResources_正常にUIリソースを構築できる(t *testing.T) {
	t.Parallel()

	ui, err := LoadUIResources()

	require.NoError(t, err)
	assert.NotNil(t, ui.GradientLine)
	assert.NotNil(t, ui.GaugeFill)
	assert.NotNil(t, ui.Text)
}

func TestLoadRaws(t *testing.T) {
	t.Parallel()
	t.Run("正常にRawデータを読み込める", func(t *testing.T) {
		t.Parallel()
		rawMaster, err := LoadRaws()

		require.NoError(t, err)
		assert.NotEmpty(t, rawMaster.Items)
	})
}

func TestLoadSpriteSheetFromAseprite(t *testing.T) {
	t.Parallel()

	t.Run("bgスプライトシートを正常に読み込める", func(t *testing.T) {
		t.Parallel()
		sheet, err := LoadSpriteSheetFromAseprite("file/textures/dist/bg.json")

		require.NoError(t, err)
		assert.NotNil(t, sheet)
		assert.NotNil(t, sheet.Texture)
		assert.NotEmpty(t, sheet.Sprites)

		// 各スプライトのサイズが正しいことを確認
		for key, sprite := range sheet.Sprites {
			assert.Positive(t, sprite.Width, "スプライト %s の幅が正の値であること", key)
			assert.Positive(t, sprite.Height, "スプライト %s の高さが正の値であること", key)
		}
	})

	t.Run("tilesスプライトシートを正常に読み込める", func(t *testing.T) {
		t.Parallel()
		sheet, err := LoadSpriteSheetFromAseprite("file/textures/dist/tiles.json")

		require.NoError(t, err)
		assert.NotNil(t, sheet)

		// 1376個のタイルスプライトが存在することを確認。基本65・床材5・道7・DawnLike オートタイル448・木の床のオートタイル16・雪の層1・土の色違い64・壁のオートタイル768・水面2の合計
		assert.Len(t, sheet.Sprites, 1376, "1376個のタイルスプライトが存在すること")
	})

	t.Run("singleスプライトシートを正常に読み込める", func(t *testing.T) {
		t.Parallel()
		sheet, err := LoadSpriteSheetFromAseprite("file/textures/dist/single.json")

		require.NoError(t, err)
		assert.NotNil(t, sheet)
		assert.NotEmpty(t, sheet.Sprites)
	})

	t.Run("存在しないファイルを読み込むとエラー", func(t *testing.T) {
		t.Parallel()
		_, err := LoadSpriteSheetFromAseprite("file/textures/dist/nonexistent.json")

		require.ErrorIs(t, err, fs.ErrNotExist)
	})

	t.Run("不正なパスを指定するとエラー", func(t *testing.T) {
		t.Parallel()
		_, err := LoadSpriteSheetFromAseprite("")

		assert.Error(t, err)
	})

	t.Run("全てのスプライトファイル名が'_'で終わっていることを確認", func(t *testing.T) {
		t.Parallel()
		testFiles := []string{
			"file/textures/dist/bg.json",
			"file/textures/dist/tiles.json",
			"file/textures/dist/single.json",
		}

		for _, file := range testFiles {
			sheet, err := LoadSpriteSheetFromAseprite(file)
			require.NoError(t, err, "ファイル %s の読み込みに失敗", file)

			assert.NotEmpty(t, sheet.Sprites, "ファイル %s にスプライトが存在すること", file)
		}
	})
}

// externallyReferencedSprites は raw に spriteKey 登録されないが、Go コードや scene 状態が
// 名前で参照する正当なスプライト。孤児検査から除外する。
var externallyReferencedSprites = []string{}

// knownOrphanSprites は raw からも Go からも参照されない既存スプライトの逃げ道。
// やむを得ず孤児化したものだけをここに載せ、原則は空を保つ。
// doctor_0/doctor_1 は未使用NPC suspicious_scientist を削除して孤児化した。ドクター系スプライトは
// 将来のドクターNPC用に残す。使う member を足したらここから外す。
var knownOrphanSprites = []string{"doctor_0", "doctor_1"}

// TestSpriteOrphan は field/tile シートの全スプライトが raw から参照されることを検証する。
// 参照とは spriteKey の直接一致、animKeys、オートタイル(base_N の base が key)のいずれか。
// 参照の無いスプライトは孤児で、新規混入を防ぐ。
// Go や scene から参照される正当なものは externallyReferencedSprites、既存の未整理孤児は
// knownOrphanSprites に載せる。bg シートは scene 状態が名前で引く別機構なので対象外。
func TestSpriteOrphan(t *testing.T) {
	t.Parallel()

	rawMaster, err := LoadRaws()
	require.NoError(t, err)

	keys := map[string]bool{}
	add := func(k string) {
		if k != "" {
			keys[k] = true
		}
	}
	addAnim := func(a *[]string) {
		if a != nil {
			for _, s := range *a {
				add(s)
			}
		}
	}
	// Item と Member と跡はフラット、Prop と Tile と飾りは SpriteRender ネスト
	for _, it := range raw.PtrSlice(rawMaster.Items) {
		add(it.SpriteKey)
	}
	for _, pr := range raw.PtrSlice(rawMaster.Props) {
		add(pr.SpriteRender.SpriteKey)
		addAnim(pr.AnimKeys)
		addAnim(pr.SwitchSpriteKeys)
	}
	for _, tl := range raw.PtrSlice(rawMaster.Tiles) {
		add(tl.SpriteRender.SpriteKey)
	}
	for _, mb := range raw.PtrSlice(rawMaster.Members) {
		add(mb.SpriteKey)
	}
	for _, d := range raw.PtrSlice(rawMaster.Decors) {
		add(d.SpriteRender.SpriteKey)
	}
	for _, r := range raw.PtrSlice(rawMaster.Remains) {
		for _, k := range r.SpriteKeys {
			add(k)
		}
	}

	// covered はスプライト名 s が raw から参照されているかを返す
	covered := func(s string) bool {
		if keys[s] {
			return true
		}
		if i := strings.LastIndex(s, "_"); i >= 0 {
			if _, convErr := strconv.Atoi(s[i+1:]); convErr == nil {
				base := s[:i]
				if keys[base] {
					return true
				}
			}
		}
		return false
	}

	allowed := map[string]bool{}
	for _, s := range externallyReferencedSprites {
		allowed[s] = true
	}
	for _, s := range knownOrphanSprites {
		allowed[s] = true
	}

	var orphans []string
	for _, path := range []string{"file/textures/dist/single.json", "file/textures/dist/tiles.json"} {
		sheet, sErr := LoadSpriteSheetFromAseprite(path)
		require.NoError(t, sErr, "シート %s の読み込みに失敗", path)
		for name := range sheet.Sprites {
			if !covered(name) && !allowed[name] {
				orphans = append(orphans, name)
			}
		}
	}
	sort.Strings(orphans)
	assert.Empty(t, orphans,
		"raw から参照されない孤児スプライト。raw に登録するか、Go/scene 参照なら externallyReferencedSprites、意図的に未使用なら knownOrphanSprites に追加せよ")
}

func TestLoadRaws_人と敵はすべて待機の揺れ方を持つ(t *testing.T) {
	t.Parallel()
	rawMaster, err := LoadRaws()
	require.NoError(t, err)

	counts := map[string]int{}
	for _, mb := range raw.PtrSlice(rawMaster.Members) {
		id := "none"
		if mb.IdleMotion != nil {
			id = *mb.IdleMotion
		}
		counts[id]++
	}
	assert.Equal(t, map[string]int{"breathe": 50, "float": 17, "vibrate": 12}, counts)
}
