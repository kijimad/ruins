package raw

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/kijimaD/ruins/assets"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// loadTestRaws はテスト用にraw.tomlを読み込む
func loadTestRaws(t *testing.T) rawschema.Raws {
	t.Helper()
	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err, "raw.tomlの読み込みに失敗")
	return raws
}

// TestNewMemberSpec_生まれた行のidを持つ は、member の実体が行の id を MemberSource に持つことを検証する。
// 攻撃表とドロップ表はこの id から行を引いて導く
func TestNewMemberSpec_生まれた行のidを持つ(t *testing.T) {
	t.Parallel()
	raws := loadTestRaws(t)

	spec, err := NewMemberSpec(raws, "glow_bug")
	require.NoError(t, err)
	assert.Equal(t, &gc.MemberSource{ID: "glow_bug"}, spec.MemberSource)
}

// TestRawItemReference はアイテム関連の参照整合性を検証する
func TestRawItemReference(t *testing.T) {
	t.Parallel()
	raws := loadTestRaws(t)

	t.Run("アイテムのSpriteSheet参照が存在する", func(t *testing.T) {
		t.Parallel()
		for _, item := range PtrSlice(raws.Items) {
			assert.NotEmpty(t, item.SpriteSheetName, "アイテム '%s' にSpriteSheetNameが設定されていません", item.Name)
			_, err := FindSpriteSheet(raws, item.SpriteSheetName)
			assert.NoError(t, err, "アイテム '%s' が参照するSpriteSheet '%s' が存在しません",
				item.Name, item.SpriteSheetName)
		}
	})
}

// TestRawMemberReference はメンバー関連の参照整合性を検証する
func TestRawMemberReference(t *testing.T) {
	t.Parallel()
	raws := loadTestRaws(t)

	t.Run("メンバーが参照するCommandTableは中身を持つ", func(t *testing.T) {
		t.Parallel()
		// CommandTableは全メンバー必須ではないため、持つ場合のみ中身を検証する
		for _, member := range PtrSlice(raws.Members) {
			if member.CommandTableId == nil {
				continue
			}
			ct, err := GetCommandTable(raws, *member.CommandTableId)
			require.NoError(t, err)
			assert.NotEmpty(t, ct.Entries, "メンバー '%s' のCommandTable '%s' が空です", member.Id, ct.Id)
		}
	})

	t.Run("メンバーが参照するDropTableは中身を持つ", func(t *testing.T) {
		t.Parallel()
		// DropTableは全メンバー必須ではないため、持つ場合のみ中身を検証する
		for _, member := range PtrSlice(raws.Members) {
			if member.DropTableId == nil {
				continue
			}
			dt, err := GetDropTable(raws, *member.DropTableId)
			require.NoError(t, err)
			assert.NotEmpty(t, dt.Entries, "メンバー '%s' のDropTable '%s' が空です", member.Id, dt.Id)
		}
	})

	t.Run("メンバーのSpriteSheet参照が存在する", func(t *testing.T) {
		t.Parallel()
		for _, member := range PtrSlice(raws.Members) {
			_, err := FindSpriteSheet(raws, member.SpriteSheetName)
			assert.NoError(t, err, "メンバー '%s' が参照するSpriteSheet '%s' が存在しません",
				member.Name, member.SpriteSheetName)
		}
	})
}

