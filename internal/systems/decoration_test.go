package systems

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestItemMarkerTiles はマーカーを出すマスの判定を、視界・投影・描画から切り離して固定する。
func TestItemMarkerTiles(t *testing.T) {
	t.Parallel()

	all := func(plane.Coord[consts.Tile]) bool { return true }

	t.Run("異なる品種が重なったマスには出す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		c := plane.Coord[consts.Tile]{X: 3, Y: 3}
		_, err := lifecycle.SpawnFieldItem(world, "healing_potion", c.X, c.Y, 1)
		require.NoError(t, err)
		_, err = lifecycle.SpawnFieldItem(world, "bread", c.X, c.Y, 1)
		require.NoError(t, err)

		markers := itemMarkerTiles(world, all)
		require.True(t, markers[c])
	})

	t.Run("同種スタックのマスには出さない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		c := plane.Coord[consts.Tile]{X: 3, Y: 3}
		_, err := lifecycle.SpawnFieldItem(world, "healing_potion", c.X, c.Y, 3)
		require.NoError(t, err)

		markers := itemMarkerTiles(world, all)
		require.False(t, markers[c])
	})

	t.Run("単品のマスには出さない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		c := plane.Coord[consts.Tile]{X: 3, Y: 3}
		_, err := lifecycle.SpawnFieldItem(world, "healing_potion", c.X, c.Y, 1)
		require.NoError(t, err)

		markers := itemMarkerTiles(world, all)
		require.False(t, markers[c])
	})

	t.Run("まだ探していない空の収納のマスには出さない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		c := plane.Coord[consts.Tile]{X: 4, Y: 4}
		closet, err := lifecycle.SpawnProp(world, "closet", c.X, c.Y)
		require.NoError(t, err)
		require.False(t, world.Components.Searched.Has(closet))

		markers := itemMarkerTiles(world, all)
		require.False(t, markers[c])
	})

	t.Run("まだ探していない中身のある収納のマスには出す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		c := plane.Coord[consts.Tile]{X: 4, Y: 4}
		closet, err := lifecycle.SpawnProp(world, "closet", c.X, c.Y)
		require.NoError(t, err)
		_, err = lifecycle.SpawnStorageItem(world, "healing_potion", 1, closet)
		require.NoError(t, err)
		require.False(t, world.Components.Searched.Has(closet))

		markers := itemMarkerTiles(world, all)
		require.True(t, markers[c])
	})

	t.Run("探し終えた中身のある収納のマスには出す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		c := plane.Coord[consts.Tile]{X: 4, Y: 4}
		closet, err := lifecycle.SpawnProp(world, "closet", c.X, c.Y)
		require.NoError(t, err)
		_, err = lifecycle.SpawnStorageItem(world, "healing_potion", 1, closet)
		require.NoError(t, err)
		world.Components.Searched.Add(closet, &gc.Searched{})

		markers := itemMarkerTiles(world, all)
		require.True(t, markers[c])
	})

	t.Run("探し終えた空の収納のマスには出さない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		c := plane.Coord[consts.Tile]{X: 4, Y: 4}
		closet, err := lifecycle.SpawnProp(world, "closet", c.X, c.Y)
		require.NoError(t, err)
		world.Components.Searched.Add(closet, &gc.Searched{})

		markers := itemMarkerTiles(world, all)
		require.False(t, markers[c])
	})

	t.Run("within の外のマスは調べない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		inside := plane.Coord[consts.Tile]{X: 1, Y: 1}
		outside := plane.Coord[consts.Tile]{X: 9, Y: 9}
		// outside に本来出る条件を置いても、within が false のマスは拾わない
		_, err := lifecycle.SpawnFieldItem(world, "healing_potion", outside.X, outside.Y, 1)
		require.NoError(t, err)
		_, err = lifecycle.SpawnFieldItem(world, "bread", outside.X, outside.Y, 1)
		require.NoError(t, err)

		only := func(c plane.Coord[consts.Tile]) bool { return c == inside }
		markers := itemMarkerTiles(world, only)
		require.False(t, markers[outside])
	})
}

func TestItemMarkerGeoM_マスの右上の角へ高さをそろえて写す(t *testing.T) {
	t.Parallel()
	c := plane.Coord[consts.Tile]{X: 3, Y: 5}

	geo := itemMarkerGeoM(10, 20, c)

	// 縦横比を保つので、幅は高さ 0.65 に対して 10/20 の 0.325 になる
	x0, y0 := geo.Apply(0, 0)
	assert.InDelta(t, 3.675, x0, 1e-9)
	assert.InDelta(t, 5.0, y0, 1e-9)
	x1, y1 := geo.Apply(10, 20)
	assert.InDelta(t, 4.0, x1, 1e-9)
	assert.InDelta(t, 5.65, y1, 1e-9)
}

