package macroplan

import (
	"bytes"
	"image/png"
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/sebdah/goldie/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGolden_Macro は広域の表の3帯を、生物群系の色で描いた1枚の画像で固定する。広域の表の段を変えると、
// 海岸と山脈と生物群系の並びの変わり方がこの画像の差分で見える。macropng の出力と同じ描き方
func TestGolden_Macro(t *testing.T) {
	t.Parallel()

	img := Render(testutil.InitTestWorld(t).Resources.RawMaster, 12345, 3, 2, LayerBiome)
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	goldie.New(t, goldie.WithNameSuffix(".png")).Assert(t, t.Name(), buf.Bytes())
}

// TestGolden_MacroResource は TestGolden_Macro と同じ3帯を、資源の濃さの濃淡で描いた1枚の画像で固定する。実りと鉱脈の段や
// 生物群系の行の harvest を変えると、南の実りと北の鉱脈の濃さの並びの変わり方がこの画像の差分で見える
func TestGolden_MacroResource(t *testing.T) {
	t.Parallel()

	img := Render(testutil.InitTestWorld(t).Resources.RawMaster, 12345, 3, 2, LayerResource)
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	goldie.New(t, goldie.WithNameSuffix(".png")).Assert(t, t.Name(), buf.Bytes())
}

// TestGolden_MacroRegion は TestGolden_Macro と同じ3帯を、リージョンの行の色で描いた1枚の画像で固定する。危険度の段の範囲や
// 深さから危険度を出す式を変えると、墜落現場の行から北へ並ぶリージョンの境の動き方がこの画像の差分で見える
func TestGolden_MacroRegion(t *testing.T) {
	t.Parallel()

	img := Render(testutil.InitTestWorld(t).Resources.RawMaster, 12345, 3, 2, LayerRegion)
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	goldie.New(t, goldie.WithNameSuffix(".png")).Assert(t, t.Name(), buf.Bytes())
}

func TestElevationAt_帯0の南の端の行は海で候補の列の北の端の2行は陸(t *testing.T) {
	t.Parallel()

	lo, hi := macroCrashColumns()
	top := macroBandTop(0)
	for seed := range uint64(200) {
		for x := range macroCols {
			require.Negative(t, elevationAt(seed, plane.Coord[consts.Chunk]{X: x, Y: 0}), "seed %d x %d", seed, x)
		}
		for x := lo; x <= hi; x++ {
			for _, y := range []consts.Chunk{top, top + 1} {
				require.GreaterOrEqual(t, elevationAt(seed, plane.Coord[consts.Chunk]{X: x, Y: y}), 0.0, "seed %d x %d y %d", seed, x, y)
			}
		}
	}
}

func TestCrashSite_どのseedでも帯0の海岸で真北が陸のマスを選ぶ(t *testing.T) {
	t.Parallel()

	lo, hi := macroCrashColumns()
	land := func(seed uint64, x, y consts.Chunk) bool {
		return elevationAt(seed, plane.Coord[consts.Chunk]{X: x, Y: y}) >= 0
	}
	for seed := range uint64(50) {
		c := CrashSite(seed)
		assert.True(t, c.Y >= macroBandTop(0) && c.Y <= 0, "seed %d 帯0の行 %v", seed, c)
		assert.True(t, c.X >= lo && c.X <= hi, "seed %d 候補の列 %v", seed, c)
		assert.True(t, land(seed, c.X, c.Y), "seed %d 陸 %v", seed, c)
		assert.True(t, land(seed, c.X, c.Y-1), "seed %d 真北が陸 %v", seed, c)
		coast := !land(seed, c.X, c.Y+1) || !land(seed, c.X-1, c.Y) || !land(seed, c.X+1, c.Y)
		assert.True(t, coast, "seed %d 海に接する %v", seed, c)
	}
}

func TestMacroTemperature(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		depth     consts.Chunk
		elevation float64
		jitter    float64
		want      float64
	}{
		{name: "北の深さ0の海面は南の気温", want: 5, jitter: 0.5},
		{name: "3マス北で1度下がる", depth: 3, jitter: 0.5, want: 4},
		{name: "北の深さの寒さは上限で止まる", depth: 105, jitter: 0.5, want: -30},
		{name: "上限より北も同じ寒さ", depth: 500, jitter: 0.5, want: -30},
		{name: "1000m上がると6.5度下がる", elevation: 1000, jitter: 0.5, want: -1.5},
		{name: "海の深さは暖めない", elevation: -100, jitter: 0.5, want: 5},
		{name: "揺れの下の端で寒い側へ寄る", want: 2.5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.InDelta(t, tt.want, macroTemperature(tt.depth, tt.elevation, tt.jitter), 1e-9)
		})
	}
}

