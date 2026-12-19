package systems

import (
	"image"
	"math"
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/stretchr/testify/assert"
)

func TestInsetConnections_隣の壁につながる(t *testing.T) {
	t.Parallel()

	walls := map[plane.Coord[consts.Tile]]bool{{X: 24, Y: 25}: true, {X: 25, Y: 26}: true}
	assert.Equal(t, connections{south: true, west: true}, insetConnections(walls, plane.Coord[consts.Tile]{X: 25, Y: 25}))
}

func TestLinkedSpans(t *testing.T) {
	t.Parallel()

	c := plane.Coord[consts.Tile]{X: 5, Y: 5}
	tests := []struct {
		name      string
		neighbors []consts.Cardinal
		want      []linkedSpan
	}{
		{name: "隣が無ければ東西に渡す", want: []linkedSpan{{from: 0, to: 1}}},
		{name: "東西の並びは東西に渡す", neighbors: []consts.Cardinal{consts.East, consts.West}, want: []linkedSpan{{from: 0, to: 1}}},
		{name: "並びの端も端から端まで渡す", neighbors: []consts.Cardinal{consts.East}, want: []linkedSpan{{from: 0, to: 1}}},
		{name: "南北の並びは南北に渡す", neighbors: []consts.Cardinal{consts.North}, want: []linkedSpan{{northSouth: true, from: 0, to: 1}}},
		{name: "角は隣のある2方向へだけ伸ばす", neighbors: []consts.Cardinal{consts.East, consts.South}, want: []linkedSpan{{from: 0.5, to: 1}, {northSouth: true, from: 0.5, to: 1}}},
		{name: "T字は隣のある3方向へ伸ばす", neighbors: []consts.Cardinal{consts.East, consts.West, consts.North}, want: []linkedSpan{{from: 0, to: 0.5}, {from: 0.5, to: 1}, {northSouth: true, from: 0, to: 0.5}}},
		{name: "十字は4方向へ伸ばす", neighbors: []consts.Cardinal{consts.East, consts.West, consts.North, consts.South}, want: []linkedSpan{{from: 0, to: 0.5}, {from: 0.5, to: 1}, {northSouth: true, from: 0, to: 0.5}, {northSouth: true, from: 0.5, to: 1}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			linked := map[plane.Coord[consts.Tile]]bool{c: true}
			for _, d := range tt.neighbors {
				linked[c.Add(d.Delta())] = true
			}
			assert.Equal(t, tt.want, linkedSpans(c, func(n plane.Coord[consts.Tile]) bool { return linked[n] }))
		})
	}
}

func TestOpenInsetGeoM_開いた扉は開口部と直角の細い板にして蝶番の壁の脇へ寄せる(t *testing.T) {
	t.Parallel()

	c := plane.Coord[consts.Tile]{X: 5, Y: 5}
	near, far := openInsetGap, openInsetGap+insetThickness
	tests := []struct {
		name                   string
		conn                   connections
		minX, maxX, minY, maxY float64
	}{
		{"東西の壁は西の脇", connections{west: true, east: true}, near, far, 0, 1},
		{"東の壁だけなら東の脇", connections{east: true}, 1 - far, 1 - near, 0, 1},
		{"壁が無ければ西の脇", connections{}, near, far, 0, 1},
		{"南北の壁は北の脇", connections{north: true, south: true}, 0, 1, near, far},
		{"南の壁だけなら南の脇", connections{south: true}, 0, 1, 1 - far, 1 - near},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			g := openInsetGeoM(32, 32, c, tt.conn)
			x0, y0 := g.Apply(0, 0)
			x1, y1 := g.Apply(32, 32)
			got := []float64{math.Min(x0, x1), math.Max(x0, x1), math.Min(y0, y1), math.Max(y0, y1)}
			want := []float64{float64(c.X) + tt.minX, float64(c.X) + tt.maxX, float64(c.Y) + tt.minY, float64(c.Y) + tt.maxY}
			assert.InDeltaSlice(t, want, got, 1e-9)
		})
	}
}

func TestLinkedSpanSprite_絵の割合を切り出して板の範囲へ写す(t *testing.T) {
	t.Parallel()

	b := image.Rect(64, 32, 96, 64)
	c := plane.Coord[consts.Tile]{X: 5, Y: 5}
	tests := []struct {
		name                   string
		span                   linkedSpan
		sub                    image.Rectangle
		minX, maxX, minY, maxY float64
	}{
		{"東西に渡す板は絵の全幅をマスの全幅へ", linkedSpan{from: 0, to: 1}, b, 5, 6, 5, 6},
		{"東へ伸ばす半分の板は絵の右半分を東半分へ", linkedSpan{from: 0.5, to: 1}, image.Rect(80, 32, 96, 64), 5.5, 6, 5, 6},
		{"南へ伸ばす半分の板は絵を回して南半分へ", linkedSpan{northSouth: true, from: 0.5, to: 1}, image.Rect(80, 32, 96, 64), 5, 6, 5.5, 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sub, g := linkedSpanSprite(b, c, tt.span)
			x0, y0 := g.Apply(0, 0)
			x1, y1 := g.Apply(float64(sub.Dx()), float64(sub.Dy()))
			got := []float64{math.Min(x0, x1), math.Max(x0, x1), math.Min(y0, y1), math.Max(y0, y1)}
			assert.Equal(t, tt.sub, sub)
			assert.InDeltaSlice(t, []float64{tt.minX, tt.maxX, tt.minY, tt.maxY}, got, 1e-9)
		})
	}
}
