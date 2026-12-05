package systems

import (
	"fmt"
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestWeatherAt は足元に降る粒の形を固定する。横の動きは TestWeatherAt_傾きは風速に比例する で確かめる
func TestWeatherAt(t *testing.T) {
	t.Parallel()

	type drawn struct {
		Fall  screenFall
		Flash gc.WeatherFlash
	}
	snow := drawn{Fall: screenFall{WeatherFall: gc.WeatherFall{Shape: rawschema.Flake, Count: 90, Speed: 1.2, Veil: 0}}}
	tests := []struct {
		name    string
		weather gc.WeatherKind
		shelter *rawschema.Shelter
		want    drawn
	}{
		{name: "屋外の雪は雪の粒が降る", weather: gc.WeatherSnow, want: snow},
		{name: "屋外の吹雪は幕もかける", weather: gc.WeatherBlizzard, want: drawn{Fall: screenFall{WeatherFall: gc.WeatherFall{Shape: rawschema.Flake, Count: 220, Speed: 3.5, Veil: 0.25}}}},
		{name: "屋外の雨は雨の筋が降る", weather: gc.WeatherRain, want: drawn{Fall: screenFall{WeatherFall: gc.WeatherFall{Shape: rawschema.Streak, Count: 70, Speed: 9, Veil: 0}}}},
		{name: "屋外の雷雨は斜めの筋と稲光", weather: gc.WeatherThunderstorm, want: drawn{Fall: screenFall{WeatherFall: gc.WeatherFall{Shape: rawschema.Streak, Count: 70, Speed: 14, Veil: 0}}, Flash: gc.WeatherFlash{Interval: 360, Strength: 0.6}}},
		{name: "屋外の寒波は何も降らない", weather: gc.WeatherColdSnap, want: drawn{}},
		{name: "屋外の晴れは何も降らない", weather: gc.WeatherClear, want: drawn{}},
		{name: "屋内の雷雨は何も描かない", weather: gc.WeatherThunderstorm, shelter: new(rawschema.Indoor), want: drawn{}},
		{name: "半屋外の雪は何も降らない", weather: gc.WeatherSnow, shelter: new(rawschema.Partial), want: drawn{}},
		{name: "屋外と書いたマスの雪は雪の粒が降る", weather: gc.WeatherSnow, shelter: new(rawschema.Outdoor), want: snow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			at := consts.Coord[consts.Tile]{X: 5, Y: 5}
			_, err := lifecycle.SpawnPlayer(world, at, "ash")
			require.NoError(t, err)
			query.EnsureSeamlessBand(world)
			if tt.shelter != nil {
				tile := world.ECS.NewEntity()
				world.Components.GridElement.Add(tile, &gc.GridElement{Coord: at})
				world.Components.TileEnvironment.Add(tile, &gc.TileEnvironment{Shelter: *tt.shelter})
			}
			query.GetWeather(world).Current = tt.weather

			fall, flash := weatherAt(world)
			fall.Drift = 0
			assert.Equal(t, tt.want, drawn{Fall: fall, Flash: flash})
		})
	}
}

// TestWeatherAt_傾きは風速に比例する は、粒の横の動きを落ちる速さで割った傾きが、
// 天候の風速に fallSlopePerWindSpeed を掛けた値になることを固定する。雨 6、雷雨 10、雪 4、吹雪 14 m/s の順に傾く
func TestWeatherAt_傾きは風速に比例する(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		weather   gc.WeatherKind
		wantSlope float64
	}{
		{"雨", gc.WeatherRain, 0.24},
		{"雷雨", gc.WeatherThunderstorm, 0.4},
		{"雪", gc.WeatherSnow, 0.16},
		{"吹雪", gc.WeatherBlizzard, 0.56},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
			require.NoError(t, err)
			query.EnsureSeamlessBand(world)
			query.GetWeather(world).Current = tt.weather

			fall, _ := weatherAt(world)
			assert.InDelta(t, tt.wantSlope, fall.Drift/fall.Speed, 1e-9)
		})
	}
}

func TestWeatherAt_遺跡の中は何も描かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	query.GetWeather(world).Current = gc.WeatherThunderstorm

	fall, flash := weatherAt(world)
	assert.Equal(t, screenFall{}, fall)
	assert.Equal(t, gc.WeatherFlash{}, flash)
}

func TestWeatherAt_プレイヤーがいなければ何も描かない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.EnsureSeamlessBand(world)
	query.GetWeather(world).Current = gc.WeatherSnow

	fall, flash := weatherAt(world)
	assert.Equal(t, screenFall{}, fall)
	assert.Equal(t, gc.WeatherFlash{}, flash)
}

