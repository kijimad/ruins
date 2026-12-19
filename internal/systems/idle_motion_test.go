package systems

import (
	"image"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIdleOffset(t *testing.T) {
	t.Parallel()
	breathe := gc.IdleMotion{Period: 120, Wave: rawschema.IdleWaveSmooth, Sink: 2}
	vibrate := gc.IdleMotion{Period: 6, Wave: rawschema.IdleWaveStep, ShiftX: 2, ShiftY: 1}

	t.Run("なめらかな波は満ち引きし半周で最大の幅に届く", func(t *testing.T) {
		t.Parallel()
		ticks := []int64{0, 10, 30, 60, 90, 110, 120, -60}
		got := make([][3]int, 0, len(ticks))
		for _, tick := range ticks {
			dx, dy, sink := idleOffset(breathe, tick)
			got = append(got, [3]int{dx, dy, sink})
		}
		assert.Equal(t, [][3]int{{0, 0, 0}, {0, 0, 0}, {0, 0, 1}, {0, 0, 2}, {0, 0, 1}, {0, 0, 0}, {0, 0, 0}, {0, 0, 2}}, got)
	})
	t.Run("段の波は周期の前半を0、後半を最大の幅にする", func(t *testing.T) {
		t.Parallel()
		got := make([][3]int, 0, 7)
		for tick := range int64(7) {
			dx, dy, sink := idleOffset(vibrate, tick)
			got = append(got, [3]int{dx, dy, sink})
		}
		assert.Equal(t, [][3]int{{0, 0, 0}, {0, 0, 0}, {0, 0, 0}, {2, 1, 0}, {2, 1, 0}, {2, 1, 0}, {0, 0, 0}}, got)
	})
}

func TestAppendIdle(t *testing.T) {
	t.Parallel()
	src := image.Rect(32, 0, 64, 32)
	d := spriteDraw{src: src, geo: fitTile(src, plane.Coord[consts.Tile]{X: 2, Y: 3}), alpha: 1}
	// placed は描く物ごとに、絵の矩形と、絵の北西と南東の角が来るタイル座標を返す
	placed := func(draws []spriteDraw) [][3]any {
		out := make([][3]any, 0, len(draws))
		for _, s := range draws {
			x0, y0 := s.geo.Apply(0, 0)
			x1, y1 := s.geo.Apply(float64(s.src.Dx()), float64(s.src.Dy()))
			out = append(out, [3]any{s.src, [2]float64{x0, y0}, [2]float64{x1, y1}})
		}
		return out
	}

	t.Run("ずらしは絵の画素の整数で掛ける", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, [][3]any{
			{src, [2]float64{2 + 2.0/32, 3 - 1.0/32}, [2]float64{3 + 2.0/32, 4 - 1.0/32}},
		}, placed(appendIdle(nil, d, 2, 1, 0)))
	})
	t.Run("沈みは中ほどより上に継ぎ目を等間隔に置き上の帯ほど多く下げ足元を動かさない", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, [][3]any{
			{image.Rect(32, 0, 64, 8), [2]float64{2, 3 + 2.0/32}, [2]float64{3, 3 + 10.0/32}},
			{image.Rect(32, 9, 64, 16), [2]float64{2, 3 + 10.0/32}, [2]float64{3, 3 + 17.0/32}},
			{image.Rect(32, 17, 64, 32), [2]float64{2, 3 + 17.0/32}, [2]float64{3, 4}},
		}, placed(appendIdle(nil, d, 0, 0, 2)))
	})
}

func TestAppendMoving(t *testing.T) {
	t.Parallel()
	src := image.Rect(0, 0, 32, 32)
	d := spriteDraw{src: src, geo: fitTile(src, plane.Coord[consts.Tile]{X: 1, Y: 1}), alpha: 1}

	t.Run("アニメーションを止める設定では揺らさない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		world.Resources.Config.DisableAnimation = true
		slime, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "slime")
		require.NoError(t, err)
		assert.Equal(t, []spriteDraw{d}, appendMoving(world, nil, slime, d, 0))
	})
	t.Run("生きた物はIDで位相をずらした回数で揺らす", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		world.Resources.Config.DisableAnimation = false
		slime, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "slime")
		require.NoError(t, err)
		// slime の breathe は120フレームで1周する。位相を足して60になる回数は、沈みが最大の2画素になる
		now := 60 - int64(slime.ID())*idlePhaseStep
		draws := appendMoving(world, nil, slime, d, now)
		out := make([][3]any, 0, len(draws))
		for _, s := range draws {
			x0, y0 := s.geo.Apply(0, 0)
			x1, y1 := s.geo.Apply(float64(s.src.Dx()), float64(s.src.Dy()))
			out = append(out, [3]any{s.src, [2]float64{x0, y0}, [2]float64{x1, y1}})
		}
		assert.Equal(t, [][3]any{
			{image.Rect(0, 0, 32, 8), [2]float64{1, 1 + 2.0/32}, [2]float64{2, 1 + 10.0/32}},
			{image.Rect(0, 9, 32, 16), [2]float64{1, 1 + 10.0/32}, [2]float64{2, 1 + 17.0/32}},
			{image.Rect(0, 17, 32, 32), [2]float64{1, 1 + 17.0/32}, [2]float64{2, 2}},
		}, out)
	})
	t.Run("死んだ物は揺らさない", func(t *testing.T) {
		t.Parallel()
		world := testutil.InitTestWorld(t)
		world.Resources.Config.DisableAnimation = false
		slime, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "slime")
		require.NoError(t, err)
		world.Components.Dead.Add(slime, &gc.Dead{})
		assert.Equal(t, []spriteDraw{d}, appendMoving(world, nil, slime, d, 0))
	})
}
