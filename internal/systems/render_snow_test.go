package systems

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSnowLayer_道は行の解けやすさの分だけ薄く積もる(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	query.GetGameTime(world).TotalTurns = gc.StartTurnAt(gc.SeasonStartDay(gc.SeasonWinter), gc.TimeDay)
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	query.EnsureSeamlessBand(world)
	row, err := raw.GetTile(world.Resources.RawMaster, consts.TileNameRoad)
	require.NoError(t, err)
	require.NotNil(t, row.SnowMeltPercent, "前提: 道の行が解けやすさを持つ")
	tile, err := lifecycle.SpawnTile(world, consts.TileNameRoad, 3, 3, nil)
	require.NoError(t, err)

	layer := newSnowLayer(world)
	assert.InDelta(t, float64(100-*row.SnowMeltPercent)/100, layer.amount(world, tile, plane.Coord[consts.Tile]{X: 3, Y: 3}), 1e-9)
}

func TestSnowLayer_水面には積もらない(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	query.GetGameTime(world).TotalTurns = gc.StartTurnAt(gc.SeasonStartDay(gc.SeasonWinter), gc.TimeDay)
	query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
	query.EnsureSeamlessBand(world)
	layer := newSnowLayer(world)

	names := []string{"water_shallow", "water_deep"}
	amounts := make([]float64, 0, len(names))
	for i, name := range names {
		x := consts.Tile(3 + i)
		tile, err := lifecycle.SpawnTile(world, rawschema.TileId(name), x, 3, nil)
		require.NoError(t, err)
		amounts = append(amounts, layer.amount(world, tile, plane.Coord[consts.Tile]{X: x, Y: 3}))
	}
	assert.Equal(t, []float64{0, 0}, amounts)
}

func TestSnowLayer_屋根の無い通れる地面にだけ量を重ねる(t *testing.T) {
	t.Parallel()

	winter := gc.StartTurnAt(gc.SeasonStartDay(gc.SeasonWinter), gc.TimeDay)
	tests := []struct {
		name    string
		turns   consts.Turn
		tile    string
		shelter *rawschema.Shelter
		melt    int
		want    float64
	}{
		{"冬の屋外の土は全面に積もる", winter, consts.TileNameDirt, nil, 0, 1},
		{"冬の屋外でも解けやすさの分だけ薄く積もる", winter, consts.TileNameDirt, nil, 75, 0.25},
		{"冬でも屋内の床には積もらない", winter, "floor_tile", nil, 0, 0},
		{"冬でも通れない壁には積もらない", winter, "dwall", nil, 0, 0},
		{"冬でも屋根のある半屋外には積もらない", winter, consts.TileNameDirt, new(rawschema.Partial), 0, 0},
		{"春は積もらない", 0, consts.TileNameDirt, nil, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			query.GetGameTime(world).TotalTurns = tt.turns
			query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
			query.EnsureSeamlessBand(world)
			tile, err := lifecycle.SpawnTile(world, rawschema.TileId(tt.tile), 3, 3, nil)
			require.NoError(t, err)
			if tt.shelter != nil {
				world.Components.TileEnvironment.Get(tile).Shelter = *tt.shelter
			}
			world.Components.TileEnvironment.Get(tile).SnowMeltPercent = tt.melt

			layer := newSnowLayer(world)
			assert.InDelta(t, tt.want, layer.amount(world, tile, plane.Coord[consts.Tile]{X: 3, Y: 3}), 1e-9)
		})
	}
}

func TestSnowLayerAdd_日中の底上げを越えない色で積もる量の不透明度で重ねる(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		tint [3]float64
		want []float64
	}{
		{"底上げされた色は最大の成分で割る", [3]float64{1.3, 1.1, 0.8}, []float64{1, 1.1 / 1.3, 0.8 / 1.3}},
		{"最大の成分がちょうど1の色はそのまま重ねる", [3]float64{1, 0.9, 0.7}, []float64{1, 0.9, 0.7}},
		{"夜の暗い色はそのまま重ねる", [3]float64{0.6, 0.5, 0.4}, []float64{0.6, 0.5, 0.4}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			query.GetGameTime(world).TotalTurns = gc.StartTurnAt(gc.SeasonStartDay(gc.SeasonWinter), gc.TimeDay)
			query.GetDungeon(world).CurrentStage = gc.NewOverworldStage()
			query.EnsureSeamlessBand(world)
			tile, err := lifecycle.SpawnTile(world, consts.TileNameDirt, 3, 3, nil)
			require.NoError(t, err)
			world.Components.TileEnvironment.Get(tile).SnowMeltPercent = 75
			layer := &snowLayer{atlas: ebiten.NewImage(32, 32), src: image.Rect(0, 0, 32, 32), fractions: map[consts.Tile]float64{}}

			draws := layer.add(nil, world, tile, plane.Coord[consts.Tile]{X: 3, Y: 3}, tt.tint, false)

			require.Len(t, draws, 1)
			assert.InDeltaSlice(t, tt.want, draws[0].tint[:], 1e-9)
			assert.Equal(t, []any{0.25, drawLayerGround, rawschema.SpriteDepthSnow.Rank(), fitRect(32, 32, 3, 3, 1, 1)},
				[]any{draws[0].alpha, draws[0].layer, draws[0].depth, draws[0].geo})
		})
	}
}
