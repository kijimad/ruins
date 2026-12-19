package raw

import (
	"fmt"
	"io/fs"
	"testing"

	"github.com/kijimaD/ruins/assets"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/i18n"

	"github.com/BurntSushi/toml"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeRaws(t *testing.T) {
	t.Parallel()
	str := `
[[Items]]
Name = "リペア"
id = "リペア"
Description = "半分程度回復する"

[[Items]]
Name = "回復薬"
id = "回復薬"
Description = "半分程度回復する"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	items := PtrSlice(raws.Items)
	assert.Len(t, items, 2)
	assert.Equal(t, "リペア", items[0].Name)
	assert.Equal(t, "回復薬", items[1].Name)
}

func TestGenerateItem(t *testing.T) {
	t.Parallel()
	str := `
[[Items]]
Name = "リペア"
id = "リペア"
SpriteSheetName = "field"
SpriteKey = "repair_item"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)
	entitySpec, err := NewItemSpec(raws, "リペア")
	require.NoError(t, err)
	assert.NotNil(t, entitySpec.Name)
	assert.NotNil(t, entitySpec.Description)
	assert.NotNil(t, entitySpec.SpriteRender)
}

func TestGenerateItemWithoutSprite(t *testing.T) {
	t.Parallel()
	str := `
[[Items]]
Name = "テストアイテム"
id = "テストアイテム"
Description = "スプライトなしアイテム"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	// 現在の実装ではスプライト情報なしでも生成される（デフォルト値が設定される）
	entitySpec, err := NewItemSpec(raws, "テストアイテム")
	require.NoError(t, err)
	assert.NotNil(t, entitySpec.SpriteRender)
	assert.Equal(t, "field", entitySpec.SpriteRender.SpriteSheetName)
	assert.Equal(t, "field_item", entitySpec.SpriteRender.SpriteKey)
}

func TestGenerateMemberWithSprite(t *testing.T) {
	t.Parallel()
	str := `
[[Members]]
Name = "テストプレイヤー"
id = "テストプレイヤー"
Player = true
SpriteSheetName = "field"
SpriteKey = "player"
[Members.Abilities]
Vitality = 50
Strength = 50
Sensation = 5
Dexterity = 6
Agility = 5
Defense = 0
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)
	entitySpec, err := NewPlayerSpec(raws, "テストプレイヤー")
	require.NoError(t, err)

	// 基本コンポーネントの確認
	assert.NotNil(t, entitySpec.Name)
	assert.NotNil(t, entitySpec.Player)

	// SpriteRenderコンポーネントの確認
	assert.NotNil(t, entitySpec.SpriteRender, "SpriteRenderコンポーネントが設定されていない")
	assert.Equal(t, "field", entitySpec.SpriteRender.SpriteSheetName, "SpriteSheetNameが正しくない")
	assert.Equal(t, "player", entitySpec.SpriteRender.SpriteKey, "SpriteKeyが正しくない")
	assert.Equal(t, rawschema.SpriteDepthPlayer, entitySpec.SpriteRender.Depth, "Depthが正しくない")
}

func TestGenerateMemberWithoutSprite(t *testing.T) {
	t.Parallel()
	str := `
[[Members]]
Name = "スプライトなしキャラ"
id = "スプライトなしキャラ"
Player = true
[Members.Abilities]
Vitality = 50
Strength = 50
Sensation = 5
Dexterity = 6
Agility = 5
Defense = 0
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	// 現在の実装ではスプライト情報なしでも生成される（空文字列が設定される）
	entitySpec, err := NewPlayerSpec(raws, "スプライトなしキャラ")
	require.NoError(t, err)
	assert.NotNil(t, entitySpec.SpriteRender)
	assert.Empty(t, entitySpec.SpriteRender.SpriteSheetName)
	assert.Empty(t, entitySpec.SpriteRender.SpriteKey)
}

func TestGenerateMaterialWithSprite(t *testing.T) {
	t.Parallel()
	str := `
[[Items]]
Name = "テスト素材"
id = "テスト素材"
Description = "スプライト付き素材"
SpriteSheetName = "field"
SpriteKey = "field_item"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)
	entitySpec, err := NewItemSpec(raws, "テスト素材")
	require.NoError(t, err)

	// 基本コンポーネントの確認
	assert.NotNil(t, entitySpec.Name)
	assert.NotNil(t, entitySpec.Description)

	// SpriteRenderコンポーネントの確認
	assert.NotNil(t, entitySpec.SpriteRender, "SpriteRenderコンポーネントが設定されていない")
	assert.Equal(t, "field", entitySpec.SpriteRender.SpriteSheetName, "SpriteSheetNameが正しくない")
	assert.Equal(t, "field_item", entitySpec.SpriteRender.SpriteKey, "SpriteKeyが正しくない")
	assert.Equal(t, rawschema.SpriteDepthItem, entitySpec.SpriteRender.Depth, "Depthが正しくない")
}

