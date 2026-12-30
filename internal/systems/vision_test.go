package systems

import (
	"image/color"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/mlange-42/ark/ecs"

	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/kijimaD/ruins/internal/world/stage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestComputeTileRenderMap(t *testing.T) {
	t.Parallel()

	t.Run("視界内タイルはTileRenderVisibleになる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		grid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}}
		query.GetVisionState(world).VisibleTiles = map[gc.GridElement]bool{grid: true}
		query.GetCurrentStageField(world).ExploredTiles[grid] = true

		result := computeTileRenderMap(world, nil)

		assert.Contains(t, result, grid)
		assert.IsType(t, TileRenderVisible{}, result[grid])
	})

	t.Run("記憶済みだが見えないタイルはTileRenderRememberedになる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		grid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 3}}
		query.GetVisionState(world).VisibleTiles = map[gc.GridElement]bool{}
		query.GetCurrentStageField(world).ExploredTiles[grid] = true

		result := computeTileRenderMap(world, nil)

		assert.Contains(t, result, grid)
		assert.IsType(t, TileRenderRemembered{}, result[grid])
	})

	t.Run("未探索かつ不可視のタイルはマップに含まれない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		grid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}}
		query.GetVisionState(world).VisibleTiles = map[gc.GridElement]bool{}

		result := computeTileRenderMap(world, nil)

		assert.NotContains(t, result, grid)
	})

	t.Run("光源があるタイルは光源色が設定される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		grid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}}
		query.GetVisionState(world).VisibleTiles = map[gc.GridElement]bool{grid: true}

		lights := map[gc.GridElement]gc.LightInfo{
			grid: {
				Darkness: 0.5,
				Color:    color.RGBA{R: 255, G: 200, B: 100, A: 255},
			},
		}

		result := computeTileRenderMap(world, lights)

		v, ok := result[grid].(TileRenderVisible)
		require.True(t, ok, "型が TileRenderVisible であるべき")
		assert.Equal(t, color.RGBA{R: 255, G: 200, B: 100, A: 255}, v.LightColor)
	})

}

func TestComputeTileRenderMap_視界と記憶で暗さの値が変わる(t *testing.T) {
	t.Parallel()

	t.Run("視界内タイルにはDarknessVisibleが設定される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		grid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}}
		query.GetVisionState(world).VisibleTiles = map[gc.GridElement]bool{grid: true}

		result := computeTileRenderMap(world, nil)

		v, ok := result[grid].(TileRenderVisible)
		require.True(t, ok, "型が TileRenderVisible であるべき")
		assert.Equal(t, DarknessVisible, v.Darkness)
	})

	t.Run("記憶済みタイルにはDarknessRememberedが設定される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		grid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 3}}
		query.GetVisionState(world).VisibleTiles = map[gc.GridElement]bool{}
		query.GetCurrentStageField(world).ExploredTiles[grid] = true

		result := computeTileRenderMap(world, nil)

		v, ok := result[grid].(TileRenderRemembered)
		require.True(t, ok, "型が TileRenderRemembered であるべき")
		assert.Equal(t, DarknessRemembered, v.Darkness)
	})
}

func TestComputeTileRenderMap_可視は記憶済みより優先される(t *testing.T) {
	t.Parallel()

	// 可視タイルが記憶済みタイルより優先されることを保証する
	world := testutil.InitTestWorld(t)
	grid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}}
	query.GetVisionState(world).VisibleTiles = map[gc.GridElement]bool{grid: true}
	query.GetCurrentStageField(world).ExploredTiles[grid] = true

	result := computeTileRenderMap(world, nil)

	assert.IsType(t, TileRenderVisible{}, result[grid],
		"可視+記憶済みのタイルはTileRenderVisibleになる")
}

