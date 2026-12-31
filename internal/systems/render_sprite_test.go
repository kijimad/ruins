package systems

import (
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/tileview"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProjectorView_平行投影の原点と画面に掛かるタイルを広げた矩形で写す(t *testing.T) {
	t.Parallel()

	assert.Equal(t, spriteView{
		ox: -336, oy: -456, tile: 32,
		lo: plane.Coord[consts.Tile]{X: 8, Y: 12},
		hi: plane.Coord[consts.Tile]{X: 42, Y: 38},
	}, projectorView(tileview.NewProjector(plane.Coord[consts.Tile]{X: 25, Y: 25}, 960, 720)))
}

func TestCameraView(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		camera gc.Camera
		want   spriteView
	}{
		{
			name:   "ズーム率の分だけタイルを大きく写しカメラの位置を画面の中心に置く",
			camera: gc.Camera{Scale: 2, Pos: plane.Coord[consts.WorldPixel]{X: 320, Y: 320}},
			want:   spriteView{ox: -320, oy: -400, tile: 64, lo: plane.Coord[consts.Tile]{X: 3, Y: 4}, hi: plane.Coord[consts.Tile]{X: 17, Y: 15}},
		},
		{
			name:   "ズーム率が0なら等倍で写す",
			camera: gc.Camera{},
			want:   spriteView{ox: 320, oy: 240, tile: 32, lo: plane.Coord[consts.Tile]{X: -12, Y: -10}, hi: plane.Coord[consts.Tile]{X: 12, Y: 9}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, cameraView(tt.camera, 640, 480))
		})
	}
}

func TestSortDraws_段とDepthの順に並べ同じなら記憶のマスを先にし積んだ順を保つ(t *testing.T) {
	t.Parallel()

	draws := []spriteDraw{
		{layer: drawLayerStanding, depth: 2, alpha: 1},
		{layer: drawLayerGround, depth: 5, alpha: 2},
		{layer: drawLayerStanding, depth: 1, alpha: 3},
		{layer: drawLayerVehicle, depth: 0, alpha: 4},
		{layer: drawLayerStanding, depth: 1, alpha: 5},
		{layer: drawLayerStanding, depth: 1, alpha: 6, remembered: true},
	}
	sortDraws(draws)

	got := make([]float64, len(draws))
	for i, d := range draws {
		got[i] = d.alpha
	}
	assert.Equal(t, []float64{2, 4, 6, 3, 5, 1}, got)
}

func TestCollectObjects_床の模様と跡の段の物は地面の段に1マスで描く(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 25, Y: 25}
	view := spriteView{tile: 32, lo: plane.Coord[consts.Tile]{}, hi: plane.Coord[consts.Tile]{X: 100, Y: 100}}
	visible := func(*gc.GridElement) ([3]float64, bool, bool) { return [3]float64{1, 1, 1}, true, true }

	world := testutil.InitTestWorld(t)
	world.Resources.SetSpriteSheets(map[string]gc.SpriteSheet{
		"field": {
			Texture: gc.Texture{Image: ebiten.NewImage(32, 32)},
			Sprites: map[string]gc.Sprite{"soil_crack": {Width: 32, Height: 32}, "oil_stain": {Width: 32, Height: 32}},
		},
	})
	_, err := lifecycle.SpawnDecor(world, "soil_crack", center.X, center.Y)
	require.NoError(t, err)
	_, err = lifecycle.SpawnRemains(world, "oil_stain", plane.Coord[consts.Tile]{X: center.X + 1, Y: center.Y})
	require.NoError(t, err)

	draws := (&RenderSpriteSystem{}).collectObjects(world, nil, view, visible, nil, nil)

	got := make([][]any, 0, len(draws))
	for _, d := range draws {
		got = append(got, []any{d.geo, d.layer, d.depth, d.remembered})
	}
	assert.ElementsMatch(t, [][]any{
		{fitRect(32, 32, 25, 25, 1, 1), drawLayerGround, rawschema.SpriteDepthDecal.Rank(), false},
		{fitRect(32, 32, 26, 25, 1, 1), drawLayerGround, rawschema.SpriteDepthRemains.Rank(), false},
	}, got)
}

