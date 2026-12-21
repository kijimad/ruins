package overworld

import (
	"slices"
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRawTerrainAt_開始チャンクの周りは森も湖も置かない(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	got := map[terrainKind]int{}
	for seed := range uint64(20) {
		s := spawnChunkOf(planTestCols, planTestSpawn)
		for dy := -terrainSpawnClear; dy <= terrainSpawnClear; dy++ {
			for dx := -terrainSpawnClear; dx <= terrainSpawnClear; dx++ {
				kind, _ := rawTerrainAt(raws, seed, s.Add(plane.Coord[consts.Chunk]{X: dx, Y: dy}), planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
				got[kind]++
			}
		}
	}
	assert.Equal(t, map[terrainKind]int{terrainOpen: 20 * 25}, got)
}

func TestRawTerrainAt_森も湖も出る(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	got := map[terrainKind]bool{}
	for y := planTestTop; y <= planTestBottom; y++ {
		for x := range planTestCols {
			kind, _ := rawTerrainAt(raws, 0, plane.Coord[consts.Chunk]{X: x, Y: y}, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
			got[kind] = true
		}
	}
	assert.Equal(t, map[terrainKind]bool{terrainOpen: true, terrainForest: true, terrainLake: true}, got)
}

func TestTrunkX_森も湖も無ければ幹線は基準の列をまっすぐ北へ進む(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	// 共有の raw を書き換えないよう、リージョンの行を写してから森と湖を外す
	regions := slices.Clone(raw.PtrSlice(raws.Regions))
	for i := range regions {
		regions[i].Forest, regions[i].Lake = nil, nil
	}
	raws.Regions = &regions
	for seed := range uint64(10) {
		got := map[consts.Chunk]bool{}
		for y := planTestTop; y <= planTestBottom; y++ {
			x, ok := trunkX(raws, seed, y, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
			require.True(t, ok)
			got[x] = true
		}
		assert.Equal(t, map[consts.Chunk]bool{trunkBase(seed, planTestCols): true}, got, "seed=%d", seed)
	}
}

func TestTrunkX_湖を通らずに計画区間を抜けられるなら幹線は湖を通らない(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	lo, hi, _ := trunkColumns(planTestCols)
	rows := consts.Chunk(raws.RoadNetwork.SpanRows)
	dry, wet := 0, []plane.Coord[consts.Chunk](nil)
	for seed := range uint64(20) {
		lake := func(c plane.Coord[consts.Chunk]) bool {
			kind, _ := rawTerrainAt(raws, seed, c, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
			return kind == terrainLake
		}
		for k := plane.FloorDiv(planTestTop, rows); k <= plane.FloorDiv(planTestBottom, rows); k++ {
			top, bottom := k*rows, (k+1)*rows-1
			from := plane.Coord[consts.Chunk]{X: trunkAnchor(raws, seed, bottom+1, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea), Y: bottom}
			to := plane.Coord[consts.Chunk]{X: trunkAnchor(raws, seed, top, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea), Y: top}
			// 幹線と同じく北と東西へだけ進み、湖でないチャンクだけを通って北の境目へ抜けられるか
			seen := map[plane.Coord[consts.Chunk]]bool{from: !lake(from)}
			queue := []plane.Coord[consts.Chunk]{from}
			for len(queue) > 0 && seen[from] {
				c := queue[0]
				queue = queue[1:]
				for _, d := range []RoadDir{RoadN, RoadE, RoadW} {
					n := c.Add(stepOf(d))
					if n.Y >= top && n.X >= lo && n.X <= hi && !seen[n] && !lake(n) {
						seen[n] = true
						queue = append(queue, n)
					}
				}
			}
			if !seen[to] {
				continue
			}
			dry++
			for y := top; y <= bottom; y++ {
				for x := lo; x <= hi; x++ {
					if c := (plane.Coord[consts.Chunk]{X: x, Y: y}); lake(c) && onTrunk(raws, seed, c, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea) {
						wet = append(wet, c)
					}
				}
			}
		}
	}
	require.Positive(t, dry, "前提: 湖を通らずに抜けられる計画区間がある")
	assert.Equal(t, []plane.Coord[consts.Chunk](nil), wet)
}

func TestShownTerrainAt_区域と集落と目印は湖に置かず道の通る湖は陸に描く(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	type view struct {
		kind  chunkType
		shown terrainKind
	}
	got := map[view]bool{}
	for seed := range uint64(10) {
		for y := planTestTop; y <= planTestBottom; y++ {
			for x := range planTestCols {
				c := plane.Coord[consts.Chunk]{X: x, Y: y}
				if !isLake(raws, seed, c, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea) {
					continue
				}
				shown, _ := shownTerrainAt(raws, seed, c, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
				got[view{chunkTypeAt(raws, seed, c, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea), shown}] = true
			}
		}
	}
	assert.Equal(t, map[view]bool{{chunkWasteland, terrainLake}: true, {chunkRoad, terrainOpen}: true}, got)
}

func TestScatterZoneAt_森のチャンクはリージョンの森の散布を撒く(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	got := map[rawschema.ScatterZoneId]bool{}
	for y := planTestTop; y <= planTestBottom; y++ {
		for x := range planTestCols {
			c := plane.Coord[consts.Chunk]{X: x, Y: y}
			if kind, reg := terrainAt(raws, 0, c, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea); kind == terrainForest {
				require.NotNil(t, reg.Forest)
				got[scatterZoneAt(raws, 0, c, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)] = true
			}
		}
	}
	assert.Equal(t, map[rawschema.ScatterZoneId]bool{"forest": true}, got)
}

func TestTerrainGlyphChunk_下地の地形ごとの記号の種類(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	got := map[terrainKind]rawschema.GlyphChunk{}
	for y := planTestTop; y <= planTestBottom; y++ {
		for x := range planTestCols {
			c := plane.Coord[consts.Chunk]{X: x, Y: y}
			kind, _ := terrainAt(raws, 0, c, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
			got[kind] = terrainGlyphChunk(raws, 0, c, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
		}
	}
	assert.Equal(t, map[terrainKind]rawschema.GlyphChunk{
		terrainOpen:   rawschema.GlyphChunkWasteland,
		terrainForest: rawschema.GlyphChunkForest,
		terrainLake:   rawschema.GlyphChunkLake,
	}, got)
}

func TestTerrainField_格子の間隔を倍にするとノイズの模様が倍に伸びる(t *testing.T) {
	t.Parallel()
	base := DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea
	wide := base
	wide.ForestCell *= 2
	wide.LakeCell *= 2
	for _, p := range []plane.Coord[float64]{{X: 0, Y: 0}, {X: 3, Y: 5}, {X: -7, Y: 11}} {
		assert.Equal(t, forestField(1, p.X, p.Y, base), forestField(1, p.X*2, p.Y*2, wide), "森 %v", p)
		assert.Equal(t, lakeField(1, p.X, p.Y, base), lakeField(1, p.X*2, p.Y*2, wide), "湖 %v", p)
	}
}