// TestRawMiscReference はレシピ、Prop、職業、タイルの参照整合性を検証する
func TestRawMiscReference(t *testing.T) {
	t.Parallel()
	raws := loadTestRaws(t)

	t.Run("レシピの入力アイテム参照が存在する", func(t *testing.T) {
		t.Parallel()
		for _, recipe := range PtrSlice(raws.Recipes) {
			for _, input := range PtrSlice(recipe.Requires.Inputs) {
				if input.Id == "" {
					continue
				}
				_, err := FindItem(raws, input.Id)
				assert.NoError(t, err, "レシピ '%s' が参照する入力アイテム '%s' が存在しません",
					recipe.Name, input.Id)
			}
		}
	})

	t.Run("PropのSpriteSheet参照が存在する", func(t *testing.T) {
		t.Parallel()
		for _, prop := range PtrSlice(raws.Props) {
			if prop.SpriteRender.SpriteSheetName == "" {
				continue
			}
			_, err := FindSpriteSheet(raws, prop.SpriteRender.SpriteSheetName)
			assert.NoError(t, err, "Prop '%s' が参照するSpriteSheet '%s' が存在しません",
				prop.Name, prop.SpriteRender.SpriteSheetName)
		}
	})

	t.Run("跡のSpriteSheet参照が存在する", func(t *testing.T) {
		t.Parallel()
		for _, r := range PtrSlice(raws.Remains) {
			_, err := FindSpriteSheet(raws, r.SpriteSheetName)
			assert.NoError(t, err, "跡 '%s' が参照するSpriteSheet '%s' が存在しません", r.Id, r.SpriteSheetName)
		}
	})

	t.Run("職業の初期アイテム参照が存在する", func(t *testing.T) {
		t.Parallel()
		for _, prof := range PtrSlice(raws.Professions) {
			for _, item := range prof.Items {
				_, err := FindItem(raws, item.Name)
				assert.NoError(t, err, "職業 '%s' が参照するアイテム '%s' が存在しません",
					prof.Id, item.Name)
			}
		}
	})

	t.Run("TileのSpriteSheet参照が存在する", func(t *testing.T) {
		t.Parallel()
		for _, tile := range PtrSlice(raws.Tiles) {
			if tile.SpriteRender.SpriteSheetName == "" {
				continue
			}
			_, err := FindSpriteSheet(raws, tile.SpriteRender.SpriteSheetName)
			assert.NoError(t, err, "Tile '%s' が参照するSpriteSheet '%s' が存在しません",
				tile.Name, tile.SpriteRender.SpriteSheetName)
		}
	})
}

// TestRawDuplicateNames はrawファイル内の名前の重複を検証する
func TestRawDuplicateNames(t *testing.T) {
	t.Parallel()

	raws := loadTestRaws(t)

	t.Run("アイテム名の重複がない", func(t *testing.T) {
		t.Parallel()
		names := make(map[string]int)
		for _, item := range PtrSlice(raws.Items) {
			names[item.Name]++
		}
		for name, count := range names {
			assert.Equal(t, 1, count, "アイテム名 '%s' が重複しています（%d個）", name, count)
		}
	})

	t.Run("メンバー名の重複がない", func(t *testing.T) {
		t.Parallel()
		names := make(map[string]int)
		for _, member := range PtrSlice(raws.Members) {
			names[member.Name]++
		}
		for name, count := range names {
			assert.Equal(t, 1, count, "メンバー名 '%s' が重複しています（%d個）", name, count)
		}
	})

	t.Run("レシピ名の重複がない", func(t *testing.T) {
		t.Parallel()
		names := make(map[string]int)
		for _, recipe := range PtrSlice(raws.Recipes) {
			names[recipe.Name]++
		}
		for name, count := range names {
			assert.Equal(t, 1, count, "レシピ名 '%s' が重複しています（%d個）", name, count)
		}
	})

	t.Run("CommandTable名の重複がない", func(t *testing.T) {
		t.Parallel()
		names := make(map[string]int)
		for _, table := range PtrSlice(raws.CommandTables) {
			names[table.Name]++
		}
		for name, count := range names {
			assert.Equal(t, 1, count, "CommandTable名 '%s' が重複しています（%d個）", name, count)
		}
	})

	t.Run("DropTable名の重複がない", func(t *testing.T) {
		t.Parallel()
		names := make(map[string]int)
		for _, table := range PtrSlice(raws.DropTables) {
			names[table.Name]++
		}
		for name, count := range names {
			assert.Equal(t, 1, count, "DropTable名 '%s' が重複しています（%d個）", name, count)
		}
	})

	t.Run("ItemTable名の重複がない", func(t *testing.T) {
		t.Parallel()
		names := make(map[string]int)
		for _, table := range PtrSlice(raws.ItemTables) {
			names[table.Name]++
		}
		for name, count := range names {
			assert.Equal(t, 1, count, "ItemTable名 '%s' が重複しています（%d個）", name, count)
		}
	})

	t.Run("EnemyTable名の重複がない", func(t *testing.T) {
		t.Parallel()
		names := make(map[string]int)
		for _, table := range PtrSlice(raws.EnemyTables) {
			names[table.Name]++
		}
		for name, count := range names {
			assert.Equal(t, 1, count, "EnemyTable名 '%s' が重複しています（%d個）", name, count)
		}
	})

	t.Run("SpriteSheet名の重複がない", func(t *testing.T) {
		t.Parallel()
		names := make(map[string]int)
		for _, sheet := range PtrSlice(raws.SpriteSheets) {
			names[sheet.Name]++
		}
		for name, count := range names {
			assert.Equal(t, 1, count, "SpriteSheet名 '%s' が重複しています（%d個）", name, count)
		}
	})
}

