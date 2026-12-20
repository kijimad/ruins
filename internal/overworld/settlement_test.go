package overworld

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/maptemplate"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSettlementFeature_集落のチャンクに施設を置く(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	chunkW, chunkH, cols, _ := dungeon.DungeonOverworld.BandShape()
	for _, id := range []rawschema.SettlementId{"dwelling"} {
		t.Run(string(id), func(t *testing.T) {
			t.Parallel()
			var seed uint64
			var c plane.Coord[consts.Chunk]
		search:
			for s := uint64(1); s < 500; s++ {
				for y := range consts.Chunk(30) {
					for x := range cols {
						cc := plane.Coord[consts.Chunk]{X: x, Y: y}
						if chunkTypeAt(raws, s, cc, cols, 0, DefaultGenParams(raws).WideArea) == chunkSettlement && settlementAt(raws, s, cc, DefaultGenParams(raws).WideArea).Id == id {
							seed, c = s, cc
							break search
						}
					}
				}
			}
			require.NotZero(t, seed, "前提: 集落のチャンクが見つかる")

			world := testutil.InitTestWorld(t)
			for y := range chunkH {
				for x := range chunkW {
					_, err := lifecycle.SpawnTile(world, "dirt_tundra", x, y, new(15))
					require.NoError(t, err)
				}
			}
			g := chunkGeom{offsetX: 0, offsetY: 0, chunkW: chunkW, chunkH: chunkH, tiles: &tileIndex{world: world, loX: 0, hiX: chunkW}}
			require.NoError(t, settlementFeature{}.place(world, seed, c, cols, g, DefaultGenParams(raws)))

			doors := 0
			q := ecs.NewFilter1[gc.Door](world.ECS).Query()
			for q.Next() {
				doors++
			}
			assert.Positive(t, doors, "施設の扉が置かれる")
		})
	}
}

func TestSettlementFeature_集落でないチャンクには何も置かない(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	chunkW, chunkH, cols, _ := dungeon.DungeonOverworld.BandShape()
	c := plane.Coord[consts.Chunk]{Y: 1}
	for chunkTypeAt(raws, 123, c, cols, 0, DefaultGenParams(raws).WideArea) == chunkSettlement {
		c.Y++
	}
	world := testutil.InitTestWorld(t)
	for y := range chunkH {
		for x := range chunkW {
			_, err := lifecycle.SpawnTile(world, "dirt_tundra", x, y, new(15))
			require.NoError(t, err)
		}
	}
	g := chunkGeom{offsetX: 0, offsetY: 0, chunkW: chunkW, chunkH: chunkH, tiles: &tileIndex{world: world, loX: 0, hiX: chunkW}}
	require.NoError(t, settlementFeature{}.place(world, 123, c, cols, g, DefaultGenParams(raws)))
	doors := 0
	q := ecs.NewFilter1[gc.Door](world.ECS).Query()
	for q.Next() {
		doors++
	}
	assert.Equal(t, 0, doors, "集落でないチャンクには施設の扉が無い")
}

func TestSettlementAt_重みの比で種類を選ぶ(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	raws.Settlements = &[]rawschema.Settlement{
		{Id: "dwelling", Facility: "house", Weight: 6},
		{Id: "farmstead", Facility: "house", Weight: 4},
	}
	got := map[rawschema.SettlementId]int{}
	for x := range consts.Chunk(10) {
		for y := range consts.Chunk(10) {
			got[settlementAt(raws, 7, plane.Coord[consts.Chunk]{X: x, Y: y}, DefaultGenParams(raws).WideArea).Id]++
		}
	}
	want := map[rawschema.SettlementId]int{}
	for x := range consts.Chunk(10) {
		for y := range consts.Chunk(10) {
			id := rawschema.SettlementId("farmstead")
			if random.Mix2D(7^placementOf(raws, rawschema.PointFeatureKindSettlement, DefaultGenParams(raws).WideArea).Salt, x, y)%10 < 6 {
				id = "dwelling"
			}
			want[id]++
		}
	}
	assert.Equal(t, want, got, "重み6と重み4は、ハッシュを10で割った余りが6未満なら先の行になる")
}

func TestSettlements_全ての施設の絵がチャンクに収まる(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	loader, err := maptemplate.FacilityTemplates()
	require.NoError(t, err)
	chunkW, chunkH, _, _ := dungeon.DungeonOverworld.BandShape()
	for _, s := range raw.PtrSlice(raws.Settlements) {
		names := loader.FacilityChunkNames(s.Facility)
		require.NotEmpty(t, names, s.Id)
		for _, name := range names {
			_, _, cells, err := loader.LoadTemplateByName(name, 1)
			require.NoError(t, err, name)
			// 絵は回転して置くので、幅と高さの大きい方が短い辺に収まる必要がある
			assert.LessOrEqual(t, max(len(cells), len(cells[0])), int(min(chunkW, chunkH)), name)
			// 集落の施設は扉を持つ。チャンクの生成のテストは原野の散布が置かない扉で施設を見分ける
			doors := 0
			for _, row := range cells {
				for _, cell := range row {
					if cell.Prop == "door" {
						doors++
					}
				}
			}
			assert.Positive(t, doors, name)
		}
	}
}

func TestCenterOrigin(t *testing.T) {
	t.Parallel()

	cellsOf := func(w, h int) [][]maptemplate.MapCell {
		cells := make([][]maptemplate.MapCell, h)
		for y := range cells {
			cells[y] = make([]maptemplate.MapCell, w)
		}
		return cells
	}
	g := chunkGeom{chunkW: 24, chunkH: 24}
	tests := []struct {
		name string
		w, h int
		want plane.Coord[consts.Tile]
	}{
		{name: "偶数の幅は左右に同じだけ空ける", w: 20, h: 20, want: plane.Coord[consts.Tile]{X: 2, Y: 2}},
		{name: "奇数の幅は半分を切り捨てて西と北に1マス多く空ける", w: 13, h: 11, want: plane.Coord[consts.Tile]{X: 6, Y: 7}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, centerOrigin(g, cellsOf(tt.w, tt.h)))
		})
	}
}