func TestCollectObjects_記憶のマスでは跡と動く物を描かず床の模様をセピアで描く(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 25, Y: 25}
	view := spriteView{tile: 32, lo: plane.Coord[consts.Tile]{}, hi: plane.Coord[consts.Tile]{X: 100, Y: 100}}
	remembered := func(*gc.GridElement) ([3]float64, bool, bool) { return [3]float64{1, 1, 1}, true, false }

	world := testutil.InitTestWorld(t)
	world.Resources.SetSpriteSheets(map[string]gc.SpriteSheet{
		"field": {
			Texture: gc.Texture{Image: ebiten.NewImage(32, 32)},
			Sprites: map[string]gc.Sprite{"soil_crack": {Width: 32, Height: 32}, "oil_stain": {Width: 32, Height: 32}, "donut": {Width: 32, Height: 32}},
		},
	})
	_, err := lifecycle.SpawnDecor(world, "soil_crack", center.X, center.Y)
	require.NoError(t, err)
	_, err = lifecycle.SpawnRemains(world, "oil_stain", plane.Coord[consts.Tile]{X: center.X + 1, Y: center.Y})
	require.NoError(t, err)
	_, err = lifecycle.SpawnFieldItem(world, "donut", center.X+2, center.Y, 1)
	require.NoError(t, err)

	draws := (&RenderSpriteSystem{}).collectObjects(world, nil, view, remembered, nil, nil)

	require.Len(t, draws, 1, "記憶しているマスには床の模様だけを描く")
	assert.Equal(t, []any{rawschema.SpriteDepthDecal.Rank(), true}, []any{draws[0].depth, draws[0].remembered})
}

func TestCollectObjects_開いた扉は見えていても記憶のマスでも壁の脇の細い板に描く(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 25, Y: 25}
	view := spriteView{tile: 32, lo: plane.Coord[consts.Tile]{}, hi: plane.Coord[consts.Tile]{X: 100, Y: 100}}

	for _, tc := range []struct {
		name    string
		visible bool
		want    ebiten.GeoM
	}{
		{"見えている", true, openInsetGeoM(32, 32, center, connections{})},
		{"記憶のマス", false, openInsetGeoM(32, 32, center, connections{})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			world.Resources.SetSpriteSheets(map[string]gc.SpriteSheet{
				"field": {Texture: gc.Texture{Image: ebiten.NewImage(32, 32)}, Sprites: map[string]gc.Sprite{"door_vertical_closed": {Width: 32, Height: 32}}},
			})
			door, err := lifecycle.SpawnDoor(world, "door", center, gc.DoorOrientationHorizontal)
			require.NoError(t, err)
			require.NoError(t, lifecycle.OpenDoor(world, door))
			visTint := func(*gc.GridElement) ([3]float64, bool, bool) { return [3]float64{1, 1, 1}, true, tc.visible }

			draws := (&RenderSpriteSystem{}).collectObjects(world, nil, view, visTint, nil, nil)

			require.Len(t, draws, 1)
			assert.Equal(t, tc.want, draws[0].geo)
		})
	}
}

func TestCollectObjects_柵は描けるマスの隣とだけつなぐ(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 25, Y: 25}
	east, south := center.Add(consts.East.Delta()), center.Add(consts.South.Delta())
	view := spriteView{tile: 32, lo: plane.Coord[consts.Tile]{}, hi: plane.Coord[consts.Tile]{X: 100, Y: 100}}
	linked := map[plane.Coord[consts.Tile]]bool{center: true, east: true, south: true}

	tests := []struct {
		name  string
		known func(plane.Coord[consts.Tile]) bool
		want  []linkedSpan
	}{
		{"角は東と南へ半分ずつ伸ばす", func(plane.Coord[consts.Tile]) bool { return true },
			[]linkedSpan{{from: 0.5, to: 1}, {northSouth: true, from: 0.5, to: 1}}},
		{"見ていない南の柵とはつながず、東西に渡す", func(c plane.Coord[consts.Tile]) bool { return c != south },
			[]linkedSpan{{from: 0, to: 1}}},
		{"描けないマスの柵は板を積まない", func(c plane.Coord[consts.Tile]) bool { return c != center }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			world.Resources.SetSpriteSheets(map[string]gc.SpriteSheet{
				"field": {Texture: gc.Texture{Image: ebiten.NewImage(32, 32)}, Sprites: map[string]gc.Sprite{"fence": {Width: 32, Height: 32}}},
			})
			fence, err := lifecycle.SpawnProp(world, "fence", center.X, center.Y)
			require.NoError(t, err)
			_, src, ok := spriteRect(world, world.Components.SpriteRender.Get(fence))
			require.True(t, ok)
			visTint := func(g *gc.GridElement) ([3]float64, bool, bool) { return [3]float64{1, 1, 1}, tt.known(g.Coord), true }

			draws := (&RenderSpriteSystem{}).collectObjects(world, nil, view, visTint, nil, linked)

			var want, got []ebiten.GeoM
			for _, s := range tt.want {
				_, g := linkedSpanSprite(src, center, s)
				want = append(want, g)
			}
			for _, d := range draws {
				got = append(got, d.geo)
			}
			assert.Equal(t, want, got)
		})
	}
}

