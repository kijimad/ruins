package systems

import (
	"image"
	"math"
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVehicleViewUpdate_設備のマスに印を付け枠の絵を床にする(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 3, Y: 3}, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)
	item, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, vehicle, item, center)
	require.NoError(t, err)
	lifecycle.TurnVehicle(world, vehicle, plane.Coord[consts.Tile]{X: 1})

	var v vehicleView
	v.update(world)
	require.Len(t, v.tiles, 12, "車体の12マスすべてに表がある")

	at := func(x, y consts.Tile) bodyXform { return v.tiles[plane.Coord[consts.Tile]{X: x, Y: y}] }
	assert.Equal(t, []bool{true, false}, []bool{at(10, 10).facility, at(8, 9).facility}, "設備を置いたマスは設備、枠だけのマスは設備でない")
	assert.Equal(t, "field_item", at(8, 9).floor.SpriteKey, "床は置いた枠の絵")
}

func TestVehicleViewUpdate_車体のマスに落とした部品があっても床はフレームの絵で部品にしない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)
	at := plane.Coord[consts.Tile]{X: 8, Y: 12}
	dropped, err := lifecycle.SpawnFieldItem(world, "bicycle_wheel", at.X, at.Y, 1)
	require.NoError(t, err)
	world.Components.SpriteRender.Get(dropped).SpriteKey = "dropped"
	require.True(t, query.InVehicleBody(world, vehicle, at))

	var v vehicleView
	v.update(world)

	assert.Equal(t, []any{"field_item", 0}, []any{v.tiles[at].floor.SpriteKey, len(v.tiles[at].parts)})
}

func TestVehicleView_車体と一緒に回すのは設備とその上の印だけ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	center := plane.Coord[consts.Tile]{X: 10, Y: 10}
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)
	_, err = lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{}, "ash")
	require.NoError(t, err)
	chest, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, vehicle, chest, world.Components.GridElement.Get(vehicle).Add(plane.Coord[consts.Tile]{X: -2, Y: 3}))
	require.NoError(t, err)
	storageAt := plane.Coord[consts.Tile]{X: 8, Y: 13}
	parts := query.PartsAt(world, vehicle, storageAt)
	require.Len(t, parts, 1)
	storage := parts[0]
	looseAt := plane.Coord[consts.Tile]{X: 9, Y: 12}
	loose, err := lifecycle.SpawnFieldItem(world, "bread", looseAt.X, looseAt.Y, 1)
	require.NoError(t, err)

	var v vehicleView
	v.update(world)

	_, storageCarried := v.carried(world, storage, storageAt)
	_, looseCarried := v.carried(world, loose, looseAt)
	_, storageMarker := v.markerAt(storageAt)
	_, looseMarker := v.markerAt(looseAt)
	assert.Equal(t, []bool{true, false, true, false}, []bool{storageCarried, looseCarried, storageMarker, looseMarker})
}

func TestBodyXformGeoM_applyと同じ回し方で点を写す(t *testing.T) {
	t.Parallel()

	xf := bodyXform{cx: 10.5, cz: 10.5, sin: math.Sin(math.Pi / 3), cos: math.Cos(math.Pi / 3)}
	g := xf.geoM()
	for _, p := range [][2]float64{{10.5, 10.5}, {12, 10}, {9, 13.25}} {
		wx, wy := xf.apply(p[0], p[1])
		gx, gy := g.Apply(p[0], p[1])
		assert.InDeltaSlice(t, []float64{wx, wy}, []float64{gx, gy}, 1e-9)
	}
}

func TestBodyXformFloorGeoM_枠の絵をマスの中心の周りに前の向きへ回す(t *testing.T) {
	t.Parallel()

	xf := bodyXform{cx: 10.5, cz: 10.5, cos: 1, facing: facingAngle(plane.Coord[consts.Tile]{X: 1})}
	g := xf.floorGeoM(image.Rect(0, 0, 32, 32), plane.Coord[consts.Tile]{X: 9, Y: 10})
	got := make([]float64, 0, 4)
	for _, p := range [][2]float64{{0, 0}, {32, 0}} {
		x, y := g.Apply(p[0], p[1])
		got = append(got, x, y)
	}
	assert.InDeltaSlice(t, []float64{10, 10, 10, 11}, got, 1e-9, "東を向くと、絵の上の辺はマスの右の辺へ回る")
}