func TestComputeTileRenderMap_光源の暗さ境界で光源色の有無が変わる(t *testing.T) {
	t.Parallel()

	t.Run("光源Darkness=1.0では光源色が設定されない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		grid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}}
		query.GetVisionState(world).VisibleTiles = map[gc.GridElement]bool{grid: true}

		lights := map[gc.GridElement]gc.LightInfo{
			grid: {
				Darkness: 1.0,
				Color:    color.RGBA{R: 255, G: 255, B: 255, A: 255},
			},
		}

		result := computeTileRenderMap(world, lights)

		v, ok := result[grid].(TileRenderVisible)
		require.True(t, ok, "型が TileRenderVisible であるべき")
		assert.Equal(t, color.RGBA{}, v.LightColor,
			"Darkness=1.0の光源では光源色が設定されない")
	})

	t.Run("光源Darkness=0.99では光源色が設定される", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		grid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 7, Y: 7}}
		query.GetVisionState(world).VisibleTiles = map[gc.GridElement]bool{grid: true}

		lights := map[gc.GridElement]gc.LightInfo{
			grid: {
				Darkness: 0.99,
				Color:    color.RGBA{R: 200, G: 150, B: 100, A: 255},
			},
		}

		result := computeTileRenderMap(world, lights)

		v, ok := result[grid].(TileRenderVisible)
		require.True(t, ok, "型が TileRenderVisible であるべき")
		assert.Equal(t, color.RGBA{R: 200, G: 150, B: 100, A: 255}, v.LightColor)
	})
}

func TestComputeTileRenderMap_空の状態では結果も空になる(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	query.GetVisionState(world).VisibleTiles = map[gc.GridElement]bool{}

	result := computeTileRenderMap(world, nil)

	assert.Empty(t, result)
}

func TestComputeTileRenderMap_可視と記憶済みと未探索が混在する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	visible := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}}
	remembered := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 2, Y: 2}}
	unknown := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 3}}

	query.GetVisionState(world).VisibleTiles = map[gc.GridElement]bool{visible: true}
	query.GetCurrentStageField(world).ExploredTiles[visible] = true
	query.GetCurrentStageField(world).ExploredTiles[remembered] = true

	result := computeTileRenderMap(world, nil)

	assert.Len(t, result, 2, "可視1+記憶済み1=2タイルがマップに含まれる")
	assert.IsType(t, TileRenderVisible{}, result[visible])
	assert.IsType(t, TileRenderRemembered{}, result[remembered])
	assert.NotContains(t, result, unknown)
}

func TestComputeTileRenderMap_マップ外座標も除外せず含める(t *testing.T) {
	t.Parallel()

	// computeTileRenderMapは境界チェックを行わない。
	// マップ外座標の除外はrenderDarkness側で行う
	world := testutil.InitTestWorld(t)
	insideGrid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}}
	outsideGrid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 99, Y: 99}}

	query.GetVisionState(world).VisibleTiles = map[gc.GridElement]bool{
		insideGrid:  true,
		outsideGrid: true,
	}

	result := computeTileRenderMap(world, nil)

	assert.Contains(t, result, insideGrid)
	assert.IsType(t, TileRenderVisible{}, result[insideGrid])
	assert.Contains(t, result, outsideGrid)
	assert.IsType(t, TileRenderVisible{}, result[outsideGrid])
}

func TestIsInMapBounds_範囲内は真で範囲外と負座標は偽(t *testing.T) {
	t.Parallel()

	level := gc.Level{TileWidth: 10, TileHeight: 5}

	assert.True(t, isInMapBounds(gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}}, level))
	assert.True(t, isInMapBounds(gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 9, Y: 4}}, level))
	assert.False(t, isInMapBounds(gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 0}}, level))
	assert.False(t, isInMapBounds(gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 5}}, level))
	assert.False(t, isInMapBounds(gc.GridElement{Coord: plane.Coord[consts.Tile]{X: -1, Y: 0}}, level))
}

