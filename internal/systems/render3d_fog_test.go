package systems

import (
	"fmt"
	"math"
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
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSceneFogAmount_床の上の距離で濃くなる(t *testing.T) {
	t.Parallel()
	fog := sceneFog{enabled: true, cx: 0.5, cz: 0.5, start: 28, end: 40}
	got := map[float64]float64{}
	for _, d := range []float64{0, 28, 34, 40, 50} {
		got[d] = fog.amount(tileview.At(0.5+d, 0, 0.5))
	}
	assert.Equal(t, map[float64]float64{0: 0, 28: 0, 34: 0.5, 40: 1, 50: 1}, got)
	assert.Equal(t, 0.5, fog.amount(tileview.At(0.5, 3, 34.5)), "高さは見ない")
}

func TestFogOf_地上でなければ霧をかけない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	fog, err := (&Render3DSystem{UseFOV: true}).fogOf(world)
	require.NoError(t, err)
	assert.Equal(t, sceneFog{}, fog)
	assert.Equal(t, 0.0, fog.amount(tileview.At(100, 0, 100)))
}

func TestFogOf_地上では日照の色で天候の視界の端に霧をかける(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		weather gc.WeatherKind
		radius  float64
	}{
		{gc.WeatherClear, 40},
		{gc.WeatherBlizzard, 12},
	} {
		t.Run(fmt.Sprint(tc.radius), func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 7}, "ash")
			require.NoError(t, err)
			query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
			query.EnsureSeamlessBand(world)
			query.GetWeather(world).Current = tc.weather
			query.GetGameTime(world).TotalTurns = gc.MidTurnAt(1, gc.TimeDay)
			day := world.Resources.CalendarDefs.TimesOfDay[gc.TimeDay]

			fog, err := (&Render3DSystem{UseFOV: true}).fogOf(world)
			require.NoError(t, err)
			assert.Equal(t, sceneFog{
				enabled: true,
				color:   scaleCol(day.AmbientColor, day.Daylight),
				cx:      5.5,
				cz:      7.5,
				start:   tc.radius * fogStartRatio,
				end:     tc.radius,
			}, fog)
		})
	}
}

func TestSceneFogCollectBank_霧の端に床の輪と下が不透明な筒を積む(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 25, Y: 25}
	projector := tileview.NewPerspectiveProjector(gc.Camera{Pitch: gc.CameraDefaultPitch, Dist: gc.CameraDefaultDist}, center, 960, 720)
	fog := sceneFog{enabled: true, color: [3]float64{0.9, 0.9, 0.9}, cx: 25.5, cz: 25.5, start: 28, end: 40}

	var floor, wall []r3quad
	quads := fog.collectBank(nil, projector, func(plane.Coord[consts.Tile]) bool { return true })
	for i := range quads {
		if quads[i].alpha == [4]float64{0, 0, 1, 1} {
			wall = append(wall, quads[i])
		} else {
			floor = append(floor, quads[i])
		}
	}

	// 霧の端40の円周を幅0.75の板で囲むと336枚になる
	require.Len(t, floor, 336)
	require.Len(t, wall, 336, "カメラが筒の内側なら全部の板の内側が見える")
	for i := range floor {
		q := &floor[i]
		assert.Equal(t, opaque, q.alpha)
		assert.InDelta(t, 40-fogFloorInset, math.Hypot(q.p[0].X-25.5, q.p[0].Z-25.5), 1e-9, "内の縁は霧の端の内側")
		assert.InDelta(t, 40+fogWallOutset, math.Hypot(q.p[3].X-25.5, q.p[3].Z-25.5), 1e-9, "外の縁は筒の根元")
	}
	for i := range wall {
		q := &wall[i]
		assert.Equal(t, [4]float64{fogWallHeight, fogWallHeight, 0, 0}, [4]float64{q.p[0].Y, q.p[1].Y, q.p[2].Y, q.p[3].Y})
		assert.InDelta(t, 40+fogWallOutset, math.Hypot(q.p[3].X-25.5, q.p[3].Z-25.5), 1e-9, "見えるマスの角より外に立てる")
	}
	assert.Empty(t, sceneFog{}.collectBank(nil, projector, func(plane.Coord[consts.Tile]) bool { return true }), "霧が無ければ何も積まない")
}