func TestGenerateMaterialWithoutSprite(t *testing.T) {
	t.Parallel()
	str := `
[[Items]]
Name = "スプライトなし素材"
id = "スプライトなし素材"
Description = "スプライトなし素材"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	// 現在の実装ではスプライト情報なしでも生成される（デフォルト値が設定される）
	entitySpec, err := NewItemSpec(raws, "スプライトなし素材")
	require.NoError(t, err)
	assert.NotNil(t, entitySpec.SpriteRender)
	assert.Equal(t, "field", entitySpec.SpriteRender.SpriteSheetName)
	assert.Equal(t, "field_item", entitySpec.SpriteRender.SpriteKey)
}

func TestLoadTilesFromRaw(t *testing.T) {
	t.Parallel()

	// テスト用のTOMLデータ（タイル定義を含む）
	tomlData := `
[[Tiles]]
Name = "TestFloor"
id = "TestFloor"
Description = "テスト用床タイル"

[[Tiles]]
Name = "TestWall"
id = "TestWall"
Description = "テスト用壁タイル"

[[Items]]
Name = "テストアイテム"
id = "テストアイテム"
Description = "テスト用"
`

	raws, err := DecodeRaws(tomlData)
	require.NoError(t, err, "raw.goからの読み込みに失敗")

	// 基本的なタイルが定義されていることを確認
	expectedTiles := []string{"TestFloor", "TestWall"}
	for _, tileName := range expectedTiles {
		_, err := GetTile(raws, tileName)
		assert.NoError(t, err, "タイル '%s' が見つかりません", tileName)
	}
}

func TestGenerateTileFromRaw(t *testing.T) {
	t.Parallel()

	tomlData := `
[[Tiles]]
Name = "GenerateTestFloor"
id = "GenerateTestFloor"
Description = "生成テスト用床タイル"
Passable = {}

[[Tiles]]
Name = "GenerateTestWall"
id = "GenerateTestWall"
Description = "生成テスト用壁タイル"
`

	raws, err := DecodeRaws(tomlData)
	require.NoError(t, err, "テストTOMLの読み込みに失敗")

	// 床タイルの取得をテスト
	floorTile, err := GetTile(raws, "GenerateTestFloor")
	require.NoError(t, err, "床タイルの取得に失敗")
	assert.NotNil(t, floorTile.Passable)

	// 壁タイルの取得をテスト
	wallTile, err := GetTile(raws, "GenerateTestWall")
	require.NoError(t, err, "壁タイルの取得に失敗")
	assert.Nil(t, wallTile.Passable)

	// 存在しないタイルのテスト（エラーが発生する）
	_, err = GetTile(raws, "NonExistent")
	assert.Error(t, err, "存在しないタイルでエラーが発生すべき")
}

// TestGenerateTileSpecFromRaw - TileSpecは削除されたためこのテストは不要

func TestTileHelperFunctionsFromRaw(t *testing.T) {
	t.Parallel()

	tomlData := `
[[Tiles]]
Name = "Helper1"
id = "Helper1"
Description = "ヘルパー関数テスト1"
Passable = {}

[[Tiles]]
Name = "Helper2"
id = "Helper2"
Description = "ヘルパー関数テスト2"
`

	raws, err := DecodeRaws(tomlData)
	require.NoError(t, err, "テストTOMLの読み込みに失敗")

	// GetTile のテスト（存在するタイル）
	tileRaw, err := GetTile(raws, "Helper1")
	require.NoError(t, err, "タイル取得に失敗")
	assert.NotNil(t, tileRaw.Passable)

	// GetTile のテスト（存在しないタイル）
	_, err = GetTile(raws, "NonExistent")
	assert.Error(t, err, "存在しないタイルでエラーが発生すべき")
}

func TestTilePropertiesFromRaw(t *testing.T) {
	t.Parallel()

	// Walkableフィールドのテスト
	tomlData := `
[[Tiles]]
Name = "EmptyLike"
id = "EmptyLike"
Description = "空のような性質"

[[Tiles]]
Name = "FloorLike"
id = "FloorLike"
Description = "床のような性質"
Passable = {}

[[Tiles]]
Name = "WallLike"
id = "WallLike"
Description = "壁のような性質"
`

	raws, err := DecodeRaws(tomlData)
	require.NoError(t, err, "テストTOMLの読み込みに失敗")

	testCases := []struct {
		name         string
		expectedWalk bool
	}{
		{"EmptyLike", false},
		{"FloorLike", true},
		{"WallLike", false},
	}

	for _, tc := range testCases {
		tile, err := GetTile(raws, tc.name)
		require.NoError(t, err, "タイル取得に失敗: %s", tc.name)
		actualWalk := tile.Passable != nil
		assert.Equal(t, tc.expectedWalk, actualWalk, "Walkableが期待値と一致しない: %s", tc.name)
	}
}

func TestLoadFromRealTileFile(t *testing.T) {
	t.Parallel()

	// 実際のraw.tomlファイルからタイル定義を読み込み
	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err, "実際のraw.tomlファイルの読み込みに失敗")

	// 基本的なタイルが定義されていることを確認
	expectedTiles := []string{"floor", "wall", "dirt"}
	for _, tileName := range expectedTiles {
		_, err := GetTile(raws, tileName)
		require.NoError(t, err, "タイル '%s' が実際のファイルで見つかりません", tileName)
	}

	// 実際のタイル取得テスト
	floorTile, err := GetTile(raws, "floor")
	require.NoError(t, err, "床タイル取得に失敗")
	assert.NotNil(t, floorTile.Passable)

	// 壁タイルテスト
	wallTile, err := GetTile(raws, "wall")
	require.NoError(t, err, "壁タイル取得に失敗")
	assert.Nil(t, wallTile.Passable)
}

func TestLoadWithUnknownFields(t *testing.T) {
	t.Parallel()

	// 未知のフィールドを含むTOMLデータ
	invalidToml := `
[[Items]]
Name = "テストアイテム"
id = "テストアイテム"
Description = "正常なアイテム"
UnknownField = "これは未知のフィールド"

[[UnknownSection]]
SomeField = "これは未知のセクション"
`

	_, err := DecodeRaws(invalidToml)
	require.ErrorIs(t, err, errUnknownTOMLKeys)
}

func TestLoadWithValidFields(t *testing.T) {
	t.Parallel()

	// 正常なTOMLデータ（既知のフィールドのみ）
	validToml := `
[[Items]]
Name = "テストアイテム"
id = "テストアイテム"
Description = "正常なアイテム"
SpriteSheetName = "test_sheet"
SpriteKey = "test_key"

[[Tiles]]
Name = "テストタイル"
id = "テストタイル"
Description = "正常なタイル"
`

	raws, err := DecodeRaws(validToml)
	require.NoError(t, err, "正常なTOMLでエラーが発生してはいけない")
	assert.Len(t, PtrSlice(raws.Items), 1, "アイテムが1つ読み込まれるべき")
	assert.Len(t, PtrSlice(raws.Tiles), 1, "タイルが1つ読み込まれるべき")
}

func TestItemWithAnimKeys(t *testing.T) {
	t.Parallel()
	str := `
[[Items]]
Name = "アニメーションアイテム"
id = "アニメーションアイテム"
Description = "2フレームアニメーションするアイテム"
SpriteSheetName = "field"
SpriteKey = "item_0"
AnimKeys = ["item_0", "item_1"]
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	// AnimKeysが正しく読み込まれていることを確認
	items := PtrSlice(raws.Items)
	assert.Len(t, items, 1)
	item := items[0]
	assert.Equal(t, []string{"item_0", "item_1"}, PtrSlice(item.AnimKeys))

	// NewItemSpecでAnimKeysがSpriteRenderに設定されることを確認
	entitySpec, err := NewItemSpec(raws, "アニメーションアイテム")
	require.NoError(t, err)
	assert.NotNil(t, entitySpec.SpriteRender)
	assert.Equal(t, []string{"item_0", "item_1"}, entitySpec.SpriteRender.AnimKeys)
}