func TestBuildBlockViewIndex(t *testing.T) {
	t.Parallel()

	t.Run("見通しを持たない地形と置物だけがインデックスに含まれる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		wallGrid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 4}}
		wallEntity := world.ECS.NewEntity()
		world.Components.GridElement.Add(wallEntity, &wallGrid)
		world.Components.Tile.Add(wallEntity, &gc.Tile{})
		world.Components.Passage.Add(wallEntity, &gc.Passage{})
		world.Components.Visibility.Add(wallEntity, &gc.Visibility{})

		shelfGrid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 4, Y: 4}}
		shelfEntity := world.ECS.NewEntity()
		world.Components.GridElement.Add(shelfEntity, &shelfGrid)
		world.Components.Prop.Add(shelfEntity, &gc.Prop{})
		world.Components.Passage.Add(shelfEntity, &gc.Passage{})
		world.Components.Visibility.Add(shelfEntity, &gc.Visibility{})

		floorGrid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 6}}
		floorEntity := world.ECS.NewEntity()
		world.Components.GridElement.Add(floorEntity, &floorGrid)
		world.Components.Tile.Add(floorEntity, &gc.Tile{})
		world.Components.Passage.Add(floorEntity, &gc.Passage{})
		world.Components.Visibility.Add(floorEntity, &gc.Visibility{SeeThrough: true})

		// キャラクターは見通しの印を持たないが視界を遮らない
		character := world.ECS.NewEntity()
		world.Components.GridElement.Add(character, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 6, Y: 6}})

		index := buildBlockViewIndex(world)

		assert.Equal(t, map[gc.GridElement]bool{wallGrid: true, shelfGrid: true}, index)
	})

	t.Run("見通せない地形と置物がない場合は空マップを返す", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)

		index := buildBlockViewIndex(world)

		assert.Empty(t, index)
	})
}

func TestFieldOfView_チャンク境界をまたいで視線が通り壁で遮られる(t *testing.T) {
	t.Parallel()

	// オーバーワールドは複数チャンクを1つのステージに束ねるため、視界はチャンク境界を透過する。
	// 視界にはチャンク固有の境界ロジックが無く絶対座標で動くことを、境界座標 x=chunkW を跨ぐ
	// 水平視線で固定する。遮蔽が無ければ向こう側が見え、境界上の壁で遮られる。
	const chunkW consts.Tile = 30 // 東西チャンク境界の座標
	playerTile := plane.Coord[consts.Tile]{X: chunkW - 2, Y: 10}
	playerPos := consts.TileCenterToWorld(playerTile)
	radius := consts.WorldPixel(8 * int(consts.TileSize))
	target := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: chunkW + 3, Y: 10}} // 隣チャンク側

	lookup := func(blockIndex map[gc.GridElement]bool, g gc.GridElement) (visible bool, found bool) {
		fieldOfView(playerPos, radius, blocksIn(blockIndex), func(c plane.Coord[consts.Tile], v bool) {
			if c == g.Coord {
				visible, found = v, true
			}
		})
		return visible, found
	}

	t.Run("遮蔽が無ければ隣チャンク側が見える", func(t *testing.T) {
		t.Parallel()
		visible, found := lookup(map[gc.GridElement]bool{}, target)
		require.True(t, found, "対象タイルが視界走査範囲に入る")
		assert.True(t, visible, "境界の向こう側のタイルが見える")
	})

	t.Run("境界上の壁で視線が遮られる", func(t *testing.T) {
		t.Parallel()
		blockIndex := map[gc.GridElement]bool{
			{Coord: plane.Coord[consts.Tile]{X: chunkW, Y: 10}}: true, // 境界 x=chunkW 上の壁
		}
		visible, found := lookup(blockIndex, target)
		require.True(t, found, "対象タイルが視界走査範囲に入る")
		assert.False(t, visible, "境界上の壁の向こうは見えない")
	})
}

