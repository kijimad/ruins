package mapplanner

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/stretchr/testify/require"

	"github.com/stretchr/testify/assert"
)

func TestSmallRoomPlanner(t *testing.T) {
	t.Parallel()

	t.Run("SmallRoomPlannerが正常に作成される", func(t *testing.T) {
		t.Parallel()
		width := consts.Tile(20)
		height := consts.Tile(20)

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", width, height, 12345)
		require.NoError(t, err)

		// チェーンが作成されていることを確認
		assert.NotNil(t, chain, "チェーンがnilである")
		assert.NotNil(t, chain.Starter, "Starterが設定されていない")
	})

	t.Run("SmallRoomPlannerでマップを生成", func(t *testing.T) {
		t.Parallel()
		width := consts.Tile(30)
		height := consts.Tile(30)

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", width, height, 12345)
		require.NoError(t, err)

		// ビルド実行
		chain.PlanData.RawMaster = CreateTestRawMaster()
		err = chain.Plan()
		require.NoError(t, err)

		// 実際のマップサイズを取得
		actualWidth := chain.PlanData.Level.TileWidth
		actualHeight := chain.PlanData.Level.TileHeight
		expectedCount := int(actualWidth) * int(actualHeight)
		assert.Len(t, chain.PlanData.Tiles, expectedCount, "タイル数が正しくない")

		// 部屋が生成されていることを確認
		assert.NotEmpty(t, chain.PlanData.Rooms, "部屋が生成されていない")

		// 床タイルが存在することを確認
		floorCount := 0
		wallCount := 0
		for _, tile := range chain.PlanData.Tiles {
			if tile.Passable != nil {
				floorCount++
			} else {
				wallCount++
			}
		}
		assert.Positive(t, floorCount, "床タイルが存在しない")
		assert.Positive(t, wallCount, "壁タイルが存在しない")

		// 床と壁の合計がタイル総数と一致することを確認（他のタイルタイプがない場合）
		// 廊下や特殊タイルがある場合はこのアサーションを調整
		assert.LessOrEqual(t, floorCount+wallCount, expectedCount, "タイルタイプの合計が総数を超えている")
	})

	t.Run("生成された部屋が有効な範囲内にある", func(t *testing.T) {
		t.Parallel()
		width := consts.Tile(25)
		height := consts.Tile(25)

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", width, height, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		err = chain.Plan()
		require.NoError(t, err)

		// 実際のマップサイズを取得
		actualWidth := chain.PlanData.Level.TileWidth
		actualHeight := chain.PlanData.Level.TileHeight

		// 各部屋が有効な範囲内にあることを確認
		for i, room := range chain.PlanData.Rooms {
			assert.GreaterOrEqual(t, int(room.Min.X), 0, "部屋%dのX1が負の値", i)
			assert.GreaterOrEqual(t, int(room.Min.Y), 0, "部屋%dのY1が負の値", i)
			assert.LessOrEqual(t, int(room.Max.X), int(actualWidth), "部屋%dのX2が幅を超えている", i)
			assert.LessOrEqual(t, int(room.Max.Y), int(actualHeight), "部屋%dのY2が高さを超えている", i)

			// 部屋のサイズが正しいことを確認
			assert.LessOrEqual(t, int(room.Min.X), int(room.Max.X), "部屋%dのX座標が逆転している", i)
			assert.LessOrEqual(t, int(room.Min.Y), int(room.Max.Y), "部屋%dのY座標が逆転している", i)
		}
	})

	t.Run("生成された部屋の内部が床タイルになっている", func(t *testing.T) {
		t.Parallel()
		width := consts.Tile(20)
		height := consts.Tile(20)

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", width, height, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		err = chain.Plan()
		require.NoError(t, err)

		// 各部屋の内部の少なくとも一部が床タイルであることを確認
		for i, room := range chain.PlanData.Rooms {
			// 部屋内に床タイルがあるか確認
			hasFloor := false
			for x := room.Min.X; x <= room.Max.X && !hasFloor; x++ {
				for y := room.Min.Y; y <= room.Max.Y && !hasFloor; y++ {
					idx := chain.PlanData.Level.CoordToIndex(plane.Coord[consts.Tile]{X: x, Y: y})
					if idx >= 0 && int(idx) < len(chain.PlanData.Tiles) {
						if chain.PlanData.Tiles[idx].Passable != nil {
							hasFloor = true
						}
					}
				}
			}
			assert.True(t, hasFloor, "部屋%dに床タイルが存在しない", i)
		}
	})

	t.Run("異なるサイズのマップで動作確認", func(t *testing.T) {
		t.Parallel()
		testCases := []struct {
			name   string
			width  consts.Tile
			height consts.Tile
		}{
			{"小さいマップ", 10, 10},
			{"中サイズマップ", 30, 30},
			{"大きいマップ", 50, 50},
			{"横長マップ", 40, 20},
			{"縦長マップ", 20, 40},
		}

		for _, tc := range testCases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", tc.width, tc.height, 12345)
				require.NoError(t, err)

				chain.PlanData.RawMaster = CreateTestRawMaster()
				err = chain.Plan()
				require.NoError(t, err)

				// 実際のマップサイズを取得
				actualWidth := chain.PlanData.Level.TileWidth
				actualHeight := chain.PlanData.Level.TileHeight
				expectedCount := int(actualWidth) * int(actualHeight)
				assert.Len(t, chain.PlanData.Tiles, expectedCount,
					"%sのタイル数が正しくない", tc.name)

				// 部屋が生成されていることを確認
				assert.NotEmpty(t, chain.PlanData.Rooms,
					"%sで部屋が生成されていない", tc.name)

				// 床タイルと壁タイルの両方が存在することを確認
				floorCount := 0
				wallCount := 0
				for _, tile := range chain.PlanData.Tiles {
					if tile.Passable != nil {
						floorCount++
					} else {
						wallCount++
					}
				}
				assert.Positive(t, floorCount,
					"%sで床タイルが生成されていない", tc.name)
				assert.Positive(t, wallCount,
					"%sで壁タイルが生成されていない", tc.name)

				// 床+壁でタイル総数と一致することを確認
				assert.Equal(t, expectedCount, floorCount+wallCount,
					"%sで床+壁がタイル総数と一致しない", tc.name)
			})
		}
	})

	t.Run("廊下が生成されている", func(t *testing.T) {
		t.Parallel()
		width := consts.Tile(30)
		height := consts.Tile(30)

		chain, err := newLayoutChain(*CreateTestRawMaster(), "small_room", width, height, 12345)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		err = chain.Plan()
		require.NoError(t, err)

		// 廊下が生成されていることを確認
		// LineCorridorPlannerの仕様により、部屋が2つ以上ある場合は廊下が生成される
		if len(chain.PlanData.Rooms) >= 2 {
			assert.NotEmpty(t, chain.PlanData.Corridors, "部屋が2つ以上あるのに廊下が生成されていない")
		}
	})
}