func TestCollectObjects_床に落とした部品のアイテムは描き付けた部品は描かない(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 25, Y: 25}
	view := spriteView{tile: 32, lo: plane.Coord[consts.Tile]{}, hi: plane.Coord[consts.Tile]{X: 100, Y: 100}}
	visible := func(*gc.GridElement) ([3]float64, bool, bool) { return [3]float64{1, 1, 1}, true, true }
	world := testutil.InitTestWorld(t)
	world.Resources.SetSpriteSheets(map[string]gc.SpriteSheet{
		"field": {Texture: gc.Texture{Image: ebiten.NewImage(32, 32)}, Sprites: map[string]gc.Sprite{"bicycle_wheel": {Width: 32, Height: 32}}},
	})
	_, err := lifecycle.SpawnVehicle(world, "bicycle", center)
	require.NoError(t, err)
	_, err = lifecycle.SpawnFieldItem(world, "bicycle_wheel", center.X+3, center.Y, 1)
	require.NoError(t, err)

	sys := &RenderSpriteSystem{}
	sys.vehicle.update(world)
	draws := sys.collectObjects(world, nil, view, visible, nil, nil)

	require.Len(t, draws, 1, "自転車に付いた2つの車輪は甲板で描き、落とした1つだけ積む")
	assert.Equal(t, []any{fitRect(32, 32, 28, 25, 1, 1), drawLayerStanding}, []any{draws[0].geo, draws[0].layer})
}

func TestCollectVehicleDecks(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 25, Y: 25}
	view := spriteView{tile: 32, lo: plane.Coord[consts.Tile]{}, hi: plane.Coord[consts.Tile]{X: 100, Y: 100}}
	visible := func(*gc.GridElement) ([3]float64, bool, bool) { return [3]float64{1, 1, 1}, true, true }

	t.Run("車体のマスごとに枠の絵を甲板の段で敷く", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		world.Resources.SetSpriteSheets(map[string]gc.SpriteSheet{
			"field": {Texture: gc.Texture{Image: ebiten.NewImage(32, 32)}, Sprites: map[string]gc.Sprite{"field_item": {Width: 32, Height: 32}}},
		})
		_, err := lifecycle.SpawnVehicle(world, "test_van", center)
		require.NoError(t, err)

		sys := &RenderSpriteSystem{}
		sys.vehicle.update(world)
		draws := sys.collectVehicleDecks(world, nil, view, visible)

		require.Len(t, draws, 13, "幅3×長さ4のフレームと、エンジン1つ")
		for _, d := range draws {
			assert.Equal(t, []any{drawLayerVehicle, rawschema.SpriteDepthRug.Rank()}, []any{d.layer, d.depth})
		}
	})

	t.Run("マスごとにフレームを敷き、その上に部品を付く場所の下から重ね、欠けたマスはフレームだけになる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		keys := []string{"bicycle_frame", "bicycle_wheel", "bicycle_saddle", "bicycle_pedals"}
		sprites := map[string]gc.Sprite{}
		for i, k := range keys {
			sprites[k] = gc.Sprite{X: i * 32, Width: 32, Height: 32}
		}
		world.Resources.SetSpriteSheets(map[string]gc.SpriteSheet{"field": {Texture: gc.Texture{Image: ebiten.NewImage(32*len(keys), 32)}, Sprites: sprites}})
		bike, err := lifecycle.SpawnVehicle(world, "bicycle", center)
		require.NoError(t, err)
		lifecycle.Destroy(world, query.PartsAt(world, bike, center))

		sys := &RenderSpriteSystem{}
		sys.vehicle.update(world)
		draws := sys.collectVehicleDecks(world, nil, view, visible)

		got := make([]string, 0, len(draws))
		for _, d := range draws {
			got = append(got, keys[d.src.Min.X/32])
		}
		assert.Equal(t, []string{"bicycle_frame", "bicycle_frame", "bicycle_wheel", "bicycle_pedals", "bicycle_saddle"}, got,
			"前のマスは車輪を外したのでフレームだけ、後ろのマスはフレームの上に車輪、ペダル、座席")
	})

	t.Run("描く矩形の外の車体は積まない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		world.Resources.SetSpriteSheets(map[string]gc.SpriteSheet{
			"field": {Texture: gc.Texture{Image: ebiten.NewImage(32, 32)}, Sprites: map[string]gc.Sprite{"cube_frame": {Width: 32, Height: 32}}},
		})
		_, err := lifecycle.SpawnVehicle(world, "test_van", plane.Coord[consts.Tile]{X: center.X + 500, Y: center.Y + 500})
		require.NoError(t, err)

		sys := &RenderSpriteSystem{}
		sys.vehicle.update(world)
		assert.Empty(t, sys.collectVehicleDecks(world, nil, view, visible))
	})
}