func TestCalculateLightSourceDarkness_壁が光を遮る(t *testing.T) {
	t.Parallel()

	// 光源を (5,5) に置き Radius 10 とする。(7,5) に壁を立て、壁の手前 (6,5) は照らされ、
	// 壁の裏 (9,5) は照らされないことを固定する。光の伝播が視界と同じ遮蔽判定を通す回帰テスト。
	setup := func(t *testing.T) w.World {
		t.Helper()
		world := testutil.InitTestWorld(t)
		lightGrid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}}
		lightEntity := world.ECS.NewEntity()
		world.Components.GridElement.Add(lightEntity, &lightGrid)
		world.Components.LightSource.Add(lightEntity, &gc.LightSource{
			Radius:  10,
			Color:   color.RGBA{R: 255, G: 220, B: 150, A: 255},
			Enabled: true,
		})
		return world
	}
	wall := map[gc.GridElement]bool{
		{Coord: plane.Coord[consts.Tile]{X: 7, Y: 5}}: true,
	}

	t.Run("壁の手前のタイルは照らされる", func(t *testing.T) {
		t.Parallel()
		world := setup(t)
		info := calculateLightSourceDarkness(collectLitLights(world), plane.Coord[consts.Tile]{X: 6, Y: 5}, blocksIn(wall), 0.0, [3]float64{1, 1, 1})
		assert.Less(t, info.Darkness, 1.0, "手前のタイルは光が届き暗闇が解消される")
	})

	t.Run("壁の裏のタイルは照らされない", func(t *testing.T) {
		t.Parallel()
		world := setup(t)
		info := calculateLightSourceDarkness(collectLitLights(world), plane.Coord[consts.Tile]{X: 9, Y: 5}, blocksIn(wall), 0.0, [3]float64{1, 1, 1})
		assert.Equal(t, 1.0, info.Darkness, "壁の裏は光が遮られ完全に暗いまま")
		// 光が寄与しないと RGB は 0 のまま。A は常に 255 が入るので RGB だけを見る。
		// Darkness=1.0 なら描画側が色を無視するため、この色は実効に影響しない
		assert.Equal(t, color.RGBA{A: 255}, info.Color, "光が届かないので色は乗らない。RGBは0")
	})

	t.Run("遮蔽が無ければ同じタイルが照らされる", func(t *testing.T) {
		t.Parallel()
		world := setup(t)
		// 壁を除いた同座標で照らされることを示し、暗いのは距離でなく遮蔽が原因だと確定する
		info := calculateLightSourceDarkness(collectLitLights(world), plane.Coord[consts.Tile]{X: 9, Y: 5}, blocksIn(map[gc.GridElement]bool{}), 0.0, [3]float64{1, 1, 1})
		assert.Less(t, info.Darkness, 1.0, "壁が無ければ壁の裏と同じ位置でも照らされる")
	})
}

// TestCalculateLightSourceDarkness_明るさの合成 は明るさが距離減衰・加算・環境光で
// 決まることを固定する。遮蔽テストは「届くか」しか見ないので、減衰形状と合成を別に押さえる。
func TestCalculateLightSourceDarkness_明るさの合成(t *testing.T) {
	t.Parallel()

	noWall := map[gc.GridElement]bool{}
	addLight := func(world w.World, x, y int) {
		grid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}}
		e := world.ECS.NewEntity()
		world.Components.GridElement.Add(e, &grid)
		world.Components.LightSource.Add(e, &gc.LightSource{
			Radius:  10,
			Color:   color.RGBA{R: 255, G: 255, B: 255, A: 255},
			Enabled: true,
		})
	}

	t.Run("光源に近いほど明るい", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		addLight(world, 5, 5)
		near := calculateLightSourceDarkness(collectLitLights(world), plane.Coord[consts.Tile]{X: 6, Y: 5}, blocksIn(noWall), 0.0, [3]float64{1, 1, 1})
		far := calculateLightSourceDarkness(collectLitLights(world), plane.Coord[consts.Tile]{X: 13, Y: 5}, blocksIn(noWall), 0.0, [3]float64{1, 1, 1})
		assert.Less(t, near.Darkness, far.Darkness, "近いタイルの方が暗さが小さい")
	})

	t.Run("光源が重なると明るくなる", func(t *testing.T) {
		t.Parallel()
		// プラトー外の距離8で、1灯と2灯を比べる。加算されるので2灯の方が暗さが小さい
		one := testutil.InitTestWorld(t)
		addLight(one, 5, 5)
		darknessOne := calculateLightSourceDarkness(collectLitLights(one), plane.Coord[consts.Tile]{X: 13, Y: 5}, blocksIn(noWall), 0.0, [3]float64{1, 1, 1}).Darkness

		two := testutil.InitTestWorld(t)
		addLight(two, 5, 5)
		addLight(two, 21, 5)
		darknessTwo := calculateLightSourceDarkness(collectLitLights(two), plane.Coord[consts.Tile]{X: 13, Y: 5}, blocksIn(noWall), 0.0, [3]float64{1, 1, 1}).Darkness

		assert.Less(t, darknessTwo, darknessOne, "2灯に照らされると加算で明るくなる")
	})

	t.Run("光の届かないタイルは環境光で決まる", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		// 光源を置かない。暗さ = 1 - 環境光
		info := calculateLightSourceDarkness(collectLitLights(world), plane.Coord[consts.Tile]{X: 5, Y: 5}, blocksIn(noWall), 0.3, [3]float64{1, 1, 1})
		assert.InDelta(t, 0.7, info.Darkness, 1e-9, "光が無ければ暗さは環境光で決まる")
	})
}