func TestSceneFogCollectBank_カメラが筒の外なら奥側の板だけを立てる(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 25, Y: 25}
	projector := tileview.NewPerspectiveProjector(gc.Camera{Pitch: gc.CameraDefaultPitch, Dist: gc.CameraDefaultDist}, center, 960, 720)
	fog := sceneFog{enabled: true, cx: 25.5, cz: 25.5, start: 2.1, end: 3}

	var floor, wall []r3quad
	quads := fog.collectBank(nil, projector, func(plane.Coord[consts.Tile]) bool { return true })
	for i := range quads {
		if quads[i].alpha == [4]float64{0, 0, 1, 1} {
			wall = append(wall, quads[i])
		} else {
			floor = append(floor, quads[i])
		}
	}

	assert.Len(t, floor, 26, "床の輪は地面なので全部積む。霧の端3の円周を幅0.75の板で囲むと26枚")
	require.NotEmpty(t, wall)
	assert.Less(t, len(wall), 26, "手前の板は場面を隠すので積まない")
	for i := range wall {
		assert.True(t, projector.FacesCamera(wall[i].p), "内側の面がカメラを向く板だけ")
	}
}

func TestKeepsSilhouette_見えているときだけ描く立つ物の形(t *testing.T) {
	t.Parallel()
	got := map[rawschema.SpriteShape]bool{"": keepsSilhouette("")}
	for _, shape := range rawschema.SpriteShapeValues() {
		got[shape] = keepsSilhouette(shape)
	}
	assert.Equal(t, map[rawschema.SpriteShape]bool{
		"":               true,
		rawschema.Facing: true,
		rawschema.Flat:   false,
		rawschema.Inset:  false,
		rawschema.Linked: false,
	}, got)
}

func TestEmitQuad_頂点に霧の濃さと記憶の印と透明さを載せる(t *testing.T) {
	t.Parallel()
	fog := sceneFog{enabled: true, cx: 0, cz: 0, start: 28, end: 40}
	far := [4]tileview.Vec{tileview.At(50, 8, 0), tileview.At(51, 8, 0), tileview.At(51, 0, 0), tileview.At(50, 0, 0)}
	project := func(tileview.Vec) (plane.Coord[consts.ScreenPixel], bool) {
		return plane.Coord[consts.ScreenPixel]{}, true
	}
	sys := &Render3DSystem{}
	var verts []ebiten.Vertex
	var inds []uint16

	sys.emitQuad(&verts, &inds, &r3quad{p: far, alpha: [4]float64{0, 0, 1, 1}}, project, fog)
	sys.emitQuad(&verts, &inds, &r3quad{p: far, alpha: opaque, remembered: true}, project, fog)
	sys.emitQuad(&verts, &inds, &r3quad{p: far, alpha: opaque, silhouette: true}, project, fog)

	type vert struct{ a, fog, sepia float32 }
	got := make([]vert, len(verts))
	for i, v := range verts {
		got[i] = vert{v.ColorA, v.Custom0, v.Custom1}
	}
	assert.Equal(t, []vert{
		{0, 1, 0}, {0, 1, 0}, {1, 1, 0}, {1, 1, 0},
		{1, 0, 1}, {1, 0, 1}, {1, 0, 1}, {1, 0, 1},
		{1, silhouetteFogMax, 0}, {1, silhouetteFogMax, 0}, {1, silhouetteFogMax, 0}, {1, silhouetteFogMax, 0},
	}, got)
}