func TestItemWithoutAnimKeys(t *testing.T) {
	t.Parallel()
	str := `
[[Items]]
Name = "静的アイテム"
id = "静的アイテム"
Description = "アニメーションしないアイテム"
SpriteSheetName = "field"
SpriteKey = "static_item"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	// AnimKeysが指定されていない場合はnil
	item := PtrSlice(raws.Items)[0]
	assert.Nil(t, item.AnimKeys)

	// NewItemSpecでもAnimKeysはnil
	entitySpec, err := NewItemSpec(raws, "静的アイテム")
	require.NoError(t, err)
	assert.NotNil(t, entitySpec.SpriteRender)
	assert.Nil(t, entitySpec.SpriteRender.AnimKeys)
}

func TestMemberWithAnimKeys(t *testing.T) {
	t.Parallel()
	str := `
[[Members]]
Name = "アニメーションキャラ"
id = "アニメーションキャラ"
Player = true
SpriteSheetName = "field"
SpriteKey = "player_0"
AnimKeys = ["player_0", "player_1"]
[Members.Abilities]
Vitality = 50
Strength = 50
Sensation = 5
Dexterity = 6
Agility = 5
Defense = 0
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	// AnimKeysが正しく読み込まれていることを確認
	members := PtrSlice(raws.Members)
	assert.Len(t, members, 1)
	member := members[0]
	assert.Equal(t, []string{"player_0", "player_1"}, PtrSlice(member.AnimKeys))

	// NewPlayerSpecでAnimKeysがSpriteRenderに設定されることを確認
	entitySpec, err := NewPlayerSpec(raws, "アニメーションキャラ")
	require.NoError(t, err)
	assert.NotNil(t, entitySpec.SpriteRender)
	assert.Equal(t, []string{"player_0", "player_1"}, entitySpec.SpriteRender.AnimKeys)
}

func TestMemberWithoutAnimKeys(t *testing.T) {
	t.Parallel()
	str := `
[[Members]]
Name = "静的キャラ"
id = "静的キャラ"
Player = true
SpriteSheetName = "field"
SpriteKey = "static_player"
[Members.Abilities]
Vitality = 50
Strength = 50
Sensation = 5
Dexterity = 6
Agility = 5
Defense = 0
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	// AnimKeysが指定されていない場合はnil
	member := PtrSlice(raws.Members)[0]
	assert.Nil(t, member.AnimKeys)

	// NewPlayerSpecでもAnimKeysはnil
	entitySpec, err := NewPlayerSpec(raws, "静的キャラ")
	require.NoError(t, err)
	assert.NotNil(t, entitySpec.SpriteRender)
	assert.Nil(t, entitySpec.SpriteRender.AnimKeys)
}

func TestPropWithAnimKeys(t *testing.T) {
	t.Parallel()
	str := `
[[Props]]
Name = "アニメーションProp"
id = "アニメーションProp"
Description = "2フレームアニメーションする置物"
Passable = {}
SeeThrough = true
AnimKeys = ["fire_0_", "fire_1_"]

[Props.SpriteRender]
SpriteSheetName = "field"
SpriteKey = "fire_0_"
Depth = "decal"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	// AnimKeysが正しく読み込まれていることを確認
	props := PtrSlice(raws.Props)
	assert.Len(t, props, 1)
	prop := props[0]
	assert.Equal(t, []string{"fire_0_", "fire_1_"}, PtrSlice(prop.AnimKeys))

	// NewPropSpecでAnimKeysがSpriteRenderに設定されることを確認
	entitySpec, err := NewPropSpec(raws, "アニメーションProp")
	require.NoError(t, err)
	assert.NotNil(t, entitySpec.SpriteRender)
	assert.Equal(t, []string{"fire_0_", "fire_1_"}, entitySpec.SpriteRender.AnimKeys)
}

func TestPropWithoutAnimKeys(t *testing.T) {
	t.Parallel()
	str := `
[[Props]]
Name = "静的Prop"
id = "静的Prop"
Description = "アニメーションしない置物"
SeeThrough = true

[Props.SpriteRender]
SpriteSheetName = "field"
SpriteKey = "prop_table"
Depth = "decal"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	// AnimKeysが指定されていない場合はnil
	prop := PtrSlice(raws.Props)[0]
	assert.Nil(t, prop.AnimKeys)

	// NewPropSpecでもAnimKeysはnil
	entitySpec, err := NewPropSpec(raws, "静的Prop")
	require.NoError(t, err)
	assert.NotNil(t, entitySpec.SpriteRender)
	assert.Nil(t, entitySpec.SpriteRender.AnimKeys)
}

func TestNewTileSpec_移動コスト(t *testing.T) {
	t.Parallel()
	str := `
[[Tiles]]
id = "浅瀬"
Name = "浅瀬"
Description = "通れるが移動コストがある"
Passable = { Cost = 100 }
SeeThrough = true

[Tiles.SpriteRender]
SpriteSheetName = "tile"
SpriteKey = "water_shallow"
Depth = "floor"

[[Tiles]]
id = "床"
Name = "床"
Description = "移動コストが無い"
Passable = {}
SeeThrough = true

[Tiles.SpriteRender]
SpriteSheetName = "tile"
SpriteKey = "floor"
Depth = "floor"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	spec, err := NewTileSpec(raws, "浅瀬", 0, 0, nil)
	require.NoError(t, err)
	assert.Equal(t, &gc.Passage{Passable: true, Cost: 100}, spec.Passage)

	spec, err = NewTileSpec(raws, "床", 0, 0, nil)
	require.NoError(t, err)
	assert.Equal(t, &gc.Passage{Passable: true}, spec.Passage)
}

func TestPropWithHP(t *testing.T) {
	t.Parallel()
	str := `
[[Props]]
Name = "壊れるProp"
id = "壊れるProp"
Description = "破壊可能な置物"
SeeThrough = true
Hp = 20

[Props.SpriteRender]
SpriteSheetName = "field"
SpriteKey = "prop_table"
Depth = "decal"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	entitySpec, err := NewPropSpec(raws, "壊れるProp")
	require.NoError(t, err)
	assert.NotNil(t, entitySpec.HP)
	assert.Equal(t, 20, entitySpec.HP.Max)
	assert.Equal(t, 20, entitySpec.HP.Current)
	assert.NotNil(t, entitySpec.Interactable)
	assert.NotEmpty(t, entitySpec.Interactable.Interactions, "HPを持つPropにはInteractionsが設定されるべき")
	ok := entitySpec.Interactable.Interactions[0] == gc.InteractionMelee
	assert.True(t, ok, "HPを持つPropにはMeleeInteractionが設定されるべき")
}

func TestPropFromHP(t *testing.T) {
	t.Parallel()
	str := `
[[Props]]
Name = "木の机"
id = "木の机"
Description = "殴れば壊れる机"
SeeThrough = true
hp = 30

[Props.SpriteRender]
SpriteSheetName = "field"
SpriteKey = "prop_table"
Depth = "decal"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	entitySpec, err := NewPropSpec(raws, "木の机")
	require.NoError(t, err)
	require.NotNil(t, entitySpec.HP, "prop は hp から HP を得る")
	assert.Equal(t, 30, entitySpec.HP.Max)
	require.NotNil(t, entitySpec.Interactable)
	assert.Contains(t, entitySpec.Interactable.Interactions, gc.InteractionMelee, "全 prop は殴って壊せる")
}