// TestCalculateLightSourceDarkness_明るい環境光では光源が何も足さない は、
// 日光の強い屋外の昼に火が明るさも色も足さず、暗い環境光でだけ効くことを固定する。
func TestCalculateLightSourceDarkness_明るい環境光では光源が何も足さない(t *testing.T) {
	t.Parallel()

	noWall := map[gc.GridElement]bool{}
	world := testutil.InitTestWorld(t)
	grid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}}
	e := world.ECS.NewEntity()
	world.Components.GridElement.Add(e, &grid)
	// 火を模した暖色の光源
	world.Components.LightSource.Add(e, &gc.LightSource{
		Radius:  10,
		Color:   color.RGBA{R: 255, G: 128, B: 0, A: 255},
		Enabled: true,
	})

	// 光源の中心タイルを、白い環境光の明暗2条件で見る
	const brightAmbient = 0.9
	bright := calculateLightSourceDarkness(collectLitLights(world), plane.Coord[consts.Tile]{X: 5, Y: 5}, blocksIn(noWall), brightAmbient, [3]float64{1, 1, 1})
	dark := calculateLightSourceDarkness(collectLitLights(world), plane.Coord[consts.Tile]{X: 5, Y: 5}, blocksIn(noWall), 0.06, [3]float64{1, 1, 1})

	// 明るい屋外では火は色も明るさも足さない。色は環境光色、暗さは環境光だけで決まる
	assert.Equal(t, color.RGBA{R: 255, G: 255, B: 255, A: 255}, bright.Color, "火の色が乗らず環境光色のまま")
	assert.InDelta(t, 1-brightAmbient, bright.Darkness, 1e-9, "火が明るさを足さず環境光のままになる")
	// 暗い環境光では火が効く。暖色が乗り、環境光だけより明るい
	assert.Greater(t, dark.Color.R, dark.Color.B, "暗いと火の暖色が乗り赤が青を上回る")
	assert.Less(t, dark.Darkness, 1-0.06, "暗いと火が明るさを足す")
}

// TestCalculateLightSourceDarkness_抑制時は有彩の環境光色をそのまま返す は、
// 光源が寄与しない明るさで、白でなく環境光の色味がそのまま出ることを固定する。
func TestCalculateLightSourceDarkness_抑制時は有彩の環境光色をそのまま返す(t *testing.T) {
	t.Parallel()

	noWall := map[gc.GridElement]bool{}
	world := testutil.InitTestWorld(t)
	grid := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}}
	e := world.ECS.NewEntity()
	world.Components.GridElement.Add(e, &grid)
	world.Components.LightSource.Add(e, &gc.LightSource{
		Radius:  10,
		Color:   color.RGBA{R: 255, G: 128, B: 0, A: 255},
		Enabled: true,
	})

	// 暖色の環境光。lightFadeHigh 以上の明るさなので火は寄与せず、環境光色がそのまま出る
	warm := [3]float64{1.0, 0.72, 0.52}
	info := calculateLightSourceDarkness(collectLitLights(world), plane.Coord[consts.Tile]{X: 5, Y: 5}, blocksIn(noWall), 0.9, warm)
	assert.Equal(t, color.RGBA{R: 255, G: 183, B: 132, A: 255}, info.Color, "抑制時は白でなく環境光の暖色をそのまま返す")
}