func TestSepiaColorM_色を抜いた明るさを記憶のセピアで染める(t *testing.T) {
	t.Parallel()

	r, g, b, a := sepiaColorM.Apply(color.RGBA{R: 255, G: 0, B: 0, A: 255}).RGBA()
	luma := lumaWeights[0]
	want := []float64{rememberedColor[0] * luma, rememberedColor[1] * luma, rememberedColor[2] * luma, 1}
	assert.InDeltaSlice(t, want, []float64{float64(r) / 0xffff, float64(g) / 0xffff, float64(b) / 0xffff, float64(a) / 0xffff}, 1.0/255)
}

func TestIsWall(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name       string
		passage    *gc.Passage
		visibility *gc.Visibility
		want       bool
	}{
		{"見通せず通れない", &gc.Passage{}, &gc.Visibility{}, true},
		{"通れる", &gc.Passage{Passable: true}, &gc.Visibility{}, false},
		{"見通せる", &gc.Passage{}, &gc.Visibility{SeeThrough: true}, false},
		{"見通しを持たない", &gc.Passage{}, nil, false},
		{"通り方を持たない", nil, &gc.Visibility{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			e := world.ECS.NewEntity()
			if tc.passage != nil {
				world.Components.Passage.Add(e, tc.passage)
			}
			if tc.visibility != nil {
				world.Components.Visibility.Add(e, tc.visibility)
			}
			assert.Equal(t, tc.want, isWall(world, e))
		})
	}
}

func TestCollectShadows_車体に付いた部品は甲板なので影を落とさない(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 25, Y: 25}
	view := spriteView{tile: 32, lo: plane.Coord[consts.Tile]{}, hi: plane.Coord[consts.Tile]{X: 100, Y: 100}}
	visible := func(*gc.GridElement) ([3]float64, bool, bool) { return [3]float64{1, 1, 1}, true, true }
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 3, Y: 3}, "ash")
	require.NoError(t, err)
	vehicle, err := lifecycle.SpawnVehicle(world, "test_van", center)
	require.NoError(t, err)
	lamp, err := lifecycle.SpawnBackpackItem(world, "deployable_storage", 1)
	require.NoError(t, err)
	_, err = lifecycle.PlaceFacility(world, vehicle, lamp, center)
	require.NoError(t, err)

	sys := &RenderSpriteSystem{}
	sys.vehicle.update(world)
	tiles, _ := tilesInView(world, view)
	draws := sys.collectShadows(world, nil, view, visible, tiles)

	assert.Equal(t, []spriteDraw{
		{atlas: whitePixel(), src: whitePixelRect, geo: fitRect(1, 1, 3.125, 3.5, 0.75, 0.5), alpha: moverShadowAlpha, layer: drawLayerShadow},
	}, draws, "プレイヤーだけが影を落とし、車体に付けた収納は甲板に描くので影を落とさない")
}

