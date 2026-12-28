package overworld

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
)

func TestRoadWidth(t *testing.T) {
	t.Parallel()

	raws := rawschema.Raws{Roads: &[]rawschema.Road{{Id: "lane", Width: 2}, {Id: "trunk", Width: 4}}}
	tests := []struct {
		name string
		raws rawschema.Raws
		id   rawschema.RoadId
		want int
	}{
		{name: "行のある道の種類は幅を返す", raws: raws, id: "trunk", want: 4},
		{name: "行の無い道の種類は0を返す", raws: raws, id: "missing", want: 0},
		{name: "道の表を省いた raw は0を返す", raws: rawschema.Raws{}, id: "trunk", want: 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, roadWidth(tt.raws, tt.id))
		})
	}
}

func TestRoadAt_道の網を省いたrawではどこも道にならない(t *testing.T) {
	t.Parallel()

	ports, ok := roadAt(rawschema.Raws{}, 1, plane.Coord[consts.Chunk]{X: 3, Y: -2}, 15, 0, gc.WideAreaParams{})
	assert.False(t, ok)
	assert.Nil(t, ports)
}