// buildSpriteSheetSprites はSpriteSheetからスプライトキー一覧を構築する
func buildSpriteSheetSprites(t *testing.T, raws rawschema.Raws) map[string]map[string]bool {
	t.Helper()
	spriteSheetSprites := make(map[string]map[string]bool)

	for _, sheet := range PtrSlice(raws.SpriteSheets) {
		data, err := assets.FS.ReadFile(sheet.Path)
		require.NoError(t, err)

		// Aseprite JSON形式をパース
		var aseData struct {
			Frames []struct {
				Filename string `json:"filename"`
			} `json:"frames"`
		}
		require.NoError(t, json.Unmarshal(data, &aseData))

		// スプライトキーのマップを構築（末尾の_を削除）
		sprites := make(map[string]bool)
		for _, frame := range aseData.Frames {
			key := strings.TrimSuffix(frame.Filename, "_")
			sprites[key] = true
		}
		spriteSheetSprites[sheet.Name] = sprites
	}

	return spriteSheetSprites
}

// TestSpriteSheetFiles はSpriteSheetのJSONファイルが実在し、読み込めることを検証する
func TestSpriteSheetFiles(t *testing.T) {
	t.Parallel()

	raws := loadTestRaws(t)

	t.Run("SpriteSheetのJSONファイルが実在する", func(t *testing.T) {
		t.Parallel()
		for _, sheet := range PtrSlice(raws.SpriteSheets) {
			data, err := assets.FS.ReadFile(sheet.Path)
			require.NoError(t, err, "SpriteSheet '%s' のファイル '%s' が読み込めません", sheet.Name, sheet.Path)
			assert.NotEmpty(t, data, "SpriteSheet '%s' のファイル '%s' が空です", sheet.Name, sheet.Path)
		}
	})

	t.Run("地面の飾りが参照するSpriteKeyがJSON内に存在する", func(t *testing.T) {
		t.Parallel()
		spriteSheetSprites := buildSpriteSheetSprites(t, raws)
		for _, d := range PtrSlice(raws.Decors) {
			sprites, ok := spriteSheetSprites[d.SpriteRender.SpriteSheetName]
			require.True(t, ok, "飾り '%s' が参照するSpriteSheet '%s' が存在しません", d.Id, d.SpriteRender.SpriteSheetName)
			assert.True(t, sprites[d.SpriteRender.SpriteKey], "飾り '%s' が参照するSpriteKey '%s' がSpriteSheet '%s' 内に存在しません",
				d.Id, d.SpriteRender.SpriteKey, d.SpriteRender.SpriteSheetName)
		}
	})

	t.Run("乗り物のフレームが参照するSpriteKeyがJSON内に存在する", func(t *testing.T) {
		t.Parallel()
		sprites := buildSpriteSheetSprites(t, raws)["field"]
		for _, v := range PtrSlice(raws.Vehicles) {
			assert.True(t, sprites[v.FrameSpriteKey], "乗り物 '%s' のフレームの SpriteKey '%s' が SpriteSheet 'field' 内に存在しません", v.Id, v.FrameSpriteKey)
		}
	})

	t.Run("跡が参照するSpriteKeyがJSON内に存在する", func(t *testing.T) {
		t.Parallel()
		spriteSheetSprites := buildSpriteSheetSprites(t, raws)
		for _, r := range PtrSlice(raws.Remains) {
			sprites, ok := spriteSheetSprites[r.SpriteSheetName]
			require.True(t, ok, "跡 '%s' が参照するSpriteSheet '%s' が存在しません", r.Id, r.SpriteSheetName)
			for _, key := range r.SpriteKeys {
				assert.True(t, sprites[key], "跡 '%s' が参照するSpriteKey '%s' がSpriteSheet '%s' 内に存在しません",
					r.Id, key, r.SpriteSheetName)
			}
		}
	})

	t.Run("アイテムが参照するSpriteKeyがJSON内に存在する", func(t *testing.T) {
		t.Parallel()
		spriteSheetSprites := buildSpriteSheetSprites(t, raws)
		for _, item := range PtrSlice(raws.Items) {
			if item.SpriteSheetName == "" || item.SpriteKey == "" {
				continue
			}
			sprites, ok := spriteSheetSprites[item.SpriteSheetName]
			require.True(t, ok, "アイテム '%s' が参照するSpriteSheet '%s' が存在しません", item.Name, item.SpriteSheetName)
			assert.True(t, sprites[item.SpriteKey], "アイテム '%s' が参照するSpriteKey '%s' がSpriteSheet '%s' 内に存在しません",
				item.Name, item.SpriteKey, item.SpriteSheetName)
		}
	})

	t.Run("Propが参照するSpriteKeyがJSON内に存在する", func(t *testing.T) {
		t.Parallel()
		spriteSheetSprites := buildSpriteSheetSprites(t, raws)
		for _, prop := range PtrSlice(raws.Props) {
			if prop.SpriteRender.SpriteSheetName == "" || prop.SpriteRender.SpriteKey == "" {
				continue
			}
			sprites, ok := spriteSheetSprites[prop.SpriteRender.SpriteSheetName]
			require.True(t, ok, "Prop '%s' が参照するSpriteSheet '%s' が存在しません", prop.Name, prop.SpriteRender.SpriteSheetName)
			assert.True(t, sprites[prop.SpriteRender.SpriteKey], "Prop '%s' が参照するSpriteKey '%s' がSpriteSheet '%s' 内に存在しません",
				prop.Name, prop.SpriteRender.SpriteKey, prop.SpriteRender.SpriteSheetName)
		}
	})

	t.Run("Tileが参照するSpriteKeyがJSON内に存在する", func(t *testing.T) {
		t.Parallel()
		spriteSheetSprites := buildSpriteSheetSprites(t, raws)
		for _, tile := range PtrSlice(raws.Tiles) {
			if tile.SpriteRender.SpriteSheetName == "" || tile.SpriteRender.SpriteKey == "" {
				continue
			}
			sprites, ok := spriteSheetSprites[tile.SpriteRender.SpriteSheetName]
			require.True(t, ok, "Tile '%s' が参照するSpriteSheet '%s' が存在しません", tile.Name, tile.SpriteRender.SpriteSheetName)

			baseKey := tile.SpriteRender.SpriteKey
			baseKeyWithIndex := fmt.Sprintf("%s_0", tile.SpriteRender.SpriteKey)
			hasBaseKey := sprites[baseKey]
			hasIndexedKey := sprites[baseKeyWithIndex]
			assert.True(t, hasBaseKey || hasIndexedKey,
				"Tile '%s' が参照するSpriteKey '%s' または '%s' がSpriteSheet '%s' 内に存在しません",
				tile.Name, baseKey, baseKeyWithIndex, tile.SpriteRender.SpriteSheetName)
		}
	})
}

// TestNewItemSpec_工作台は装着設備として読める は実 raw の deployable_workbench が能力枝を持たない
// [items.deployable] 空テーブルから Deployable マーカーを得ることを検証する。空テーブルが nil に
// 落ちるとマーカーが付かず設備画面に出ないので、実 id で fail-closed に守る。
func TestNewItemSpec_工作台は装着設備として読める(t *testing.T) {
	t.Parallel()
	raws := loadTestRaws(t)

	spec, err := NewItemSpec(raws, "deployable_workbench")
	require.NoError(t, err)

	require.NotNil(t, spec.Deployable, "空の [items.deployable] でも Deployable マーカーが付く")
	require.NotNil(t, spec.Item, "バックパック形態のアイテムとして生成する")
	assert.Empty(t, spec.Interactable.Interactions, "能力なし装着はフィールド相互作用ゼロ")
}
