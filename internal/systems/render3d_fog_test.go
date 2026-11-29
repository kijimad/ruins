package systems

import (
	"math"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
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
			end:     tc.radius - fogEndInset,
		}, fog)
	}
}

func TestSceneFogCollectWall_霧の端に下が不透明な筒を立てる(t *testing.T) {
	t.Parallel()
	center := consts.Coord[consts.Tile]{X: 25, Y: 25}
	projector := render3d.NewProjector(gc.Camera{Pitch: gc.CameraDefaultPitch, Dist: gc.CameraDefaultDist}, center, 960, 720)
	fog := sceneFog{enabled: true, color: [3]float64{0.9, 0.9, 0.9}, cx: 25.5, cz: 25.5, start: 27.3, end: 39}

	quads := fog.collectWall(nil, projector)

	require.Len(t, quads, fogWallSegments, "カメラが筒の内側なら全部の板の内側が見える")
	for _, q := range quads {
		assert.Equal(t, [4]float64{0, 0, 1, 1}, q.alpha, "上は透明、下は不透明")
		assert.Equal(t, [4]float64{fogWallHeight, fogWallHeight, 0, 0}, [4]float64{q.p[0].Y, q.p[1].Y, q.p[2].Y, q.p[3].Y})
		assert.InDelta(t, 39, math.Hypot(q.p[3].X-25.5, q.p[3].Z-25.5), 1e-9, "霧の端に立てる")
	}
	assert.Empty(t, sceneFog{}.collectWall(nil, projector), "霧が無ければ筒も無い")
}

func TestSceneFogCollectWall_カメラが筒の外なら奥側の板だけを立てる(t *testing.T) {
	t.Parallel()
	center := consts.Coord[consts.Tile]{X: 25, Y: 25}
	projector := render3d.NewProjector(gc.Camera{Pitch: gc.CameraDefaultPitch, Dist: gc.CameraDefaultDist}, center, 960, 720)
	fog := sceneFog{enabled: true, cx: 25.5, cz: 25.5, start: 2.1, end: 3}

	quads := fog.collectWall(nil, projector)

	require.NotEmpty(t, quads)
	assert.Less(t, len(quads), fogWallSegments, "手前の板は場面を隠すので積まない")
	for _, q := range quads {
		assert.True(t, projector.FacesCamera(q.p), "内側の面がカメラを向く板だけ")
	}
}

func TestSceneFogCollectWall_筒の内側に立つ板は筒より後に描く(t *testing.T) {
	t.Parallel()
	center := consts.Coord[consts.Tile]{X: 25, Y: 25}
	projector := render3d.NewProjector(gc.Camera{Pitch: gc.CameraDefaultPitch, Dist: gc.CameraDefaultDist}, center, 960, 720)
	fog := sceneFog{enabled: true, cx: 25.5, cz: 25.5, start: 8.4, end: 11}
	// 奥側の筒の1マス内側に、立て板を北向きに立てる
	board := r3quad{p: [4]render3d.Vec{
		render3d.At(25.05, render3d.BillboardHeight, 15.5), render3d.At(25.95, render3d.BillboardHeight, 15.5),
		render3d.At(25.95, 0, 15.5), render3d.At(25.05, 0, 15.5),
	}}
	quads := fog.collectWall([]r3quad{board}, projector)

	sortQuadsByDepth(quads, projector.Depth)

	far := -1
	boardAt := -1
	for i, q := range quads {
		if q.alpha != [4]float64{0, 0, 1, 1} {
			boardAt = i
			continue
		}
		mid := render3d.Scale(render3d.Add(q.p[2], q.p[3]), 0.5)
		if math.Abs(mid.X-25.5) < 0.5 && mid.Z < 25.5 {
			far = i
		}
	}
	require.NotEqual(t, -1, far, "前提: 立て板の真北に筒の板がある")
	assert.Greater(t, boardAt, far)
}