func TestFallPosition_進んだ分を画面で巻き戻す(t *testing.T) {
	t.Parallel()
	f := screenFall{WeatherFall: gc.WeatherFall{Speed: 10}, Drift: -4}
	x0, y0, scale := fallPosition(3, 0, f, 100, 50)
	x, y, gotScale := fallPosition(3, 20, f, 100, 50)

	assert.Equal(t, scale, gotScale)
	assert.InDelta(t, wrap(x0-4*scale*20, 100), x, 1e-9)
	assert.InDelta(t, wrap(y0+10*scale*20, 50), y, 1e-9)
}

func TestFlashAmount_区切りごとに1度強く光りもう1度弱く光る(t *testing.T) {
	t.Parallel()
	f := gc.WeatherFlash{Interval: 360, Strength: 0.6}

	var lit []float64
	for frame := range 2 * f.Interval {
		if a := flashAmount(f, frame); a > 0 {
			lit = append(lit, a)
		}
	}
	assert.Equal(t, []float64{0.6, 0.6, 0.6, 0.3, 0.3, 0.3, 0.6, 0.6, 0.6, 0.3, 0.3, 0.3}, lit)
}

func TestFlashAmount_稲光の無い天候は光らない(t *testing.T) {
	t.Parallel()
	for frame := range 1000 {
		require.Zero(t, flashAmount(gc.WeatherFlash{}, frame))
	}
}

func TestSnapPixel(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []float64{0, 2, 4, 4}, []float64{snapPixel(1.9), snapPixel(2), snapPixel(4.1), snapPixel(5.99)})
}

func TestWrap(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []float64{3, 7, 0, 0}, []float64{wrap(13, 10), wrap(-3, 10), wrap(20, 10), wrap(-1e-20, 10)})
}

func TestAppendWeatherQuads(t *testing.T) {
	t.Parallel()

	t.Run("降る粒も幕も無ければ何も積まない", func(t *testing.T) {
		t.Parallel()
		assert.Empty(t, appendWeatherQuads(nil, screenFall{}, 0, 0, [3]float64{1, 1, 1}, 100, 50))
	})

	t.Run("幕だけなら画面全体の白い四角を1枚積む", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, []weatherQuad{{0, 0, 100, 50, [4]float32{0.5, 0.25, 1, 0.5}}},
			appendWeatherQuads(nil, screenFall{WeatherFall: gc.WeatherFall{Veil: 0.5}}, 0, 0, [3]float64{0.5, 0.25, 1}, 100, 50))
	})

	t.Run("稲光は暗い夜でも明るさを掛けない白い四角を幕の上に積む", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, []weatherQuad{
			{0, 0, 100, 50, [4]float32{0.35, 0.35, 0.35, 0.25}},
			{0, 0, 100, 50, [4]float32{1, 1, 1, 0.6}},
		}, appendWeatherQuads(nil, screenFall{WeatherFall: gc.WeatherFall{Veil: 0.25}}, 0.6, 0, [3]float64{0.35, 0.35, 0.35}, 100, 50))
	})

	t.Run("雪は格子に揃えた粒と右下の影を積む", func(t *testing.T) {
		t.Parallel()
		f := screenFall{WeatherFall: gc.WeatherFall{Shape: rawschema.Flake, Count: 1, Speed: 1}, Drift: 1}
		x, y, k := fallPosition(0, 8, f, 100, 50)
		size := fallPixel
		if k > nearFallScale {
			size *= 2
		}
		x, y = snapPixel(x), snapPixel(y)
		assert.Equal(t, []weatherQuad{
			{x + fallPixel, y + fallPixel, size, size, flakeShadowColor},
			{x, y, size, size, flakeColor},
		}, appendWeatherQuads(nil, f, 0, 8, [3]float64{1, 1, 1}, 100, 50))
	})

	t.Run("真っすぐ降る雨は格子の四角を縦に並べ右の縁を先に敷く", func(t *testing.T) {
		t.Parallel()
		f := screenFall{WeatherFall: gc.WeatherFall{Shape: rawschema.Streak, Count: 1, Speed: 10}, Drift: 0}
		x, y, k := fallPosition(0, 0, f, 100, 50)
		n := int(10 * k * streakFrames / fallPixel)
		want := make([]weatherQuad, 0, 2*n)
		for j := range n {
			want = append(want, weatherQuad{snapPixel(x) + fallPixel, snapPixel(y - 10*k*streakFrames*float64(j)/float64(n)), fallPixel, fallPixel, streakShadowColor})
		}
		for j := range n {
			want = append(want, weatherQuad{snapPixel(x), snapPixel(y - 10*k*streakFrames*float64(j)/float64(n)), fallPixel, fallPixel, streakColor})
		}
		assert.Equal(t, want, appendWeatherQuads(nil, f, 0, 0, [3]float64{1, 1, 1}, 100, 50))
	})

	for _, drift := range []float64{4, -4} {
		t.Run(fmt.Sprintf("斜めの雨は縁を筋より前に積み筋のマスに縁を重ねない drift=%v", drift), func(t *testing.T) {
			t.Parallel()
			f := screenFall{WeatherFall: gc.WeatherFall{Shape: rawschema.Streak, Count: 1, Speed: 14}, Drift: drift}
			sideBySide := false
			for frame := 0; frame < 400; frame += fallStepFrames {
				var shadows, streaks [][2]float64
				for _, q := range appendWeatherQuads(nil, f, 0, frame, [3]float64{1, 1, 1}, 100, 50) {
					switch q.c {
					case streakShadowColor:
						require.Empty(t, streaks, "frame=%d 縁は筋より前に積む", frame)
						shadows = append(shadows, [2]float64{q.x, q.y})
					case streakColor:
						streaks = append(streaks, [2]float64{q.x, q.y})
					}
				}
				var overlaps [][2]float64
				for i, s := range streaks {
					if slices.Contains(streaks[:i], s) || slices.Contains(shadows, s) {
						overlaps = append(overlaps, s)
					}
				}
				assert.Empty(t, overlaps, "frame=%d", frame)
				sideBySide = sideBySide || len(shadows) < len(streaks)
			}
			assert.True(t, sideBySide, "同じ行に2マス並び、縁を積まない段がどこかの frame で起きる")
		})
	}
}

