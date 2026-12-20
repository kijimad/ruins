package lifecycle

import (
	"testing"

	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/rawschema"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpawnFieldItem(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// フィールドアイテムを生成
	item, err := SpawnFieldItem(world, "healing_potion", consts.Tile(5), consts.Tile(10), 1)
	require.NoError(t, err, "SpawnFieldItem should not return error")
	require.NotNil(t, item, "アイテムエンティティが生成されるべき")

	// Nameコンポーネントの確認
	require.True(t, world.Components.Name.Has(item), "Nameコンポーネントが必要")
	name := world.Components.Name.Get(item)
	assert.Equal(t, i18n.Msgid("Healing Potion"), name.Name, "アイテム名が正しくない")

	// GridElementコンポーネントの確認
	require.True(t, world.Components.GridElement.Has(item), "GridElementコンポーネントが必要")
	gridElement := world.Components.GridElement.Get(item)
	assert.Equal(t, consts.Tile(5), gridElement.X, "行位置が正しくない")
	assert.Equal(t, consts.Tile(10), gridElement.Y, "列位置が正しくない")

	// SpriteRenderコンポーネントの確認
	require.True(t, world.Components.SpriteRender.Has(item), "SpriteRenderコンポーネントが必要")
	sprite := world.Components.SpriteRender.Get(item)
	assert.Equal(t, "field", sprite.SpriteSheetName, "スプライトシート名が正しくない")
	assert.Equal(t, "healing_potion", sprite.SpriteKey, "スプライトキーが正しくない")
	assert.Equal(t, rawschema.SpriteDepthItem, sprite.Depth, "描画深度が正しくない")

	// LocationOnFieldコンポーネントの確認
	assert.True(t, world.Components.LocationOnField.Has(item), "LocationOnFieldコンポーネントが必要")

	// クリーンアップ
	world.ECS.RemoveEntity(item)
}

func TestSpawnMultipleFieldItems(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	// 複数のフィールドアイテムを生成
	items := []struct {
		itemName string
		row      consts.Tile
		col      consts.Tile
	}{
		{"healing_potion", consts.Tile(1), consts.Tile(1)},
		{"grenade", consts.Tile(2), consts.Tile(2)},
		{"raw_ruby", consts.Tile(3), consts.Tile(3)},
	}

	createdItems := make([]ecs.Entity, 0, len(items))

	for _, itemData := range items {
		item, err := SpawnFieldItem(world, rawschema.ItemId(itemData.itemName), itemData.row, itemData.col, 1)
		require.NoError(t, err, "SpawnFieldItem should not return error")
		createdItems = append(createdItems, item)

		// 位置の確認
		gridElement := world.Components.GridElement.Get(item)
		assert.Equal(t, itemData.row, gridElement.X, "行位置が正しくない")
		assert.Equal(t, itemData.col, gridElement.Y, "列位置が正しくない")
	}

	// フィールド上のアイテム数を確認
	fieldItemCount := 0
	fieldItemQuery := ecs.NewFilter2[gc.LocationOnField, gc.GridElement](world.ECS).Query()
	for fieldItemQuery.Next() {
		fieldItemCount++
	}

	assert.Equal(t, len(items), fieldItemCount, "フィールド上のアイテム数が正しくない")

	// クリーンアップ
	for _, item := range createdItems {
		world.ECS.RemoveEntity(item)
	}
}
