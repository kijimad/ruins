package save

import (
	"fmt"
	"slices"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadWorld_地上に置いた置き物は読み込んで地上へ戻っても同じマスに残る(t *testing.T) {
	t.Parallel()
	sm, err := NewSerializationManager(WithSaveDir(t.TempDir()))
	require.NoError(t, err)
	definition := dungeon.NewOverworldDefinition("o", 0, 30, 30, 5, 5)

	world := testutil.InitTestWorld(t)
	require.NoError(t, overworld.NewDriver(mapplanner.PlannerTypeOverworldField, definition, &overworld.NewGameParams{RunSeed: 42}).Start(world))
	player, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	cubeRow, err := raw.GetVehicle(world.Resources.RawMaster, "cube")
	require.NoError(t, err)
	at, ok := query.FindBodySpace(world, gc.InvalidEntity, world.Components.GridElement.Get(player).Add(plane.Coord[consts.Tile]{X: query.BodySpawnOffset}), raw.VehicleBodyShape(cubeRow), query.BodySpawnReach)
	require.True(t, ok)
	vehicle, err := lifecycle.SpawnVehicle(world, "cube", at)
	require.NoError(t, err)
	var placedAt plane.Coord[consts.Tile]
	found := false
	for _, c := range query.BodyTiles(world, vehicle) {
		if !found && lifecycle.FacilityCellFree(world, vehicle, c) {
			placedAt, found = c, true
		}
	}
	require.True(t, found, "前提: 車体に空いたマスがある")
	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, vehicle, item, placedAt)
	require.NoError(t, err)
	before := fieldProps(world)
	require.Contains(t, before, fmt.Sprintf("%s@%v", query.GetEntityName(item, world), placedAt), "前提: 置いた設備が地上にある")
	require.NoError(t, sm.SaveWorld(world, "slot1"))

	fresh := testutil.InitTestWorld(t)
	require.NoError(t, sm.LoadWorld(fresh, "slot1"))
	require.NoError(t, overworld.NewDriver(mapplanner.PlannerTypeOverworldField, definition, nil).Start(fresh))
	vehicles := query.VehiclesOnStage(fresh)
	require.Len(t, vehicles, 1, "前提: 読み込んだ後も乗り物が置かれる")
	require.True(t, fresh.Components.Deployed.Has(vehicles[0]), "前提: 停めたまま戻る")

	assert.Equal(t, before, fieldProps(fresh), "地上へ戻っても作り直さず、置き物が増えも減りもしない")
	var deployable []bool
	for _, e := range query.GetEntitiesAt(fresh, placedAt.X, placedAt.Y) {
		if fresh.Components.Prop.Has(e) && !fresh.Components.VehicleFrame.Has(e) {
			deployable = append(deployable, fresh.Components.Deployable.Has(e))
		}
	}
	assert.Equal(t, []bool{true}, deployable, "置いた設備は設備のまま戻り、設備画面から外せる")
}

// fieldProps は現ステージの地上にある置き物を「名前@位置」で並べて返す
func fieldProps(world w.World) []string {
	var out []string
	q := query.ActiveFilter3[gc.Prop, gc.GridElement, gc.LocationOnField](world).Query()
	for q.Next() {
		_, g, _ := q.Get()
		out = append(out, fmt.Sprintf("%s@%v", query.GetEntityName(q.Entity(), world), g.Coord))
	}
	slices.Sort(out)
	return out
}
