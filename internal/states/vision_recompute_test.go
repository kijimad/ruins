package states_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/save"
	gs "github.com/kijimaD/ruins/internal/states"
	"github.com/kijimaD/ruins/internal/systems"
	"github.com/kijimaD/ruins/internal/vrt"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 視界は入力が変わったフレームのうちに計算し直す。計算し直したかは、見えるマスを空にしておき、
// 埋め直されたかで確かめる

func TestVisionSystem_入力が変わらなければ計算し直さない(t *testing.T) {
	t.Parallel()
	world := vrt.InitReplayWorld(t)
	_, err := es.Init(&gs.DungeonState{NewFloor: &dungeon.Floor{Name: dungeon.DebugID, Depth: 1, Planner: mapplanner.LayoutPlannerType("small_room")}}, world)
	require.NoError(t, err)
	sys := systems.NewVisionSystem()
	require.NoError(t, sys.Update(world))
	vs := query.GetVisionState(world)
	vs.VisibleTiles = map[gc.GridElement]bool{}

	require.NoError(t, sys.Update(world))

	assert.Empty(t, vs.VisibleTiles)
}

func TestVisionSystem_点いた灯りを拾うと同じフレームで計算し直す(t *testing.T) {
	t.Parallel()
	world := vrt.InitReplayWorld(t)
	_, err := es.Init(&gs.DungeonState{NewFloor: &dungeon.Floor{Name: dungeon.DebugID, Depth: 1, Planner: mapplanner.LayoutPlannerType("small_room")}}, world)
	require.NoError(t, err)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	pos := world.Components.GridElement.Get(player).Coord
	torch, err := lifecycle.SpawnFieldItem(world, "torch", pos.X+1, pos.Y, 1)
	require.NoError(t, err)
	world.Components.Switch.Get(torch).On = true
	sys := systems.NewVisionSystem()
	require.NoError(t, sys.Update(world))
	vs := query.GetVisionState(world)
	vs.VisibleTiles = map[gc.GridElement]bool{}

	require.NoError(t, lifecycle.MoveToBackpack(world, torch, player))
	require.NoError(t, sys.Update(world))

	assert.NotEmpty(t, vs.VisibleTiles)
}

func TestVisionSystem_扉を開けると同じフレームで計算し直す(t *testing.T) {
	t.Parallel()
	world := vrt.InitReplayWorld(t)
	_, err := es.Init(&gs.DungeonState{NewFloor: &dungeon.Floor{Name: dungeon.DebugID, Depth: 1, Planner: mapplanner.LayoutPlannerType("small_room")}}, world)
	require.NoError(t, err)
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	pos := world.Components.GridElement.Get(player).Coord
	door, err := lifecycle.SpawnDoor(world, "door", plane.Coord[consts.Tile]{X: pos.X + 2, Y: pos.Y}, gc.DoorOrientationHorizontal)
	require.NoError(t, err)
	sys := systems.NewVisionSystem()
	require.NoError(t, sys.Update(world))
	vs := query.GetVisionState(world)
	vs.VisibleTiles = map[gc.GridElement]bool{}

	require.NoError(t, lifecycle.OpenDoor(world, door))
	require.NoError(t, sys.Update(world))

	assert.NotEmpty(t, vs.VisibleTiles)
}

func TestVisionSystem_ロードした直後に計算する(t *testing.T) {
	t.Parallel()
	world := vrt.InitReplayWorld(t)
	_, err := es.Init(&gs.DungeonState{NewFloor: &dungeon.Floor{Name: dungeon.DebugID, Depth: 1, Planner: mapplanner.LayoutPlannerType("small_room")}}, world)
	require.NoError(t, err)
	require.NoError(t, systems.NewVisionSystem().Update(world))
	manager, err := save.NewSerializationManager(save.WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	require.NoError(t, manager.SaveWorld(world, "s"))

	loaded := vrt.InitReplayWorld(t)
	require.NoError(t, manager.LoadWorld(loaded, "s"))
	require.Empty(t, query.GetVisionState(loaded).VisibleTiles, "前提として視界は保存しない")
	require.NoError(t, systems.NewVisionSystem().Update(loaded))

	assert.NotEmpty(t, query.GetVisionState(loaded).VisibleTiles)
}
