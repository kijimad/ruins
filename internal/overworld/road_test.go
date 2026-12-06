package overworld

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/stretchr/testify/assert"
)

// TestRoadCrossings_曲がり角は両方の帯の位置を持つ は、南北の辺と東西の辺が曲がり角で重なるとき、
// 重なるマスだけが両方の帯を横切る位置を持ち、ほかのマスは片方の位置だけを持つことを固定する
func TestRoadCrossings_曲がり角は両方の帯の位置を持つ(t *testing.T) {
	t.Parallel()

	segs := []roadSeg{
		span(orientVertical, 10, 0, 12),
		span(orientHorizontal, 12, 10, 20),
	}
	got := roadCrossings(segs, 10)
	at := func(x, y consts.Tile) streetCross { return got[consts.Coord[consts.Tile]{X: x, Y: y}] }

	assert.Equal(t, map[string]streetCross{
		"南北の帯の西の端":     {acrossEW: -1, acrossNS: 0},
		"南北の帯の東の端":     {acrossEW: -1, acrossNS: 9},
		"曲がり角の中心":      {acrossEW: 5, acrossNS: 5},
		"曲がり角の北の端":     {acrossEW: 0, acrossNS: 5},
		"東西の帯だけの所の南の端": {acrossEW: 9, acrossNS: -1},
	}, map[string]streetCross{
		"南北の帯の西の端":     at(5, 0),
		"南北の帯の東の端":     at(14, 0),
		"曲がり角の中心":      at(10, 12),
		"曲がり角の北の端":     at(10, 7),
		"東西の帯だけの所の南の端": at(20, 16),
	})
}