func TestCollectShadows_壁の影は見えている南の床にだけ落とし甲板には落とさない(t *testing.T) {
	t.Parallel()
	view := spriteView{tile: 32, lo: plane.Coord[consts.Tile]{}, hi: plane.Coord[consts.Tile]{X: 20, Y: 20}}
	// 8,6 の床だけが見えていない。11,6 は車体の甲板
	visible := func(g *gc.GridElement) ([3]float64, bool, bool) {
		v := g.Coord != plane.Coord[consts.Tile]{X: 8, Y: 6}
		return [3]float64{1, 1, 1}, v, v
	}
	world := testutil.InitTestWorld(t)
	for _, x := range []consts.Tile{5, 8, 11} {
		_, err := lifecycle.SpawnTile(world, consts.TileNameWall, x, 5, nil)
		require.NoError(t, err)
		_, err = lifecycle.SpawnTile(world, consts.TileNameFloor, x, 6, nil)
		require.NoError(t, err)
	}

	sys := &RenderSpriteSystem{}
	sys.vehicle.tiles = map[plane.Coord[consts.Tile]]bodyXform{{X: 11, Y: 6}: {}}
	tiles, _ := tilesInView(world, view)
	draws := sys.collectShadows(world, nil, view, visible, tiles)

	assert.Equal(t, []spriteDraw{
		{atlas: whitePixel(), src: whitePixelRect, geo: fitRect(1, 1, 5, 6, 1, 0.5), alpha: wallShadowAlpha, layer: drawLayerShadow},
	}, draws)
}

func TestBatch_画像か記憶の印が変わるか頂点の上限の手前で区切る(t *testing.T) {
	t.Parallel()
	a, b := ebiten.NewImage(1, 1), ebiten.NewImage(1, 1)
	quad := func(atlas *ebiten.Image, remembered bool) spriteDraw {
		return spriteDraw{atlas: atlas, src: whitePixelRect, geo: fitRect(1, 1, 0, 0, 1, 1), alpha: 1, remembered: remembered}
	}
	names := map[*ebiten.Image]string{a: "a", b: "b"}
	type batch struct {
		atlas      string
		remembered bool
		quads      int
	}
	full := make([]spriteDraw, maxVertsPerBatch/4+1)
	for i := range full {
		full[i] = quad(a, false)
	}
	for _, tc := range []struct {
		name  string
		draws []spriteDraw
		want  []batch
	}{
		{"画像が変わる", []spriteDraw{quad(a, false), quad(a, false), quad(b, false), quad(a, false)}, []batch{{"a", false, 2}, {"b", false, 1}, {"a", false, 1}}},
		{"記憶の印が変わる", []spriteDraw{quad(a, true), quad(a, false), quad(a, false)}, []batch{{"a", true, 1}, {"a", false, 2}}},
		{"頂点の上限", full, []batch{{"a", false, maxVertsPerBatch / 4}, {"a", false, 1}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var got []batch
			sys := &RenderSpriteSystem{}
			sys.batch(spriteView{tile: 32}, tc.draws, func(atlas *ebiten.Image, remembered bool, _ []ebiten.Vertex, inds []uint16) {
				got = append(got, batch{names[atlas], remembered, len(inds) / 6})
			})
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestTilesInView_描く矩形の中のタイルと背の高いタイルを集める(t *testing.T) {
	t.Parallel()
	view := spriteView{tile: 32, lo: plane.Coord[consts.Tile]{}, hi: plane.Coord[consts.Tile]{X: 10, Y: 10}}
	world := testutil.InitTestWorld(t)
	wall, err := lifecycle.SpawnTile(world, consts.TileNameWall, 1, 1, nil)
	require.NoError(t, err)
	floor, err := lifecycle.SpawnTile(world, consts.TileNameFloor, 2, 1, nil)
	require.NoError(t, err)
	_, err = lifecycle.SpawnTile(world, consts.TileNameWall, 11, 1, nil)
	require.NoError(t, err)

	tiles, walls := tilesInView(world, view)

	assert.Equal(t, map[plane.Coord[consts.Tile]]ecs.Entity{{X: 1, Y: 1}: wall, {X: 2, Y: 1}: floor}, tiles)
	assert.Equal(t, map[plane.Coord[consts.Tile]]bool{{X: 1, Y: 1}: true}, walls)
}