func TestTileRenderAt(t *testing.T) {
	t.Parallel()

	present := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}}
	absent := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 2, Y: 2}}
	visible := TileRenderVisible{Darkness: DarknessVisible}
	m := map[gc.GridElement]TileRenderInfo{present: visible}

	t.Run("マップにあればその描画情報を返す", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, visible, tileRenderAt(m, present))
	})

	t.Run("マップに無ければ未探索を返す", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, TileRenderUnexplored{}, tileRenderAt(m, absent))
	})
}

func TestCollectLitLights_点いた光源だけを集める(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	for i, enabled := range []bool{true, false} {
		e := world.ECS.NewEntity()
		world.Components.LightSource.Add(e, &gc.LightSource{Radius: 4, Enabled: enabled})
		world.Components.GridElement.Add(e, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: consts.Tile(i), Y: 0}})
	}

	lights := collectLitLights(world)
	require.Len(t, lights, 1)
	assert.Equal(t, gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 0, Y: 0}}, lights[0].pos)
}

func TestCollectLitLights_持っている点いた灯りを持ち主の位置で照らす(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	var torch ecs.Entity
	for _, stack := range query.BackpackStacks(world, player) {
		if world.Components.LightSource.Has(stack.Rep) {
			torch = stack.Rep
		}
	}
	require.NotEqual(t, ecs.Entity{}, torch)
	torchLight := *world.Components.LightSource.Get(torch)

	assert.Equal(t, []litLight{{pos: gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: 5}}, light: torchLight}}, collectLitLights(world), "最初の松明は点いて渡るので照らす")

	lifecycle.SwitchOff(world, torch)
	assert.Empty(t, collectLitLights(world), "消すと照らさない")

	world.Components.Switch.Get(torch).On = true
	lifecycle.MoveUnitsToField(world, torch, 1, plane.Coord[consts.Tile]{X: 7, Y: 5}, player)
	assert.Equal(t, []litLight{{pos: gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 7, Y: 5}}, light: torchLight}}, collectLitLights(world), "点いたまま手放すと置いた所で照らす")
}

func TestCollectLitLights_プレイヤーでない持ち主の灯りも照らす(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 3, Y: 4}, "bat")
	require.NoError(t, err)
	torch, err := lifecycle.SpawnItemInBackpack(world, "torch", 1, enemy)
	require.NoError(t, err)
	lifecycle.SwitchOnStartingLight(world, torch)

	assert.Equal(t, []litLight{{pos: gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 4}}, light: *world.Components.LightSource.Get(torch)}}, collectLitLights(world))
}

func TestCollectLitLights_持ち主の灯りと持った灯りは明るい方の1つだけを残す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	owner := world.ECS.NewEntity()
	world.Components.GridElement.Add(owner, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 2, Y: 2}})
	own := gc.LightSource{Radius: 2, Color: color.RGBA{R: 1, A: 255}, Enabled: true}
	world.Components.LightSource.Add(owner, &own)
	torch, err := lifecycle.SpawnItemInBackpack(world, "torch", 1, owner)
	require.NoError(t, err)
	pos := gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 2, Y: 2}}

	assert.Equal(t, []litLight{{pos: pos, light: own}}, collectLitLights(world), "消えた松明は比べない")

	lifecycle.SwitchOnStartingLight(world, torch)
	assert.Equal(t, []litLight{{pos: pos, light: *world.Components.LightSource.Get(torch)}}, collectLitLights(world), "持った松明の方が明るければ置き換える")

	world.Components.LightSource.Get(owner).Radius = 20
	assert.Equal(t, []litLight{{pos: pos, light: gc.LightSource{Radius: 20, Color: own.Color, Enabled: true}}}, collectLitLights(world), "自分の灯りの方が明るければ残す")
}

func TestCollectLitLights_位置を持たない持ち主の灯りは照らさない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	owner := world.ECS.NewEntity()
	torch, err := lifecycle.SpawnItemInBackpack(world, "torch", 1, owner)
	require.NoError(t, err)
	lifecycle.SwitchOnStartingLight(world, torch)
	placed := world.ECS.NewEntity()
	world.Components.GridElement.Add(placed, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}})
	lamp := gc.LightSource{Radius: 3, Enabled: true}
	world.Components.LightSource.Add(placed, &lamp)

	assert.Equal(t, []litLight{{pos: gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}}, light: lamp}}, collectLitLights(world))
}

