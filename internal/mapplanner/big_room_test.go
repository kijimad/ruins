package mapplanner

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBigRoomPlanner(t *testing.T) {
	t.Parallel()

	width, height := consts.Tile(20), consts.Tile(20)
	seed := uint64(12345)

	chain, err := newLayoutChain(*CreateTestRawMaster(), "big_room", width, height, seed)
	require.NoError(t, err)
	chain.PlanData.RawMaster = CreateTestRawMaster()
	err = chain.Plan()
	require.NoError(t, err)

	// 部屋が1つだけ生成されることを確認
	require.Len(t, chain.PlanData.Rooms, 1, "期待される部屋数と異なる")

	// 生成された部屋のサイズを確認
	room := chain.PlanData.Rooms[0]
	expectedMinWidth := int(width) - 6 // margin * 2 + 境界
	expectedMinHeight := int(height) - 6

	actualWidth := int(room.Width())
	actualHeight := int(room.Height())

	assert.GreaterOrEqual(t, actualWidth, expectedMinWidth, "部屋の幅が小さすぎる")
	assert.GreaterOrEqual(t, actualHeight, expectedMinHeight, "部屋の高さが小さすぎる")

	// 床と壁の両方が存在することを確認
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

	t.Logf("床タイル: %d, 壁タイル: %d", floorCount, wallCount)
}

func TestBigRoomVariations(t *testing.T) {
	t.Parallel()

	// 異なるシードで複数回テストして、各バリエーションが出ることを確認
	seeds := []uint64{1, 42, 123, 456, 789, 1024, 2048, 3333, 5000, 9999}

	variantCounts := make(map[string]int)

	for _, seed := range seeds {
		chain, err := newLayoutChain(*CreateTestRawMaster(), "big_room", 20, 20, seed)
		require.NoError(t, err)
		chain.PlanData.RawMaster = CreateTestRawMaster()
		err = chain.Plan()
		require.NoError(t, err)

		// 部屋が1つ生成されることを確認
		assert.Len(t, chain.PlanData.Rooms, 1, "Seed %d: 部屋数が想定と異なる", seed)

		// タイル構成を分析してバリエーションを推測
		wallCount := 0
		floorCount := 0

		for _, tile := range chain.PlanData.Tiles {
			if tile.Passable != nil {
				floorCount++
			} else {
				wallCount++
			}
		}

		// 壁と床の比率から大まかなバリエーションを判定
		ratio := float64(wallCount) / float64(wallCount+floorCount)
		var variantType string

		switch {
		case ratio <= 0.25:
			variantType = "basic"
		case ratio <= 0.35:
			variantType = "pillars_obstacles_platform"
		default:
			variantType = "maze"
		}

		variantCounts[variantType]++

		t.Logf("Seed %d: walls=%d, floors=%d, ratio=%.3f, type=%s",
			seed, wallCount, floorCount, ratio, variantType)
	}

	// 複数のバリエーションが生成されていることを確認
	assert.GreaterOrEqual(t, len(variantCounts), 2, "複数のバリエーションが生成されるべき: %v", variantCounts)

	t.Logf("Variant distribution: %v", variantCounts)
}

func TestBigRoomPlannerBoundaries(t *testing.T) {
	t.Parallel()

	// 部屋の内部が床、部屋の四周が壁になっているか確認
	width, height := consts.Tile(20), consts.Tile(20)
	seed := uint64(11111)

	chain, err := newLayoutChain(*CreateTestRawMaster(), "big_room", width, height, seed)
	require.NoError(t, err)
	chain.PlanData.RawMaster = CreateTestRawMaster()
	err = chain.Plan()
	require.NoError(t, err)
	require.Len(t, chain.PlanData.Rooms, 1)

	room := chain.PlanData.Rooms[0]

	// 部屋の内部が床になっているか
	for x := room.Min.X; x <= room.Max.X; x++ {
		for y := room.Min.Y; y <= room.Max.Y; y++ {
			idx := chain.PlanData.Level.CoordToIndex(plane.Coord[consts.Tile]{X: x, Y: y})
			require.Equal(t, "floor", chain.PlanData.Tiles[idx].Name,
				"部屋内部[%d,%d]が床でない", x, y)
		}
	}

	// 部屋の四周（コーナー含む）が壁になっているか
	for y := room.Min.Y - 1; y <= room.Max.Y+1; y++ {
		if y < 0 || int(y) >= int(height) {
			continue
		}
		// 左辺
		if x := room.Min.X - 1; x >= 0 {
			idx := chain.PlanData.Level.CoordToIndex(plane.Coord[consts.Tile]{X: x, Y: y})
			require.Equal(t, "wall", chain.PlanData.Tiles[idx].Name,
				"部屋左辺壁[%d,%d]が壁でない", x, y)
		}
		// 右辺
		if x := room.Max.X + 1; int(x) < int(width) {
			idx := chain.PlanData.Level.CoordToIndex(plane.Coord[consts.Tile]{X: x, Y: y})
			require.Equal(t, "wall", chain.PlanData.Tiles[idx].Name,
				"部屋右辺壁[%d,%d]が壁でない", x, y)
		}
	}
	for x := room.Min.X; x <= room.Max.X; x++ {
		// 上辺
		if y := room.Min.Y - 1; y >= 0 {
			idx := chain.PlanData.Level.CoordToIndex(plane.Coord[consts.Tile]{X: x, Y: y})
			require.Equal(t, "wall", chain.PlanData.Tiles[idx].Name,
				"部屋上辺壁[%d,%d]が壁でない", x, y)
		}
		// 下辺
		if y := room.Max.Y + 1; int(y) < int(height) {
			idx := chain.PlanData.Level.CoordToIndex(plane.Coord[consts.Tile]{X: x, Y: y})
			require.Equal(t, "wall", chain.PlanData.Tiles[idx].Name,
				"部屋下辺壁[%d,%d]が壁でない", x, y)
		}
	}
}

func TestBigRoomDraw_drawBasicBigRoom_部屋の周りの通れないマスだけを壁にする(t *testing.T) {
	t.Parallel()

	planData := &MetaPlan{
		Level:     gc.Level{TileWidth: 5, TileHeight: 5},
		Tiles:     make([]rawschema.Tile, 25),
		Rooms:     []gc.Rect{{Min: plane.Coord[consts.Tile]{X: 1, Y: 1}, Max: plane.Coord[consts.Tile]{X: 3, Y: 3}}},
		RawMaster: CreateTestRawMaster(),
	}
	for i := range planData.Tiles {
		planData.Tiles[i] = planData.GetTile("void")
		if i%5 == 0 {
			planData.Tiles[i] = planData.GetTile("road")
		}
	}

	BigRoomDraw{Tiles: rawschema.LayoutTiles{Floor: "floor", Wall: "wall", Void: "void"}}.drawBasicBigRoom(planData)

	initials := map[string]string{"road": "r", "void": "v", "wall": "w", "floor": "f"}
	got := make([]string, 5)
	for i, tile := range planData.Tiles {
		got[i/5] += initials[string(tile.Id)]
	}
	assert.Equal(t, []string{
		"rwwwv",
		"rfffw",
		"rfffw",
		"rfffw",
		"rwwwv",
	}, got)
}