func TestPropWithStorage(t *testing.T) {
	t.Parallel()
	str := `
[[Props]]
Name = "木箱"
id = "木箱"
Description = "古びた木箱"
SeeThrough = true
hp = 30

[Props.SpriteRender]
SpriteSheetName = "field"
SpriteKey = "wooden_chest"
Depth = "rug"

[Props.Storage]
MaxWeight = "20 kg"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	entitySpec, err := NewPropSpec(raws, "木箱")
	require.NoError(t, err)

	assert.NotNil(t, entitySpec.StorageCapacity, "Storage付きPropにはStorageCapacityコンポーネントが設定されるべき")
	assert.Equal(t, consts.MustParseWeight("20 kg"), entitySpec.StorageCapacity.Max)

	require.NotNil(t, entitySpec.Interactable, "Storage付きPropにはInteractableが設定されるべき")
	assert.Contains(t, entitySpec.Interactable.Interactions, gc.InteractionStorage, "Storage付きPropにはStorageInteractionが設定されるべき")
	assert.Contains(t, entitySpec.Interactable.Interactions, gc.InteractionMelee, "全 prop は殴って壊せる")
}

func TestPropWithWarpPrev(t *testing.T) {
	t.Parallel()
	str := `
[[Props]]
Name = "上り階段"
id = "上り階段"
Description = "1つ上の階層へ戻るポータル"
Passable = {}
SeeThrough = true

[Props.SpriteRender]
SpriteSheetName = "field"
SpriteKey = "warp_next_0"
Depth = "decal"

[Props.WarpPrevTrigger]
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	entitySpec, err := NewPropSpec(raws, "上り階段")
	require.NoError(t, err)

	require.NotNil(t, entitySpec.Interactable, "WarpPrevTrigger付きPropにはInteractableが設定されるべき")
	assert.Contains(t, entitySpec.Interactable.Interactions, gc.InteractionPortalPrev,
		"WarpPrevTrigger付きPropは InteractionPortalPrev を持つべき")
}

func TestPropWithoutStorage(t *testing.T) {
	t.Parallel()
	str := `
[[Props]]
Name = "テーブル"
id = "テーブル"
Description = "普通のテーブル"
SeeThrough = true

[Props.SpriteRender]
SpriteSheetName = "field"
SpriteKey = "table"
Depth = "decal"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	entitySpec, err := NewPropSpec(raws, "テーブル")
	require.NoError(t, err)

	assert.Nil(t, entitySpec.StorageCapacity, "Storage定義のないPropにはStorageCapacityコンポーネントが設定されないべき")
}

func TestMemberCombatPolicy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		combatPolicy    string
		expectedDefault rawschema.CombatPolicyType
		expectedCurrent rawschema.CombatPolicyType
	}{
		{"attack", string(rawschema.Attack), rawschema.Attack, rawschema.Attack},
		{"ignore", string(rawschema.Ignore), rawschema.Ignore, rawschema.Ignore},
		{"evade", string(rawschema.Evade), rawschema.Evade, rawschema.Evade},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			toml := `
[[Members]]
Name = "テスト敵"
id = "テスト敵"
SpriteSheetName = "field"
SpriteKey = "enemy"
AnimKeys = ["enemy_0", "enemy_1"]
CombatPolicy = "` + tt.combatPolicy + `"
[Members.Abilities]
Vitality = 10
Strength = 5
Sensation = 3
Dexterity = 3
Agility = 3
Defense = 2
`
			raws, err := DecodeRaws(toml)
			require.NoError(t, err)

			entitySpec, err := NewMemberSpec(raws, "テスト敵")
			require.NoError(t, err)
			require.NotNil(t, entitySpec.SoloAI)
			solo := entitySpec.SoloAI
			assert.Equal(t, tt.expectedDefault, solo.CombatDefault)
			assert.Equal(t, tt.expectedCurrent, solo.CombatCurrent)
		})
	}
}

func TestMemberCombatPolicyUnset(t *testing.T) {
	t.Parallel()

	str := `
[[Members]]
Name = "態度なし"
id = "態度なし"
SpriteSheetName = "field"
SpriteKey = "enemy"
AnimKeys = ["enemy_0"]
[Members.Abilities]
Vitality = 10
Strength = 5
Sensation = 3
Dexterity = 3
Agility = 3
Defense = 2
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	entitySpec, err := NewMemberSpec(raws, "態度なし")
	require.NoError(t, err)
	require.NotNil(t, entitySpec.SoloAI)
	assert.Equal(t, rawschema.Attack, entitySpec.SoloAI.CombatDefault)
}

func TestMemberMovementPattern(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		strategy string
		expected rawschema.MovementPatternType
	}{
		{"random", "random", rawschema.Random},
		{"stationary", "stationary", rawschema.Stationary},
		{"wander", "wander", rawschema.Wander},
		{"patrol", "patrol", rawschema.Patrol},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			toml := `
[[Members]]
Name = "テスト敵"
id = "テスト敵"
SpriteSheetName = "field"
SpriteKey = "enemy"
AnimKeys = ["enemy_0"]
movementPattern = "` + tt.strategy + `"
[Members.Abilities]
Vitality = 10
Strength = 5
Sensation = 3
Dexterity = 3
Agility = 3
Defense = 2
`
			raws, err := DecodeRaws(toml)
			require.NoError(t, err)

			entitySpec, err := NewMemberSpec(raws, "テスト敵")
			require.NoError(t, err)
			require.NotNil(t, entitySpec.SoloAI)
			assert.Equal(t, tt.expected, entitySpec.SoloAI.Movement)
		})
	}
}

func TestNewEnemySpec(t *testing.T) {
	t.Parallel()

	str := `
[[Members]]
Name = "テスト敵"
id = "テスト敵"
SpriteSheetName = "field"
SpriteKey = "enemy"
[Members.Abilities]
Vitality = 10
Strength = 5
Sensation = 3
Dexterity = 3
Agility = 3
Defense = 2
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	spec, err := NewEnemySpec(raws, "テスト敵")
	require.NoError(t, err)
	assert.NotNil(t, spec.FactionEnemy, "敵は敵派閥に属する")
	assert.Nil(t, spec.Player, "敵はPlayerではない")
}

func TestNewTileSpec(t *testing.T) {
	t.Parallel()

	str := `
[[Tiles]]
Name = "test_floor"
id = "test_floor"
Description = "テスト床"
Passable = {}
SeeThrough = true
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	spec, err := NewTileSpec(raws, "test_floor", 5, 10, nil)
	require.NoError(t, err)
	assert.Equal(t, i18n.Msgid("test_floor"), spec.Name.Name)
	assert.NotNil(t, spec.GridElement)
	assert.Equal(t, &gc.Passage{Passable: true}, spec.Passage, "通行可能なタイルは素通りの通り方を持つ")
	assert.Equal(t, &gc.Visibility{SeeThrough: true}, spec.Visibility, "視界を遮らないタイルは見通せる")
}