func TestCollectDecorations(t *testing.T) {
	t.Parallel()

	// spawnMixedStack は c に異なる品種を重ね、印の出る条件を満たす
	spawnMixedStack := func(t *testing.T, world w.World, c plane.Coord[consts.Tile]) {
		t.Helper()
		_, err := lifecycle.SpawnFieldItem(world, "healing_potion", c.X, c.Y, 1)
		require.NoError(t, err)
		_, err = lifecycle.SpawnFieldItem(world, "bread", c.X, c.Y, 1)
		require.NoError(t, err)
	}
	pc := plane.Coord[consts.Tile]{X: 10, Y: 10}
	all := func(plane.Coord[consts.Tile]) bool { return true }

	t.Run("プレイヤーがいなければ列に何も足さない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		spawnMixedStack(t, world, pc)
		prev := []spriteDraw{{layer: drawLayerGround}}

		sys := &RenderSpriteSystem{}
		assert.Equal(t, prev, sys.collectDecorations(world, prev))
	})

	t.Run("プレイヤーがマスに居なければ列に何も足さない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		player, err := lifecycle.SpawnPlayer(world, pc, "ash")
		require.NoError(t, err)
		world.Components.GridElement.Remove(player)
		spawnMixedStack(t, world, pc)
		prev := []spriteDraw{{layer: drawLayerGround}}

		sys := &RenderSpriteSystem{}
		assert.Equal(t, prev, sys.collectDecorations(world, prev))
	})

	t.Run("視界に入っていない印は描かない", func(t *testing.T) {
		t.Parallel()
		// UI リソースを積まない。対象が視界外なら画像を作らないので、フォント無しでも通る
		world := testutil.InitTestWorld(t)
		_, err := lifecycle.SpawnPlayer(world, pc, "ash")
		require.NoError(t, err)
		c := plane.Coord[consts.Tile]{X: 11, Y: 10}
		spawnMixedStack(t, world, c)
		// 印の条件は満たしていて、視界で弾いたことを前提に置く
		require.True(t, itemMarkerTiles(world, all)[c])
		require.False(t, query.IsInVision(world, pc, c))

		sys := &RenderSpriteSystem{}
		assert.Empty(t, sys.collectDecorations(world, nil))
	})

	t.Run("視界内で近いマスの印だけを右上の角に描く", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t, testutil.WithUI())
		_, err := lifecycle.SpawnPlayer(world, pc, "ash")
		require.NoError(t, err)
		near := plane.Coord[consts.Tile]{X: 12, Y: 8}
		// チェビシェフ距離 3 は印を出す範囲の外。視界に入れても描かない
		far := plane.Coord[consts.Tile]{X: 13, Y: 10}
		spawnMixedStack(t, world, near)
		spawnMixedStack(t, world, far)
		vs := query.GetVisionState(world)
		vs.VisibleTiles[gc.GridElement{Coord: near}] = true
		vs.VisibleTiles[gc.GridElement{Coord: far}] = true
		// far が描かれないのは距離で弾いたためで、印の条件と視界は満たしていることを前提に置く
		require.True(t, itemMarkerTiles(world, all)[far])
		require.True(t, query.IsInVision(world, pc, far))

		sys := &RenderSpriteSystem{}
		draws := sys.collectDecorations(world, nil)

		require.Len(t, draws, 1)
		d := draws[0]
		require.NotNil(t, d.atlas)
		assert.Equal(t, d.atlas.Bounds(), d.src)
		assert.Equal(t, itemMarkerGeoM(d.src.Dx(), d.src.Dy(), near), d.geo)
		assert.Equal(t, drawLayerMarker, d.layer)
		assert.Equal(t, [3]float64{1, 1, 1}, d.tint)
		assert.Equal(t, 1.0, d.alpha)
	})

	t.Run("設備のマスの印は車体の回し方を重ねる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t, testutil.WithUI())
		_, err := lifecycle.SpawnPlayer(world, pc, "ash")
		require.NoError(t, err)
		c := plane.Coord[consts.Tile]{X: 11, Y: 10}
		spawnMixedStack(t, world, c)
		vs := query.GetVisionState(world)
		vs.VisibleTiles[gc.GridElement{Coord: c}] = true
		xf := bodyXform{cx: 10.5, cz: 10.5, sin: 1, cos: 0, facility: true}

		sys := &RenderSpriteSystem{vehicle: vehicleView{tiles: map[plane.Coord[consts.Tile]]bodyXform{c: xf}}}
		draws := sys.collectDecorations(world, nil)

		require.Len(t, draws, 1)
		d := draws[0]
		want := itemMarkerGeoM(d.src.Dx(), d.src.Dy(), c)
		want.Concat(xf.geoM())
		assert.Equal(t, want, d.geo)
		assert.NotEqual(t, itemMarkerGeoM(d.src.Dx(), d.src.Dy(), c), d.geo)
	})

	t.Run("設備でない車体のマスの印は回さない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t, testutil.WithUI())
		_, err := lifecycle.SpawnPlayer(world, pc, "ash")
		require.NoError(t, err)
		c := plane.Coord[consts.Tile]{X: 11, Y: 10}
		spawnMixedStack(t, world, c)
		vs := query.GetVisionState(world)
		vs.VisibleTiles[gc.GridElement{Coord: c}] = true
		xf := bodyXform{cx: 10.5, cz: 10.5, sin: 1, cos: 0}

		sys := &RenderSpriteSystem{vehicle: vehicleView{tiles: map[plane.Coord[consts.Tile]]bodyXform{c: xf}}}
		draws := sys.collectDecorations(world, nil)

		require.Len(t, draws, 1)
		d := draws[0]
		assert.Equal(t, itemMarkerGeoM(d.src.Dx(), d.src.Dy(), c), d.geo)
	})
}
