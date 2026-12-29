package mapplanner

import (
	"fmt"
	"math/rand/v2"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLineCorridorPlanner_NarrowAtRoomBoundary(t *testing.T) {
	t.Parallel()

	t.Run("廊下が部屋境界で1タイル幅に狭まる", func(t *testing.T) {
		t.Parallel()

		const width, height = 20, 20
		tiles := make([]rawschema.Tile, width*height)
		for i := range tiles {
			tiles[i] = rawschema.Tile{Id: "wall", Name: "wall"}
		}

		// 2つの部屋を縦に配置する。廊下が上下に接続される
		room1 := gc.Rect{Min: plane.Coord[consts.Tile]{X: 8, Y: 2}, Max: plane.Coord[consts.Tile]{X: 12, Y: 5}}
		room2 := gc.Rect{Min: plane.Coord[consts.Tile]{X: 8, Y: 14}, Max: plane.Coord[consts.Tile]{X: 12, Y: 17}}
		rooms := []gc.Rect{room1, room2}

		// 部屋の内部を床にする
		for _, room := range rooms {
			for x := int(room.Min.X); x <= int(room.Max.X); x++ {
				for y := int(room.Min.Y); y <= int(room.Max.Y); y++ {
					tiles[y*width+x] = rawschema.Tile{Id: "floor", Name: "floor", Passable: &rawschema.Passable{}}
				}
			}
		}

		mp := &MetaPlan{
			Level: gc.Level{
				TileWidth:  consts.Tile(width),
				TileHeight: consts.Tile(height),
			},
			Tiles:     tiles,
			Rooms:     rooms,
			RNG:       rand.New(rand.NewPCG(42, 43)),
			RawMaster: CreateTestRawMaster(),
		}

		planner := LineCorridorPlanner{FloorTile: consts.TileNameFloor, WallTile: "wall", Width: 3}
		planner.BuildCorridors(mp)

		centerX, _ := room1.Center()

		// 部屋の境界付近(y=6: room1の下辺y=5の直下)で1タイル幅を確認
		boundaryY := int(room1.Max.Y) + 1
		floorCount := 0
		for x := int(centerX) - 1; x <= int(centerX)+1; x++ {
			if x >= 0 && x < width {
				idx := boundaryY*width + x
				if mp.Tiles[idx].Passable != nil {
					floorCount++
				}
			}
		}
		assert.Equal(t, 1, floorCount,
			"部屋境界付近で廊下は1タイル幅であるべき（実際: %d）", floorCount)

		// 部屋から離れた中間地点では3タイル幅であることを確認
		_, centerY1 := room1.Center()
		_, centerY2 := room2.Center()
		midY := (int(centerY1) + int(centerY2)) / 2
		midFloorCount := 0
		for x := int(centerX) - 1; x <= int(centerX)+1; x++ {
			if x >= 0 && x < width {
				idx := midY*width + x
				if mp.Tiles[idx].Passable != nil {
					midFloorCount++
				}
			}
		}
		assert.Equal(t, 3, midFloorCount,
			"部屋から離れた中間地点では廊下は3タイル幅であるべき（実際: %d）", midFloorCount)
	})
}

func TestLineCorridorPlanner_Width(t *testing.T) {
	t.Parallel()

	for _, width := range []int{1, 2, 3, 4} {
		t.Run(fmt.Sprintf("幅%dの廊下は途中で%dマスになる", width, width), func(t *testing.T) {
			t.Parallel()

			const mapW, mapH = 40, 30
			tiles := make([]rawschema.Tile, mapW*mapH)
			for i := range tiles {
				tiles[i] = rawschema.Tile{Id: "wall", Name: "wall"}
			}
			// 2つの部屋を横に並べ、中心の高さを揃えて廊下をまっすぐにする
			rooms := []gc.Rect{
				{Min: plane.Coord[consts.Tile]{X: 2, Y: 10}, Max: plane.Coord[consts.Tile]{X: 5, Y: 14}},
				{Min: plane.Coord[consts.Tile]{X: 30, Y: 10}, Max: plane.Coord[consts.Tile]{X: 34, Y: 14}},
			}
			mp := &MetaPlan{
				Level:     gc.Level{TileWidth: mapW, TileHeight: mapH},
				Tiles:     tiles,
				Rooms:     rooms,
				RNG:       rand.New(rand.NewPCG(1, 2)),
				RawMaster: CreateTestRawMaster(),
			}

			LineCorridorPlanner{FloorTile: consts.TileNameFloor, WallTile: "wall", Width: width}.BuildCorridors(mp)

			const midX = 18
			floorCount := 0
			for y := range mapH {
				if mp.Tiles[y*mapW+midX].Id != "wall" {
					floorCount++
				}
			}
			assert.Equal(t, width, floorCount)
		})
	}
}

func TestLineCorridorPlanner_EdgeRoomsDoNotWrap(t *testing.T) {
	t.Parallel()

	const width, height = 20, 20
	tiles := make([]rawschema.Tile, width*height)
	for i := range tiles {
		tiles[i] = rawschema.Tile{Id: "wall", Name: "wall"}
	}
	// 中心が左端の列に来る部屋を縦に2つ置く。幅3の廊下の X=-1 の側は地図の外になる
	rooms := []gc.Rect{
		{Min: plane.Coord[consts.Tile]{X: 0, Y: 2}, Max: plane.Coord[consts.Tile]{X: 0, Y: 5}},
		{Min: plane.Coord[consts.Tile]{X: 0, Y: 12}, Max: plane.Coord[consts.Tile]{X: 0, Y: 15}},
	}
	mp := &MetaPlan{
		Level:     gc.Level{TileWidth: width, TileHeight: height},
		Tiles:     tiles,
		Rooms:     rooms,
		RNG:       rand.New(rand.NewPCG(42, 43)),
		RawMaster: CreateTestRawMaster(),
	}

	LineCorridorPlanner{FloorTile: consts.TileNameFloor, WallTile: "wall", Width: 3}.BuildCorridors(mp)

	floorColumns := map[consts.Tile]bool{}
	for i, tile := range mp.Tiles {
		if tile.Passable != nil {
			floorColumns[mp.Level.IndexToCoord(gc.TileIdx(i)).X] = true
		}
	}
	assert.Equal(t, map[consts.Tile]bool{0: true, 1: true}, floorColumns, "廊下は左端の2列だけを掘り、右端の列へ回り込まない")

	var corridorColumns []consts.Tile
	for _, corridor := range mp.Corridors {
		for _, idx := range corridor {
			corridorColumns = append(corridorColumns, mp.Level.IndexToCoord(idx).X)
		}
	}
	require.NotEmpty(t, corridorColumns)
	assert.Subset(t, []consts.Tile{0, 1}, corridorColumns, "Corridors には地図の中のマスだけが入る")
}

func TestIsAdjacentToRoom(t *testing.T) {
	t.Parallel()

	rooms := []gc.Rect{{Min: plane.Coord[consts.Tile]{X: 3, Y: 3}, Max: plane.Coord[consts.Tile]{X: 6, Y: 6}}}

	tests := []struct {
		name     string
		x, y     int
		expected bool
	}{
		{"部屋内", 4, 4, true},
		{"部屋の上辺に隣接", 4, 2, true},
		{"部屋の左辺に隣接", 2, 4, true},
		{"部屋の角に斜めで隣接", 2, 2, true},
		{"部屋から2タイル離れている", 1, 4, false},
		{"部屋から2タイル斜めに離れている", 1, 1, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.expected, isAdjacentToRoom(rooms, tt.x, tt.y))
		})
	}
}