func TestCollectLitLights_拾った灯りは拾ったステージを離れても持ち主の位置で照らす(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	first, second := gc.NewDungeonStage("テスト遺跡", 1), gc.NewDungeonStage("テスト遺跡", 2)
	query.GetDungeon(world).CurrentStage = first
	player := world.ECS.NewEntity()
	world.Components.Player.Add(player, &gc.Player{})
	world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 3}})
	torch, err := lifecycle.SpawnFieldItem(world, "torch", 3, 3, 1)
	require.NoError(t, err)
	lifecycle.SwitchOnStartingLight(world, torch)
	lamp := world.ECS.NewEntity()
	world.Components.GridElement.Add(lamp, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 1, Y: 1}})
	world.Components.LightSource.Add(lamp, &gc.LightSource{Radius: 3, Enabled: true})
	stage.Bind(world, first)
	require.NoError(t, lifecycle.MoveToBackpack(world, torch, player))

	require.NoError(t, stage.SwapTo(world, second, func(w.World, gc.StageKey) error { return nil }))

	assert.Equal(t, []litLight{{pos: gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 3}}, light: *world.Components.LightSource.Get(torch)}}, collectLitLights(world), "置いた灯りは退避し、持った松明は持ち主と一緒に来る")
}

func TestCollectLitLights_退避したステージの体が持つ灯りは照らさない(t *testing.T) {
	t.Parallel()
	first, second := gc.NewDungeonStage("テスト遺跡", 1), gc.NewDungeonStage("テスト遺跡", 2)
	world := testutil.InitTestWorld(t, testutil.WithCurrentStage(first))
	enemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 3, Y: 4}, "bat")
	require.NoError(t, err)
	torch, err := lifecycle.SpawnItemInBackpack(world, "torch", 1, enemy)
	require.NoError(t, err)
	lifecycle.SwitchOnStartingLight(world, torch)
	stage.Bind(world, first)
	require.True(t, world.Components.StageBound.Has(enemy))
	require.Equal(t, first, world.Components.StageBound.Get(enemy).Key, "持ち主は離れるステージに束縛されている")
	require.True(t, world.Components.LightSource.Has(torch))
	require.Equal(t, []litLight{{pos: gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 3, Y: 4}}, light: *world.Components.LightSource.Get(torch)}}, collectLitLights(world), "離れる前は持ち主の位置で照らす")

	require.NoError(t, stage.SwapTo(world, second, func(w.World, gc.StageKey) error { return nil }))

	assert.Empty(t, collectLitLights(world), "持ち主と一緒に退避した灯りは今のステージを照らさない")
}

// 計算し直したかは、見えるマスを空にしておき、埋め直されたかで確かめる
func TestVisionSystem_入力が変わったときだけ計算し直す(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		change func(world w.World)
		redone bool
	}{
		{name: "何も変えない", change: func(w.World) {}, redone: false},
		{name: "灯りを点ける", change: func(world w.World) {
			lamp := world.ECS.NewEntity()
			world.Components.GridElement.Add(lamp, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 12, Y: 10}})
			world.Components.LightSource.Add(lamp, &gc.LightSource{Radius: 3, Enabled: true})
		}, redone: true},
		{name: "見通せない物を置く", change: func(world w.World) {
			wall := world.ECS.NewEntity()
			world.Components.GridElement.Add(wall, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 11, Y: 10}})
			world.Components.Visibility.Add(wall, &gc.Visibility{SeeThrough: false})
		}, redone: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			player := world.ECS.NewEntity()
			world.Components.Player.Add(player, &gc.Player{})
			world.Components.GridElement.Add(player, &gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 10, Y: 10}})
			sys := NewVisionSystem()
			require.NoError(t, sys.Update(world))
			vs := query.GetVisionState(world)
			require.NotEmpty(t, vs.VisibleTiles, "前提として最初の計算で見えるマスがある")
			vs.VisibleTiles = map[gc.GridElement]bool{}

			tc.change(world)
			require.NoError(t, sys.Update(world))

			assert.Equal(t, tc.redone, len(vs.VisibleTiles) > 0)
		})
	}
}