func TestMacroPrecipitation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		coast     float64
		elevation float64
		upwind    float64
		want      float64
	}{
		{name: "海岸の線の上は最も湿る", want: 1000},
		{name: "海の側も海岸の線の上と同じ", coast: -3, want: 1000},
		{name: "内陸の奥は内陸の降水になる", coast: 1000, want: 250},
		{name: "風上の山の高さの差の分だけ減る", elevation: 100, upwind: 1100, want: 600},
		{name: "風上が低ければ減らない", elevation: 500, upwind: 100, want: 1000},
		{name: "下限で止まる", upwind: 5000, want: 50},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.InDelta(t, tt.want, macroPrecipitation(tt.coast, tt.elevation, tt.upwind, 0.5), 1e-9)
		})
	}
}

func TestMacroOre(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		depth     consts.Chunk
		elevation float64
		lode      float64
		want      float64
	}{
		{name: "海は鉱脈を持たない", depth: 120, elevation: -1, lode: 1, want: 0},
		{name: "南の海岸は鉱脈を持たない", lode: 1, want: 0},
		{name: "北の深さだけで上限の6割に届く", depth: 120, lode: 1, want: 0.6},
		{name: "高さだけで上限の4割に届く", elevation: 2000, lode: 1, want: 0.4},
		{name: "北の深さと高さの上限を超えても1で止まる", depth: 240, elevation: 4000, lode: 1, want: 1},
		{name: "揺れを2乗して掛ける", depth: 120, elevation: 2000, lode: 0.5, want: 0.25},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.InDelta(t, tt.want, macroOre(tt.depth, tt.elevation, tt.lode), 1e-9)
		})
	}
}

func TestMacroCell_resource(t *testing.T) {
	t.Parallel()

	forest := &rawschema.Biome{Id: "forest", Harvest: 0.6}
	tests := []struct {
		name string
		cell macroCell
		want float64
	}{
		{name: "生物群系を持たないマスは実りを0とし鉱脈だけを数える", cell: macroCell{ore: 0.4}, want: 0.2},
		{name: "実りと鉱脈の和を2で割る", cell: macroCell{ore: 0.2, biome: forest}, want: 0.4},
		{name: "実りも鉱脈も最も濃ければ1", cell: macroCell{ore: 1, biome: &rawschema.Biome{Id: "rich", Harvest: 1}}, want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.InDelta(t, tt.want, tt.cell.resource(), 1e-9)
		})
	}
}

func TestBiomeOf(t *testing.T) {
	t.Parallel()

	biomes := []rawschema.Biome{
		{Id: "warm", MinTemp: new(0)},
		{Id: "cold", MaxTemp: new(0)},
		{Id: "alpine", MinElevation: new(1500)},
		{Id: "glacier", MinElevation: new(2500)},
	}
	tests := []struct {
		name      string
		elevation float64
		temp      float64
		want      rawschema.BiomeId
	}{
		{name: "気温の範囲で引く", elevation: 100, temp: 3, want: "warm"},
		{name: "上限ちょうどは次の行", elevation: 100, temp: 0, want: "warm"},
		{name: "下限に届く標高の行を範囲より先に引く", elevation: 1500, temp: 3, want: "alpine"},
		{name: "届く標高の行のうち下限の最も高い行を引く", elevation: 3000, temp: -40, want: "glacier"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := biomeOf(biomes, tt.elevation, tt.temp, 500)
			require.NotNil(t, got)
			assert.Equal(t, tt.want, got.Id)
		})
	}
}