func TestNewTileSpec_通り方を省いた壁(t *testing.T) {
	t.Parallel()

	str := `
[[Tiles]]
Name = "test_wall"
id = "test_wall"
Description = "テスト壁"
SeeThrough = false
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	spec, err := NewTileSpec(raws, "test_wall", 3, 7, nil)
	require.NoError(t, err)
	assert.Equal(t, &gc.Passage{}, spec.Passage, "壁タイルは通れない")
	assert.Equal(t, &gc.Visibility{}, spec.Visibility, "壁タイルは見通せない")
}

func TestTileIsTall_実データで描画順が高さのあるタイルだけが高い(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	var tall []string
	for _, tile := range PtrSlice(raws.Tiles) {
		if TileIsTall(tile) {
			tall = append(tall, tile.Id)
		}
	}
	want := append([]string{"wall", "dwall", "void"}, wallMaterialTiles()...)
	assert.ElementsMatch(t, want, tall)
}

func TestNewTileSpec_WithAutoTileIndex(t *testing.T) {
	t.Parallel()

	str := `
[[Tiles]]
Name = "auto_tile"
id = "auto_tile"
Description = "オートタイル"

[Tiles.SpriteRender]
SpriteSheetName = "field"
SpriteKey = "wall"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	spec, err := NewTileSpec(raws, "auto_tile", 0, 0, new(5))
	require.NoError(t, err)
	assert.Equal(t, "wall_5", spec.SpriteRender.SpriteKey)
}

func TestGetItemTable(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)

	// ItemTablesが存在する場合のテスト
	if len(PtrSlice(raws.ItemTables)) > 0 {
		tableID := PtrSlice(raws.ItemTables)[0].Id
		table, err := GetItemTable(raws, tableID)
		require.NoError(t, err)
		assert.Equal(t, tableID, table.Id)
	}

	// 存在しないテーブル
	_, err = GetItemTable(raws, "存在しないテーブル")
	assert.Error(t, err)
}

func TestGetEnemyTable(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)

	// EnemyTablesが存在する場合のテスト
	if len(PtrSlice(raws.EnemyTables)) > 0 {
		tableID := PtrSlice(raws.EnemyTables)[0].Id
		table, err := GetEnemyTable(raws, tableID)
		require.NoError(t, err)
		assert.Equal(t, tableID, table.Id)
	}

	// 存在しないテーブル
	_, err = GetEnemyTable(raws, "存在しないテーブル")
	assert.Error(t, err)
}

func TestItemName_存在するIDは表示名を返す(t *testing.T) {
	t.Parallel()

	str := `
[[Items]]
Name = "回復薬"
id = "item_heal"
Description = "半分程度回復する"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	assert.Equal(t, i18n.Msgid("回復薬"), ItemName(raws, "item_heal"))
}

func TestItemName_存在しないIDはIDをそのまま返す(t *testing.T) {
	t.Parallel()

	raws, err := DecodeRaws("")
	require.NoError(t, err)

	assert.Equal(t, i18n.Msgid("存在しないID"), ItemName(raws, "存在しないID"))
}

func TestFindMember_存在しないIDはKeyNotFoundErrorになる(t *testing.T) {
	t.Parallel()

	raws, err := DecodeRaws("")
	require.NoError(t, err)

	_, err = FindMember(raws, "存在しないメンバー")
	require.Error(t, err)

	var keyErr KeyNotFoundError
	require.ErrorAs(t, err, &keyErr)
	assert.Equal(t, "存在しないメンバー", keyErr.Key)
	assert.Equal(t, "Members", keyErr.Collection)
}

func TestFindMember_存在するIDはメンバーを返す(t *testing.T) {
	t.Parallel()

	raws := rawschema.Raws{Members: &[]rawschema.Member{{Id: "主人公"}}}

	got, err := FindMember(raws, "主人公")
	require.NoError(t, err)
	assert.Equal(t, "主人公", got.Id)
}

func TestPlayerMemberID_player持ちのIDを返す(t *testing.T) {
	t.Parallel()

	isPlayer := true
	raws := rawschema.Raws{Members: &[]rawschema.Member{
		{Id: "村人"},
		{Id: "主人公", Player: &isPlayer},
	}}

	got, err := PlayerMemberID(raws)
	require.NoError(t, err)
	assert.Equal(t, "主人公", got)
}

func TestPlayerMemberID_player持ちが無ければerrPlayerMemberMissing(t *testing.T) {
	t.Parallel()

	notPlayer := false
	raws := rawschema.Raws{Members: &[]rawschema.Member{
		{Id: "村人"},
		{Id: "商人", Player: &notPlayer},
	}}

	_, err := PlayerMemberID(raws)
	require.ErrorIs(t, err, errPlayerMemberMissing)
}

func TestFindSpriteSheet_存在しないIDはKeyNotFoundErrorになる(t *testing.T) {
	t.Parallel()

	raws, err := DecodeRaws("")
	require.NoError(t, err)

	_, err = FindSpriteSheet(raws, "存在しないシート")
	require.Error(t, err)

	var keyErr KeyNotFoundError
	require.ErrorAs(t, err, &keyErr)
	assert.Equal(t, "存在しないシート", keyErr.Key)
	assert.Equal(t, "SpriteSheets", keyErr.Collection)
}

func TestMemberMovementPatternUnset(t *testing.T) {
	t.Parallel()

	str := `
[[Members]]
Name = "パターンなし"
id = "パターンなし"
SpriteSheetName = "field"
SpriteKey = "enemy"
AnimKeys = ["enemy_0"]
[Members.Abilities]
Vitality = 10
Strength = 5
Sensation = 3
Dexterity = 3
Agility = 3
Defense = 2
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	entitySpec, err := NewMemberSpec(raws, "パターンなし")
	require.NoError(t, err)
	require.NotNil(t, entitySpec.SoloAI)
	assert.Empty(t, entitySpec.SoloAI.Movement)
}

// TestNewItemSpec_材質と重さから燃料を導く は、可燃な材質のアイテムが材質のkgあたり熱量×重量kgで
// 燃料になり、不燃の材質や材質未指定は燃料を持たないことを確認する。
func TestNewItemSpec_材質と重さから燃料を導く(t *testing.T) {
	t.Parallel()
	str := `
[[Items]]
name = "wood log"
id = "wood_log"
weight = "3 kg"
material = "wood"

[[Items]]
name = "iron bar"
id = "iron_bar"
weight = "2 kg"
material = "metal"

[[Items]]
name = "no material"
id = "no_mat"
weight = "1 kg"
`
	raws, err := DecodeRaws(str)
	require.NoError(t, err)

	// 熱量は保持せず材質と重量から導くので、ここでは材質の付与だけを確かめる。
	// 熱量の算出は query.HeatOf のテストで担う
	wood, err := NewItemSpec(raws, "wood_log")
	require.NoError(t, err)
	require.NotNil(t, wood.Material, "材質を明示したアイテムは Material を持つ")
	assert.Equal(t, "wood", wood.Material.Kind)

	iron, err := NewItemSpec(raws, "iron_bar")
	require.NoError(t, err)
	require.NotNil(t, iron.Material, "不燃の材質も Material は付く")
	assert.Equal(t, "metal", iron.Material.Kind)

	none, err := NewItemSpec(raws, "no_mat")
	require.NoError(t, err)
	assert.Nil(t, none.Material, "材質未指定は Material を持たない")
}

