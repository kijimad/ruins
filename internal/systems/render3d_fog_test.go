package systems

import (
	"fmt"
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/render3d"
	"github.com/kijimaD/ruins/internal/testutil"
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
		got[d] = fog.amount(render3d.At(0.5+d, 0, 0.5))
	}
	assert.Equal(t, map[float64]float64{0: 0, 28: 0, 34: 0.5, 40: 1, 50: 1}, got)
	assert.Equal(t, 0.5, fog.amount(render3d.At(0.5, 3, 34.5)), "高さは見ない")
}

func TestFogOf_地上でなければ霧をかけない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	fog, err := (&Render3DSystem{UseFOV: true}).fogOf(world)
	require.NoError(t, err)
	assert.Equal(t, sceneFog{}, fog)
	assert.Equal(t, 0.0, fog.amount(render3d.At(100, 0, 100)))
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
			_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 7}, "ash")
			require.NoError(t, err)
			query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
			query.EnsureSeamlessBand(world)
			query.GetWeather(world).Current = tc.weather
			query.GetGameTime(world).TotalTurns = 625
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
	center := consts.Coord[consts.Tile]{X: 25, Y: 25}
	projector := render3d.NewProjector(gc.Camera{Pitch: gc.CameraDefaultPitch, Dist: gc.CameraDefaultDist}, center, 960, 720)
	fog := sceneFog{enabled: true, color: [3]float64{0.9, 0.9, 0.9}, cx: 25.5, cz: 25.5, start: 28, end: 40}

	var floor, wall []r3quad
	quads := fog.collectBank(nil, projector, func(consts.Coord[consts.Tile]) bool { return true })
	for i := range quads {
		if quads[i].alpha == [4]float64{0, 0, 1, 1} {
			wall = append(wall, quads[i])
		} else {
			floor = append(floor, quads[i])
		}
	}

	require.Len(t, floor, fogWallSegments)
	require.Len(t, wall, fogWallSegments, "カメラが筒の内側なら全部の板の内側が見える")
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
	assert.Empty(t, sceneFog{}.collectBank(nil, projector, func(consts.Coord[consts.Tile]) bool { return true }), "霧が無ければ何も積まない")
}

func TestSceneFogCollectBank_カメラが筒の外なら奥側の板だけを立てる(t *testing.T) {
	t.Parallel()
	center := consts.Coord[consts.Tile]{X: 25, Y: 25}
	projector := render3d.NewProjector(gc.Camera{Pitch: gc.CameraDefaultPitch, Dist: gc.CameraDefaultDist}, center, 960, 720)
	fog := sceneFog{enabled: true, cx: 25.5, cz: 25.5, start: 2.1, end: 3}

	var floor, wall []r3quad
	quads := fog.collectBank(nil, projector, func(consts.Coord[consts.Tile]) bool { return true })
	for i := range quads {
		if quads[i].alpha == [4]float64{0, 0, 1, 1} {
			wall = append(wall, quads[i])
		} else {
			floor = append(floor, quads[i])
		}
	}

	assert.Len(t, floor, fogWallSegments, "床の輪は地面なので全部積む")
	require.NotEmpty(t, wall)
	assert.Less(t, len(wall), fogWallSegments, "手前の板は場面を隠すので積まない")
	for i := range wall {
		assert.True(t, projector.FacesCamera(wall[i].p), "内側の面がカメラを向く板だけ")
	}
}

