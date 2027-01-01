package macroplan

import (
	"image/color"
	"testing"

	"github.com/kijimaD/ruins/internal/colors"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
)

func TestCellColor(t *testing.T) {
	t.Parallel()

	forest := &rawschema.Biome{Id: "forest", Color: "green3", Harvest: 1}
	tests := []struct {
		name  string
		cell  macroCell
		layer Layer
		want  color.Color
	}{
		{name: "生物群系を持たないマスは塗り分けによらず海の色", cell: macroCell{ore: 1}, layer: LayerResource, want: colors.Blue3},
		{name: "生物群系の塗り分けは行の色", cell: macroCell{biome: forest}, layer: LayerBiome, want: colors.Green3},
		{name: "資源が0なら暗い側の色", cell: macroCell{biome: &rawschema.Biome{Id: "ice", Color: "white"}}, layer: LayerResource, want: colors.Gray1},
		{name: "資源が1なら明るい側の色", cell: macroCell{ore: 1, biome: forest}, layer: LayerResource, want: colors.White},
		{name: "リージョンの塗り分けは行の色", cell: macroCell{biome: forest, region: &rawschema.Region{Id: "outskirts", Color: "amber3"}}, layer: LayerRegion, want: colors.Amber3},
		{name: "海のマスはリージョンの塗り分けでも海の色", cell: macroCell{region: &rawschema.Region{Id: "outskirts", Color: "amber3"}}, layer: LayerRegion, want: colors.Blue3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, cellColor(tt.cell, tt.layer))
		})
	}
}