func TestDecodeRaws_TOML構文エラーはエラーを返す(t *testing.T) {
	t.Parallel()

	// 配列テーブルの閉じ括弧が1つ欠けており、TOMLの構文として壊れている
	brokenToml := `
[[Items]
Name = "壊れたアイテム"
id = "壊れたアイテム"
`
	_, err := DecodeRaws(brokenToml)
	require.ErrorIs(t, err, errTOMLDecode)
	var parseErr toml.ParseError
	require.ErrorAs(t, err, &parseErr)
}

func TestTileSpawn_実データ(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	got := map[string]rawschema.TileSpawn{}
	for _, tl := range PtrSlice(raws.Tiles) {
		if tl.Spawn != nil {
			got[tl.Id] = *tl.Spawn
		}
	}
	want := map[string]rawschema.TileSpawn{
		"dirt":             {Autotile: true},
		"dirt_orange":      {Autotile: true},
		"dirt_tundra":      {Autotile: true},
		"dirt_peat":        {Autotile: true},
		"dirt_ash":         {Autotile: true},
		"crater_ground":    {Autotile: true},
		"scorched_ground":  {Autotile: true},
		"floor":            {Autotile: true},
		"floor_wood":       {Autotile: true},
		"road":             {Autotile: true},
		"grass_green":      {Autotile: true},
		"dwall":            {Autotile: true},
		"brick_cyan":       {Autotile: true},
		"cobble_teal":      {Autotile: true},
		"cobble_gold":      {Autotile: true},
		"brick_gray":       {Autotile: true},
		"cobble_cream":     {Autotile: true},
		"brick_blue":       {Autotile: true},
		"grass_olive":      {Autotile: true},
		"cobble_red":       {Autotile: true},
		"brick_navy":       {Autotile: true},
		"cobble_purple":    {Autotile: true},
		"cobble_slate":     {Autotile: true},
		"sand_pink":        {Autotile: true},
		"brick_amber":      {Autotile: true},
		"smooth_cream":     {Autotile: true},
		"sand_orange":      {Autotile: true},
		"brick_terracotta": {Autotile: true},
		"smooth_white":     {Autotile: true},
		"sand_red":         {Autotile: true},
		"brick_beige":      {Autotile: true},
		"smooth_teal":      {Autotile: true},
		"sand_slate":       {Autotile: true},
		"brick_rust":       {Autotile: true},
		"smooth_bluegray":  {Autotile: true},
		"plank_orange":     {Autotile: true},
		"plank_brown":      {Autotile: true},
		"pier_plank":       {Autotile: true},
		"plank_navy":       {Autotile: true},
		"plank_blue":       {Autotile: true},
		"wall":             {Tile: new("dwall"), Autotile: true},
		"void":             {Autotile: false},
	}
	for _, id := range wallMaterialTiles() {
		want[id] = rawschema.TileSpawn{Autotile: true}
	}
	assert.Equal(t, want, got)
}

func TestTileShelter_実データ(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	got := map[string]rawschema.Shelter{}
	tiles := PtrSlice(raws.Tiles)
	for i := range tiles {
		if s := TileShelter(tiles[i]); s != rawschema.Outdoor {
			got[tiles[i].Id] = s
		}
	}
	assert.Equal(t, map[string]rawschema.Shelter{
		"bath_water":      rawschema.Indoor,
		"floor":           rawschema.Indoor,
		"floor_concrete":  rawschema.Indoor,
		"floor_linoleum":  rawschema.Indoor,
		"floor_tatami":    rawschema.Indoor,
		"floor_tile":      rawschema.Indoor,
		"floor_wood":      rawschema.Indoor,
		"plank_blue":      rawschema.Indoor,
		"plank_brown":     rawschema.Indoor,
		"plank_navy":      rawschema.Indoor,
		"plank_orange":    rawschema.Indoor,
		"smooth_bluegray": rawschema.Indoor,
		"smooth_cream":    rawschema.Indoor,
		"smooth_teal":     rawschema.Indoor,
		"smooth_white":    rawschema.Indoor,
	}, got)
}

func TestTileEnvironmentOf(t *testing.T) {
	t.Parallel()

	t.Run("FoliageとSnowMeltPercentを省くとゼロ値", func(t *testing.T) {
		t.Parallel()
		got := TileEnvironmentOf(rawschema.Tile{})
		assert.Equal(t, gc.TileEnvironment{Shelter: rawschema.Outdoor}, got)
	})

	t.Run("FoliageとSnowMeltPercentを指定すると反映する", func(t *testing.T) {
		t.Parallel()
		indoor := rawschema.Indoor
		foliage := "forest"
		snowMelt := 50
		got := TileEnvironmentOf(rawschema.Tile{Shelter: &indoor, Foliage: &foliage, SnowMeltPercent: &snowMelt})
		assert.Equal(t, gc.TileEnvironment{Shelter: rawschema.Indoor, Foliage: "forest", SnowMeltPercent: 50}, got)
	})
}

func TestTiles_オートタイルの絵しか無いタイルは生成でオートタイルにする(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	exists := func(name string) bool {
		_, err := fs.Stat(assets.FS, "file/textures/tiles/"+name+"_.png")
		return err == nil
	}
	var missing []string
	for _, tl := range PtrSlice(raws.Tiles) {
		key := tl.SpriteRender.SpriteKey
		if exists(key+"_0") && !exists(key) && (tl.Spawn == nil || !tl.Spawn.Autotile) {
			missing = append(missing, tl.Id)
		}
	}
	assert.Empty(t, missing)
}

// wallMaterialTiles は DawnLike の壁のオートタイルの行の id を返す。素材ごとに明るさ4段
func wallMaterialTiles() []string {
	var ids []string
	for _, m := range []string{"stone", "rubble", "siding", "plaster", "pillar", "cobble", "board", "concrete", "wood", "brick", "reed", "ice"} {
		for n := 1; n <= 4; n++ {
			ids = append(ids, fmt.Sprintf("wall_%s_%d", m, n))
		}
	}
	return ids
}