func TestBoltAndStep(t *testing.T) {
	t.Parallel()
	flash := gc.WeatherFlash{Interval: 360, Strength: 0.6}
	start := int(splitmix64(0) % uint64(flash.Interval-flickerTo))

	t.Run("動かさない時は粒を止め稲光も光らせない", func(t *testing.T) {
		t.Parallel()
		bolt, step := boltAndStep(false, start, flash)
		assert.Equal(t, []float64{0, 0}, []float64{bolt, float64(step)})
	})

	t.Run("動かす時は tick で光り粒をコマ送りに進める", func(t *testing.T) {
		t.Parallel()
		bolt, step := boltAndStep(true, start, flash)
		assert.Equal(t, []float64{0.6, float64(start - start%fallStepFrames)}, []float64{bolt, float64(step)})
	})
}

func TestAppendQuad(t *testing.T) {
	t.Parallel()
	c := [4]float32{1, 0.5, 0.25, 1}
	verts, inds := appendQuad(make([]ebiten.Vertex, 4), nil, weatherQuad{1, 2, 3, 4, c})

	v := func(x, y float32) ebiten.Vertex {
		return ebiten.Vertex{DstX: x, DstY: y, SrcX: 0.5, SrcY: 0.5, ColorR: 1, ColorG: 0.5, ColorB: 0.25, ColorA: 1}
	}
	assert.Equal(t, []ebiten.Vertex{v(1, 2), v(4, 2), v(4, 6), v(1, 6)}, verts[4:])
	assert.Equal(t, []uint16{4, 5, 6, 4, 6, 7}, inds)
}

func TestWeatherLight(t *testing.T) {
	t.Parallel()

	t.Run("昼は日照と環境光の色をそのまま掛ける", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		gt := query.GetGameTime(world)
		gt.TotalTurns = 625
		defs := world.Resources.CalendarDefs
		want := scaleCol(overworldAmbientColor(defs, gt), overworldDaylight(defs, gt))
		require.Greater(t, want[0], minFallLight, "昼の明るさは下限より明るい")
		assert.Equal(t, want, weatherLight(world))
	})

	t.Run("真夜中は下限まで明るくする", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		query.GetGameTime(world).TotalTurns = 1375
		assert.Equal(t, [3]float64{minFallLight, minFallLight, minFallLight}, weatherLight(world))
	})
}

func TestLit(t *testing.T) {
	t.Parallel()
	assert.Equal(t, [4]float32{0.5, 0.25, 0.1, 0.8}, lit([4]float32{1, 0.5, 0.2, 0.8}, [3]float64{0.5, 0.5, 0.5}))
}

func TestWeatherScreenSystem_Draw(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, consts.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)
	query.EnsureSeamlessBand(world)
	query.GetWeather(world).Current = gc.WeatherThunderstorm
	// 1回の DrawTriangles に収まらない数の四角を積み、分けて描く
	world.Resources.WeatherDefs.Kinds[gc.WeatherThunderstorm].Fall = gc.WeatherFall{Shape: rawschema.Streak, Count: 2000, Speed: 50}
	sys := &WeatherScreenSystem{}

	require.NoError(t, sys.Draw(world, ebiten.NewImage(320, 240)))

	assert.Greater(t, 4*len(sys.quads), maxVertsPerBatch)
	// 1回に積めるのは maxVertsPerBatch に収まる四角の数まで。最後の回に残った分だけが頂点に残る
	assert.Len(t, sys.verts, 4*(len(sys.quads)%(maxVertsPerBatch/4)))
}

func TestWeatherScreenSystem_Draw_何も描かない時は四角を組まない(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	sys := &WeatherScreenSystem{}

	require.NoError(t, sys.Draw(world, ebiten.NewImage(32, 32)))

	assert.Empty(t, sys.quads)
}