func TestBiomeOf_表が空ならnil(t *testing.T) {
	t.Parallel()
	assert.Nil(t, biomeOf(nil, 0, 0, 0))
}

func TestVariantOf(t *testing.T) {
	t.Parallel()

	variants := []rawschema.BiomeVariant{
		{Id: "sparse", Biome: "forest", Weight: 1},
		{Id: "steppe", Biome: "grass", Weight: 5},
		{Id: "dense", Biome: "forest", Weight: 3},
	}
	tests := []struct {
		name  string
		biome rawschema.BiomeId
		roll  float64
		want  rawschema.BiomeVariantId
	}{
		{name: "重みの先頭の4分の1は1つ目", biome: "forest", roll: 0.2, want: "sparse"},
		{name: "残りの4分の3は重み3の行", biome: "forest", roll: 0.3, want: "dense"},
		{name: "ほかの大分類の行は引かない", biome: "grass", roll: 0.99, want: "steppe"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := variantOf(variants, tt.biome, tt.roll)
			require.NotNil(t, got)
			assert.Equal(t, tt.want, got.Id)
		})
	}
}

func TestVariantOf_違いの無い大分類ならnil(t *testing.T) {
	t.Parallel()
	variants := []rawschema.BiomeVariant{{Id: "dense", Biome: "forest", Weight: 1}}
	assert.Nil(t, variantOf(variants, "grass", 0.5))
}

func TestPlanMacroBand_実データで陸は生物群系と違いを持ち海はリージョンだけを持つ(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	seed := uint64(7)
	origin := CrashSite(seed)
	for _, k := range []int{0, 3} {
		band := planMacroBand(raws, seed, k, origin.Y)
		require.Len(t, band.cells, int(macroBandRows))
		for r, row := range band.cells {
			require.Len(t, row, int(macroCols))
			for x, cell := range row {
				if cell.isSea() {
					assert.Equal(t, macroCell{elevation: cell.elevation, temperature: cell.temperature, precipitation: cell.precipitation, region: cell.region}, cell, "band %d row %d col %d", k, r, x)
					continue
				}
				require.NotNil(t, cell.biome, "band %d row %d col %d", k, r, x)
				require.NotNil(t, cell.variant, "band %d row %d col %d", k, r, x)
				assert.Equal(t, cell.biome.Id, cell.variant.Biome)
			}
		}
	}
}

func TestPlanMacroBand_北の帯ほど平均の気温が低く鉱脈が濃く実りが薄い(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	seed := uint64(11)
	origin := CrashSite(seed)
	mean := func(k int) (temp, ore, harvest float64) {
		n := 0
		for _, row := range planMacroBand(raws, seed, k, origin.Y).cells {
			for _, cell := range row {
				if !cell.isSea() {
					temp += cell.temperature
					ore += cell.ore
					harvest += cell.harvest()
					n++
				}
			}
		}
		return temp / float64(n), ore / float64(n), harvest / float64(n)
	}
	t0, o0, h0 := mean(0)
	t2, o2, h2 := mean(2)
	assert.Greater(t, t0, t2)
	assert.Less(t, o0, o2)
	assert.Greater(t, h0, h2)
}

func TestPlanMacroBand_リージョンは行ごとにプレイ中と同じ危険度の段から引き東西で変わらない(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	seed := uint64(7)
	origin := CrashSite(seed)
	regions := raw.RegionsOf(raws, seed)
	seen := map[rawschema.RegionId]bool{}
	for k := range 3 {
		top := macroBandTop(k)
		for r, row := range planMacroBand(raws, seed, k, origin.Y).cells {
			want := regions.At(consts.DangerLevelForDepth(consts.NorthDepth(origin.Y, top+consts.Chunk(r))))
			require.NotNil(t, want)
			for x, cell := range row {
				require.Same(t, want, cell.region, "band %d row %d col %d", k, r, x)
			}
			seen[want.Id] = true
		}
	}
	assert.Greater(t, len(seen), 1, "3帯で危険度の段を2つ以上またぐ")
}