func TestWallMaterialTiles_dwallと同じ描画順と通れなさと視界で並ぶ(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	dwall, err := GetTile(raws, "dwall")
	require.NoError(t, err)
	type traits struct {
		depth              rawschema.SpriteDepth
		impassable, opaque bool
	}
	want := traits{dwall.SpriteRender.Depth, dwall.Passable == nil, !dwall.SeeThrough}
	for _, id := range wallMaterialTiles() {
		tile, err := GetTile(raws, id)
		require.NoError(t, err, id)
		assert.Equal(t, want, traits{tile.SpriteRender.Depth, tile.Passable == nil, !tile.SeeThrough}, id)
	}
}

func TestNewDecorSpec(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	spec, err := NewDecorSpec(raws, "grass")
	require.NoError(t, err)
	assert.Nil(t, spec.Prop, "置物を数える処理に入らない")
	assert.Equal(t, &gc.Decor{}, spec.Decor)
	assert.Equal(t, &gc.RawID{ID: "grass"}, spec.RawID)

	_, err = NewDecorSpec(raws, "no_such_decor")
	assert.ErrorIs(t, err, KeyNotFoundError{Key: "no_such_decor", Collection: "Decors"})
}

func TestGetRemains_無い跡の行はエラー(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	_, err = GetRemains(raws, "no_such_remains")
	assert.ErrorIs(t, err, KeyNotFoundError{Key: "no_such_remains", Collection: "Remains"})
}

func TestNewRemainsSpec_無い跡の行はエラー(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	_, err = NewRemainsSpec(raws, "no_such_remains", plane.Coord[consts.Tile]{})
	assert.ErrorIs(t, err, KeyNotFoundError{Key: "no_such_remains", Collection: "Remains"})
}

func TestNewRemainsSpec_座標から決定的に形を選ぶ(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	remains, err := GetRemains(raws, "red_blood_stain")
	require.NoError(t, err)
	require.Greater(t, len(remains.SpriteKeys), 1, "複数の形を持つ跡であることが前提")

	spec, err := NewRemainsSpec(raws, "red_blood_stain", plane.Coord[consts.Tile]{X: 3, Y: 7})
	require.NoError(t, err)
	require.NotNil(t, spec.SpriteRender)
	assert.Equal(t, gc.EntitySpec{
		Name: &gc.Name{Name: i18n.Msgid(remains.Name)},
		SpriteRender: &gc.SpriteRender{
			SpriteSheetName: remains.SpriteSheetName,
			SpriteKey:       spec.SpriteRender.SpriteKey,
			Depth:           rawschema.SpriteDepthRemains,
			Shape:           rawschema.Flat,
		},
		Remains: &gc.Remains{},
	}, spec)

	pickKeys := func(coord func(i int) plane.Coord[consts.Tile]) map[string]struct{} {
		picked := map[string]struct{}{}
		for i := range 16 {
			spec1, err := NewRemainsSpec(raws, "red_blood_stain", coord(i))
			require.NoError(t, err)
			spec2, err := NewRemainsSpec(raws, "red_blood_stain", coord(i))
			require.NoError(t, err)
			assert.Equal(t, spec1.SpriteRender.SpriteKey, spec2.SpriteRender.SpriteKey, "同じ座標からは乱数を使わず常に同じ形を選ぶ")
			assert.Contains(t, remains.SpriteKeys, spec1.SpriteRender.SpriteKey, "選ぶ形は跡の行に登録された候補の中から")
			picked[spec1.SpriteRender.SpriteKey] = struct{}{}
		}
		return picked
	}
	alongX := pickKeys(func(i int) plane.Coord[consts.Tile] { return plane.Coord[consts.Tile]{X: consts.Tile(i), Y: 7} })
	assert.Greater(t, len(alongX), 1, "X が変わると違う形を選ぶ")
	alongY := pickKeys(func(i int) plane.Coord[consts.Tile] { return plane.Coord[consts.Tile]{X: 3, Y: consts.Tile(i)} })
	assert.Greater(t, len(alongY), 1, "Y が変わると違う形を選ぶ")
}

func TestFindThrow(t *testing.T) {
	t.Parallel()
	fire := rawschema.ElementFIRE
	venom := rawschema.ConditionTypeName("venom")
	raws := rawschema.Raws{Items: &[]rawschema.Item{
		{Id: "stone", Throw: &rawschema.Throw{Damage: 6, Accuracy: 70}},
		{Id: "grenade", Throw: &rawschema.Throw{Damage: 20, Accuracy: 75, Blast: &rawschema.Blast{Radius: 1}}},
		{Id: "flame", Throw: &rawschema.Throw{Damage: 25, Accuracy: 75, Blast: &rawschema.Blast{Radius: 2, Element: &fire}}},
		{Id: "poison", Throw: &rawschema.Throw{Damage: 10, Accuracy: 75, Blast: &rawschema.Blast{Radius: 1, Condition: &venom}}},
		{Id: "bread"},
	}}
	tests := []struct {
		name   string
		id     string
		want   gc.ThrowAttack
		wantOK bool
	}{
		{name: "爆風の無い物は値だけ写す", id: "stone", want: gc.ThrowAttack{Damage: 6, Accuracy: 70}, wantOK: true},
		{name: "属性を省いた爆風は無属性", id: "grenade", want: gc.ThrowAttack{Damage: 20, Accuracy: 75, Blast: &gc.Blast{Radius: 1, Element: rawschema.ElementNONE}}, wantOK: true},
		{name: "爆風の属性を写す", id: "flame", want: gc.ThrowAttack{Damage: 25, Accuracy: 75, Blast: &gc.Blast{Radius: 2, Element: rawschema.ElementFIRE}}, wantOK: true},
		{name: "爆風の不調を写す", id: "poison", want: gc.ThrowAttack{Damage: 10, Accuracy: 75, Blast: &gc.Blast{Radius: 1, Element: rawschema.ElementNONE, Condition: "venom"}}, wantOK: true},
		{name: "投げの欄が無い物は無し", id: "bread", want: gc.ThrowAttack{}, wantOK: false},
		{name: "無い物は無し", id: "missing", want: gc.ThrowAttack{}, wantOK: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := FindThrow(raws, tt.id)
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFindEnergyMax(t *testing.T) {
	t.Parallel()
	maxAmount := 1500
	raws := rawschema.Raws{
		Items: &[]rawschema.Item{
			{Id: "lantern", EnergyStore: &rawschema.EnergyStore{Kind: rawschema.EnergyKindOil, Max: &maxAmount}},
			{Id: "coat"},
		},
		Props: &[]rawschema.Prop{
			{Id: "brazier", EnergyStore: &rawschema.EnergyStore{Kind: rawschema.EnergyKindHeat}},
		},
	}
	type found struct {
		Max int
		OK  bool
	}
	got := func(id string) found {
		m, ok := FindEnergyMax(raws, id)
		return found{m, ok}
	}
	assert.Equal(t, []found{{1500, true}, {0, false}, {0, false}, {0, false}},
		[]found{got("lantern"), got("brazier"), got("coat"), got("missing")},
		"上限を書いた行だけが上限を持つ")
}

func TestApplyEnergy_生成時はオフで量は書いた値か上限から決める(t *testing.T) {
	t.Parallel()
	maxAmount, initial := 1500, 20
	tests := []struct {
		name  string
		store *rawschema.EnergyStore
		want  gc.EnergyAmount
	}{
		{name: "生成時の量を書けばその量", store: &rawschema.EnergyStore{Kind: rawschema.EnergyKindOil, Max: &maxAmount, Initial: &initial}, want: 20},
		{name: "省けば上限まで", store: &rawschema.EnergyStore{Kind: rawschema.EnergyKindOil, Max: &maxAmount}, want: 1500},
		{name: "上限も無ければ0", store: &rawschema.EnergyStore{Kind: rawschema.EnergyKindHeat}, want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var spec gc.EntitySpec
			applyEnergy(&spec, &rawschema.Switch{}, tt.store, &rawschema.EnergyConsumer{Kind: tt.store.Kind, PerMinute: 1, Ignite: new(true)})
			assert.Equal(t, []any{gc.Switch{On: false}, gc.EnergyStore{Kind: tt.store.Kind, Amount: tt.want}, gc.EnergyConsumer{Kind: tt.store.Kind, PerMinute: 1, Ignite: true}},
				[]any{*spec.Switch, *spec.EnergyStore, *spec.EnergyConsumer})
		})
	}
}

func TestNewItemSpec_置く設備の収納は探し終えた状態で生まれる(t *testing.T) {
	t.Parallel()
	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)

	spec, err := NewItemSpec(raws, "deployable_storage")
	require.NoError(t, err)
	assert.Equal(t, &gc.Searched{}, spec.Searched)
}

func TestNewPropSpec_行から作る収納は探していない状態で生まれる(t *testing.T) {
	t.Parallel()
	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)

	spec, err := NewPropSpec(raws, "wooden_crate")
	require.NoError(t, err)
	assert.Nil(t, spec.Searched)
}