func TestSceneFogCollectBank_視界が霧の端まで届く方向にだけ積む(t *testing.T) {
	t.Parallel()
	center := plane.Coord[consts.Tile]{X: 25, Y: 25}
	projector := tileview.NewPerspectiveProjector(gc.Camera{Pitch: gc.CameraDefaultPitch, Dist: gc.CameraDefaultDist}, center, 960, 720)
	fog := sceneFog{enabled: true, cx: 25.5, cz: 25.5, start: 28, end: 40}
	// 北の半分だけが見えている。南は壁の陰か地図の外
	north := func(c plane.Coord[consts.Tile]) bool { return c.Y < center.Y }

	quads := fog.collectBank(nil, projector, north)

	var floors int
	for i := range quads {
		mid := tileview.Scale(tileview.Add(quads[i].p[0], quads[i].p[1]), 0.5)
		assert.Less(t, mid.Z, 25.5, "北にだけ積む")
		if quads[i].alpha == opaque {
			floors++
		}
	}
	assert.Equal(t, 166, floors, "336枚のうち、霧の端の1マス内側が北のマスに落ちる板")
	assert.Empty(t, fog.collectBank(nil, projector, func(plane.Coord[consts.Tile]) bool { return false }), "見えていなければ何も積まない")
}

func TestBuildScene_霧の床の輪と筒は並べ替えず先頭に残す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	world.Resources.SetScreenDimensions(960, 720)
	center := plane.Coord[consts.Tile]{X: 25, Y: 25}
	_, err := lifecycle.SpawnPlayer(world, center, "ash")
	require.NoError(t, err)
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	query.EnsureSeamlessBand(world)
	query.GetGameTime(world).TotalTurns = gc.MidTurnAt(1, gc.TimeDay)
	visible := map[gc.GridElement]bool{}
	for dy := consts.Tile(-40); dy <= 40; dy++ {
		for dx := consts.Tile(-40); dx <= 40; dx++ {
			if dx*dx+dy*dy <= 39*39 {
				visible[gc.GridElement{Coord: plane.Coord[consts.Tile]{X: center.X + dx, Y: center.Y + dy}}] = true
			}
		}
	}
	query.GetVisionState(world).VisibleTiles = visible

	quads, projector, fog, err := (&Render3DSystem{UseFOV: true}).buildScene(world)
	require.NoError(t, err)

	bank := fog.collectBank(nil, projector, func(c plane.Coord[consts.Tile]) bool { return visible[gc.GridElement{Coord: c}] })
	require.NotEmpty(t, bank)
	require.GreaterOrEqual(t, len(quads), len(bank))
	assert.Equal(t, bank, quads[:len(bank)], "霧は積んだ順のまま最初に描く")
}

func TestSceneFogClip_霧の端より外のマスは描かない(t *testing.T) {
	t.Parallel()
	fog := sceneFog{enabled: true, cx: 0.5, cz: 0.5, start: 28, end: 40}
	all := func(*gc.GridElement) ([3]float64, bool, bool) { return [3]float64{1, 1, 1}, true, false }
	clipped := fog.clip(all)

	got := map[consts.Tile]bool{}
	for _, x := range []consts.Tile{0, 40, 41} {
		_, drawable, _ := clipped(&gc.GridElement{Coord: plane.Coord[consts.Tile]{X: x, Y: 0}})
		got[x] = drawable
	}
	assert.Equal(t, map[consts.Tile]bool{0: true, 40: true, 41: false}, got, "中心が霧の端の40以内なら描く")
	_, drawable, _ := sceneFog{}.clip(all)(&gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 100, Y: 0}})
	assert.True(t, drawable, "霧が無ければ遠くも描く")
}

func TestFogWallOutset_見えるマスの角より外に筒を立てる(t *testing.T) {
	t.Parallel()
	// 見えるマスは中心が霧の端以内で、角は最大で中心から対角の半分だけ外へ出る。筒がそれより内側だと、見えている物が隠れ、根元に隙間が残る
	assert.Greater(t, fogWallOutset, math.Sqrt2/2)
}