func TestSceneFogCollectBank_霧の端に立つ板は筒と床の輪より後に描く(t *testing.T) {
	t.Parallel()
	center := consts.Coord[consts.Tile]{X: 25, Y: 25}
	projector := render3d.NewProjector(gc.Camera{Pitch: gc.CameraDefaultPitch, Dist: gc.CameraDefaultDist}, center, 960, 720)
	fog := sceneFog{enabled: true, cx: 25.5, cz: 25.5, start: 8.4, end: 12}
	// 視界の半径の内側すれすれに、立て板を北向きに立てる
	board := r3quad{p: [4]render3d.Vec{
		render3d.At(25.05, render3d.BillboardHeight, 13.7), render3d.At(25.95, render3d.BillboardHeight, 13.7),
		render3d.At(25.95, 0, 13.7), render3d.At(25.05, 0, 13.7),
	}}
	quads := fog.collectBank([]r3quad{board}, projector, func(consts.Coord[consts.Tile]) bool { return true })

	sortQuadsByDepth(quads, projector.Depth)

	last := -1
	boardAt := -1
	for i, q := range quads {
		if q.atlas == nil {
			boardAt = i
			continue
		}
		mid := render3d.Scale(render3d.Add(q.p[0], q.p[1]), 0.5)
		if math.Abs(mid.X-25.5) < 0.5 && mid.Z < 25.5 {
			last = max(last, i)
		}
	}
	require.NotEqual(t, -1, last, "前提: 立て板の真北に床の輪と筒の板がある")
	assert.Greater(t, boardAt, last)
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
	far := [4]render3d.Vec{render3d.At(50, 8, 0), render3d.At(51, 8, 0), render3d.At(51, 0, 0), render3d.At(50, 0, 0)}
	project := func(render3d.Vec) (consts.Coord[consts.ScreenPixel], bool) {
		return consts.Coord[consts.ScreenPixel]{}, true
	}
	sys := &Render3DSystem{}
	var verts []ebiten.Vertex
	var inds []uint16

	sys.emitQuad(&verts, &inds, &r3quad{p: far, alpha: [4]float64{0, 0, 1, 1}, remembered: true}, project, fog)
	sys.emitQuad(&verts, &inds, &r3quad{p: far, alpha: opaque, silhouette: true}, project, fog)

	type vert struct{ a, fog, sepia float32 }
	got := make([]vert, len(verts))
	for i, v := range verts {
		got[i] = vert{v.ColorA, v.Custom0, v.Custom1}
	}
	assert.Equal(t, []vert{
		{0, 1, 1}, {0, 1, 1}, {1, 1, 1}, {1, 1, 1},
		{1, silhouetteFogMax, 0}, {1, silhouetteFogMax, 0}, {1, silhouetteFogMax, 0}, {1, silhouetteFogMax, 0},
	}, got)
}

func TestSceneFogCollectBank_視界が霧の端まで届く方向にだけ積む(t *testing.T) {
	t.Parallel()
	center := consts.Coord[consts.Tile]{X: 25, Y: 25}
	projector := render3d.NewProjector(gc.Camera{Pitch: gc.CameraDefaultPitch, Dist: gc.CameraDefaultDist}, center, 960, 720)
	fog := sceneFog{enabled: true, cx: 25.5, cz: 25.5, start: 28, end: 40}
	// 北の半分だけが見えている。南は壁の陰か地図の外
	north := func(c consts.Coord[consts.Tile]) bool { return c.Y < center.Y }

	quads := fog.collectBank(nil, projector, north)

	var floors int
	for i := range quads {
		mid := render3d.Scale(render3d.Add(quads[i].p[0], quads[i].p[1]), 0.5)
		assert.Less(t, mid.Z, 25.5, "北にだけ積む")
		if quads[i].alpha == opaque {
			floors++
		}
	}
	assert.Equal(t, fogWallSegments/2, floors)
	assert.Empty(t, fog.collectBank(nil, projector, func(consts.Coord[consts.Tile]) bool { return false }), "見えていなければ何も積まない")
}

func TestSceneFogCollectBank_手前側の床の輪の上に立つ板は輪より後に描く(t *testing.T) {
	t.Parallel()
	center := consts.Coord[consts.Tile]{X: 25, Y: 25}
	projector := render3d.NewProjector(gc.Camera{Pitch: gc.CameraDefaultPitch, Dist: gc.CameraDefaultDist}, center, 960, 720)
	fog := sceneFog{enabled: true, cx: 25.5, cz: 25.5, start: 8.4, end: 12}
	// カメラのいる南側で、床の輪の帯の上に立て板を立てる
	board := r3quad{p: [4]render3d.Vec{
		render3d.At(25.05, render3d.BillboardHeight, 37), render3d.At(25.95, render3d.BillboardHeight, 37),
		render3d.At(25.95, 0, 37), render3d.At(25.05, 0, 37),
	}}
	quads := fog.collectBank([]r3quad{board}, projector, func(consts.Coord[consts.Tile]) bool { return true })

	sortQuadsByDepth(quads, projector.Depth)

	last := -1
	boardAt := -1
	for i := range quads {
		if quads[i].atlas == nil {
			boardAt = i
			continue
		}
		mid := render3d.Scale(render3d.Add(quads[i].p[0], quads[i].p[1]), 0.5)
		if quads[i].alpha == opaque && math.Abs(mid.X-25.5) < 0.5 && mid.Z > 25.5 {
			last = max(last, i)
		}
	}
	require.NotEqual(t, -1, last, "前提: 立て板の真下に床の輪の板がある")
	assert.Greater(t, boardAt, last)
}