func TestNewItemSpec_置く設備は素通りの通り方と見通しを持つ(t *testing.T) {
	t.Parallel()
	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)

	spec, err := NewItemSpec(raws, "deployable_storage")
	require.NoError(t, err)
	assert.Equal(t, &gc.Passage{Passable: true}, spec.Passage)
	assert.Equal(t, &gc.Visibility{SeeThrough: true}, spec.Visibility)
}

func TestTiles_実データで床の高さのタイルだけが通れる(t *testing.T) {
	t.Parallel()
	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)

	for _, tile := range PtrSlice(raws.Tiles) {
		isFloor := tile.SpriteRender.Depth == rawschema.SpriteDepthFloor
		assert.Equal(t, isFloor, tile.Passable != nil, tile.Id)
	}
}

func TestTiles_実データで床の高さのタイルは見通せる(t *testing.T) {
	t.Parallel()
	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)

	for _, tile := range PtrSlice(raws.Tiles) {
		if tile.SpriteRender.Depth == rawschema.SpriteDepthFloor {
			assert.True(t, tile.SeeThrough, tile.Id)
		}
	}
}

// TestRaws_地形と置物の行は全て見通しを書く は raw.toml の地形と置物の全ての行が seeThrough を書くことを確かめる。
// Go の型へ読むと書き忘れは偽になり、CUE の必須でも落ちず、黙って視線を遮るため
func TestRaws_地形と置物の行は全て見通しを書く(t *testing.T) {
	t.Parallel()
	bs, err := assets.FS.ReadFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	var doc struct {
		Tiles []map[string]any `toml:"tiles"`
		Props []map[string]any `toml:"props"`
	}
	_, err = toml.Decode(string(bs), &doc)
	require.NoError(t, err)

	for table, rows := range map[string][]map[string]any{"tiles": doc.Tiles, "props": doc.Props} {
		require.NotEmpty(t, rows, table)
		for _, row := range rows {
			assert.Contains(t, row, "seeThrough", "%s %v は seeThrough を書く。大文字小文字も合わせる", table, row["id"])
		}
	}
}

// TestSpecs_地形と置物と置く設備は通り方と見通しを持つ は、生成の入口が全て通り方と見通しの値を持たせることを確かめる。
// 値を持たない地形や置物はどの判定にも入らず、壁が通れて見通せる側に黙って倒れるため
func TestSpecs_地形と置物と置く設備は通り方と見通しを持つ(t *testing.T) {
	t.Parallel()
	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)

	var missing []string
	check := func(kind, id string, spec gc.EntitySpec) {
		if spec.Passage == nil || spec.Visibility == nil {
			missing = append(missing, kind+" "+id)
		}
	}
	for _, tile := range PtrSlice(raws.Tiles) {
		spec, err := NewTileSpec(raws, tile.Id, 0, 0, nil)
		require.NoError(t, err, tile.Id)
		check("tile", tile.Id, spec)
	}
	for _, prop := range PtrSlice(raws.Props) {
		spec, err := NewPropSpec(raws, prop.Id)
		require.NoError(t, err, prop.Id)
		check("prop", prop.Id, spec)
	}
	for _, item := range PtrSlice(raws.Items) {
		if item.Deployable == nil {
			continue
		}
		spec, err := NewItemSpec(raws, item.Id)
		require.NoError(t, err, item.Id)
		check("deployable", item.Id, spec)
	}
	assert.Empty(t, missing)
}

func TestToolRequired(t *testing.T) {
	t.Parallel()
	yes, no := true, false
	tests := []struct {
		name string
		def  *rawschema.Disassembly
		want bool
	}{
		{"分解定義が無ければ道具は要らない", nil, false},
		{"道具が必須の欄が無ければ要らない", &rawschema.Disassembly{}, false},
		{"道具が必須でなければ要らない", &rawschema.Disassembly{ToolRequired: &no}, false},
		{"道具が必須なら要る", &rawschema.Disassembly{ToolRequired: &yes}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, ToolRequired(tt.def))
		})
	}
}

// キューブの車体を動かすときは空間索引を作り直さない。設備が通れて移動コストも無いことが、その前提になる
func TestNewItemSpec_実データの設備は全て通れて移動コストが無い(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	got := map[string]gc.Passage{}
	for _, item := range PtrSlice(raws.Items) {
		if item.Deployable == nil {
			continue
		}
		spec, err := NewItemSpec(raws, item.Id)
		require.NoError(t, err)
		require.NotNil(t, spec.Passage, item.Id)
		got[item.Id] = *spec.Passage
	}
	require.NotEmpty(t, got, "前提: 設備の行がある")
	for id, p := range got {
		assert.Equal(t, gc.Passage{Passable: true}, p, id)
	}
}
