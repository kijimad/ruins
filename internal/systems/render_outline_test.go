package systems

import (
	"image"
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/stretchr/testify/assert"
)

func TestAppendOutline(t *testing.T) {
	t.Parallel()
	src := image.Rect(32, 0, 64, 32)
	d := spriteDraw{src: src, geo: fitTile(src, plane.Coord[consts.Tile]{X: 2, Y: 3}), tint: [3]float64{0.5, 0.4, 0.3}, alpha: 1, layer: drawLayerStanding}

	t.Run("形の面を上下左右へ1画素ずらし外枠の段に元の乗算色で積む", func(t *testing.T) {
		t.Parallel()
		silhouette := whitePixel()
		draws := appendOutline(nil, d, silhouette)
		out := make([][4]any, 0, len(draws))
		for _, s := range draws {
			x, y := s.geo.Apply(0, 0)
			out = append(out, [4]any{s.atlas == silhouette, s.src, [2]float64{x, y}, [2]any{s.layer, s.tint}})
		}
		attrs := [2]any{drawLayerOutline, d.tint}
		assert.Equal(t, [][4]any{
			{true, src, [2]float64{2 - 1.0/32, 3}, attrs},
			{true, src, [2]float64{2 + 1.0/32, 3}, attrs},
			{true, src, [2]float64{2, 3 - 1.0/32}, attrs},
			{true, src, [2]float64{2, 3 + 1.0/32}, attrs},
		}, out)
	})
	t.Run("形の面が無ければ積まない", func(t *testing.T) {
		t.Parallel()
		assert.Equal(t, []spriteDraw{d}, appendOutline([]spriteDraw{d}, d, nil))
	})
}
