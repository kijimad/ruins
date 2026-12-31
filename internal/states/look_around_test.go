package states

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLookAroundState_OnStart(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	playerEntity, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 7}, "ash")
	require.NoError(t, err)

	state := &LookAroundState{}
	err = state.OnStart(world)
	require.NoError(t, err)

	playerGrid := world.Components.GridElement.Get(playerEntity)
	assert.Equal(t, playerGrid.X, state.cursor.X, "カーソルX座標がプレイヤー位置と一致するべき")
	assert.Equal(t, playerGrid.Y, state.cursor.Y, "カーソルY座標がプレイヤー位置と一致するべき")
}

func TestLookAroundState_CursorMovement(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		startX     int
		startY     int
		mapWidth   int
		mapHeight  int
		move       gc.Direction
		expectedX  int
		expectedY  int
		shouldMove bool
	}{
		{
			name:       "中央から右へ移動",
			startX:     5,
			startY:     5,
			mapWidth:   20,
			mapHeight:  20,
			move:       gc.DirectionRight,
			expectedX:  6,
			expectedY:  5,
			shouldMove: true,
		},
		{
			name:       "中央から左へ移動",
			startX:     5,
			startY:     5,
			mapWidth:   20,
			mapHeight:  20,
			move:       gc.DirectionLeft,
			expectedX:  4,
			expectedY:  5,
			shouldMove: true,
		},
		{
			name:       "中央から上へ移動",
			startX:     5,
			startY:     5,
			mapWidth:   20,
			mapHeight:  20,
			move:       gc.DirectionUp,
			expectedX:  5,
			expectedY:  4,
			shouldMove: true,
		},
		{
			name:       "中央から下へ移動",
			startX:     5,
			startY:     5,
			mapWidth:   20,
			mapHeight:  20,
			move:       gc.DirectionDown,
			expectedX:  5,
			expectedY:  6,
			shouldMove: true,
		},
		{
			name:       "左端で左へ移動できない",
			startX:     0,
			startY:     5,
			mapWidth:   20,
			mapHeight:  20,
			move:       gc.DirectionLeft,
			expectedX:  0,
			expectedY:  5,
			shouldMove: false,
		},
		{
			name:       "上端で上へ移動できない",
			startX:     5,
			startY:     0,
			mapWidth:   20,
			mapHeight:  20,
			move:       gc.DirectionUp,
			expectedX:  5,
			expectedY:  0,
			shouldMove: false,
		},
		{
			name:       "右端で右へ移動できない",
			startX:     19,
			startY:     5,
			mapWidth:   20,
			mapHeight:  20,
			move:       gc.DirectionRight,
			expectedX:  19,
			expectedY:  5,
			shouldMove: false,
		},
		{
			name:       "下端で下へ移動できない",
			startX:     5,
			startY:     19,
			mapWidth:   20,
			mapHeight:  20,
			move:       gc.DirectionDown,
			expectedX:  5,
			expectedY:  19,
			shouldMove: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			world := testutil.InitTestWorld(t)
			query.GetCurrentStageField(world).Level.TileWidth = consts.Tile(tt.mapWidth)
			query.GetCurrentStageField(world).Level.TileHeight = consts.Tile(tt.mapHeight)

			state := &LookAroundState{
				cursor: plane.Coord[consts.Tile]{X: consts.Tile(tt.startX), Y: consts.Tile(tt.startY)},
			}

			state.moveCursor(world, tt.move)

			assert.Equal(t, consts.Tile(tt.expectedX), state.cursor.X, "カーソルX座標が期待値と異なる")
			assert.Equal(t, consts.Tile(tt.expectedY), state.cursor.Y, "カーソルY座標が期待値と異なる")
		})
	}
}

func TestHardnessLine(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		prop     string
		wantLine string
		wantOK   bool
	}{
		{"硬い自販機は硬さを出す", "vending_machine", "Hardness: 15", true},
		{"硬さの無い木箱は出さない", "wooden_crate", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			query.GetUserSettings(world).Language = "en"
			prop, err := lifecycle.SpawnProp(world, rawschema.PropId(tt.prop), 5, 5)
			require.NoError(t, err)

			line, ok := hardnessLine(world, prop)

			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.wantLine, line)
		})
	}
}

func TestToolRequiredLine(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		prop     string
		wantLine string
		wantOK   bool
	}{
		{"道具が要る木は要る道具の分類を出す", "tree_a", "Breaks only with a tool: Chopping", true},
		{"硬いだけの自販機は出さない", "vending_machine", "", false},
		{"道具の要らない木箱は出さない", "wooden_crate", "", false},
		{"分解定義の無い絨毯は出さない", "carpet", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			query.GetUserSettings(world).Language = "en"
			prop, err := lifecycle.SpawnProp(world, rawschema.PropId(tt.prop), 5, 5)
			require.NoError(t, err)

			line, ok := toolRequiredLine(world, prop)

			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.wantLine, line)
		})
	}
}

func TestPartLines(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.GetUserSettings(world).Language = "en"
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 4, Y: 5}, "ash")
	require.NoError(t, err)
	_, err = lifecycle.SpawnBackpackItem(world, "scrap_iron", 1)
	require.NoError(t, err)
	bike, err := lifecycle.SpawnVehicle(world, "bicycle", plane.Coord[consts.Tile]{X: 5, Y: 5})
	require.NoError(t, err)
	rear := query.BodyFrames(world, bike)[1]
	world.Components.Charge.Get(rear).Current = 12
	crate, err := lifecycle.SpawnProp(world, "wooden_crate", 3, 3)
	require.NoError(t, err)

	assert.Equal(t, []string{
		"Durability: 12/40",
		"Replace:",
		"  " + consts.IconClose + " Spare Bicycle Rear",
		"  " + consts.IconClose + " Prying 0/1",
		"Weld:",
		"  " + consts.IconCheck + " Scrap Iron 1/1",
		"  " + consts.IconClose + " Welding 0/1",
		"  " + consts.IconClose + " Mechanic 0/1",
	}, partLines(world, rear), "耐久と、取り替えと溶接に要る物ごとに満たしたかの印を出す")
	assert.Nil(t, partLines(world, crate), "部品でない物は出さない")
}
