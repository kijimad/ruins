package overworld

import (
	"bytes"
	"image/png"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/maptemplate"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/sebdah/goldie/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// lakeSeed は開始の行の近くに湖に接する区域が出る seed。区域の左上は (8, -5) で、北の行 -6 が湖
const lakeSeed = 9

func TestGolden_Lakeside(t *testing.T) {
	t.Parallel()

	img, err := RenderNorthward(testutil.InitTestWorld(t), lakeSeed, 12, 0, 4)
	require.NoError(t, err)
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	goldie.New(t, goldie.WithNameSuffix(".png")).Assert(t, t.Name(), buf.Bytes())
}

func TestFitsTerrain_湖に接する区域は北の辺のすぐ外が全て湖で区域の中に湖が無い(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	r, ok := districtAt(raws, lakeSeed, plane.Coord[consts.Chunk]{X: 8, Y: -5}, 15, 0, DefaultGenParams(raws).WideArea)
	require.True(t, ok)
	require.Equal(t, rawschema.DistrictId("lakeside"), r.kind.Id)

	got := map[string][]bool{}
	for x := r.anchor.X; x < r.anchor.X+r.w; x++ {
		got["北"] = append(got["北"], isLake(raws, lakeSeed, plane.Coord[consts.Chunk]{X: x, Y: r.anchor.Y - 1}, 15, 0, DefaultGenParams(raws).WideArea))
		got["中"] = append(got["中"], isLake(raws, lakeSeed, plane.Coord[consts.Chunk]{X: x, Y: r.anchor.Y}, 15, 0, DefaultGenParams(raws).WideArea))
	}
	assert.Equal(t, map[string][]bool{"北": {true, true, true, true}, "中": {false, false, false, false}}, got)
}

func TestLotsOf_湖に接する区域は取水場と施設を北の湖へ向ける(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	r, ok := districtAt(raws, lakeSeed, plane.Coord[consts.Chunk]{X: 8, Y: -5}, 15, 0, DefaultGenParams(raws).WideArea)
	require.True(t, ok)
	require.Equal(t, rawschema.DistrictId("lakeside"), r.kind.Id)

	type lotView struct {
		facility   string
		anchor     plane.Coord[consts.Chunk]
		w, h       consts.Chunk
		facesWater bool
		turns      int
	}
	lots := lotsOf(raws, zoneCatalogFrom(raws), r, 0, DefaultGenParams(raws).WideArea)
	got := make([]lotView, 0, len(lots))
	for _, l := range lots {
		got = append(got, lotView{string(l.facility), l.anchor, l.w, l.h, l.facesWater, l.turns})
	}
	assert.Equal(t, []lotView{
		{"water_intake", plane.Coord[consts.Chunk]{X: 0, Y: 0}, 3, 1, true, 0},
		{"campsite", plane.Coord[consts.Chunk]{X: 3, Y: 0}, 1, 1, true, 0},
	}, got)
}

func TestWaterSide_湖に接する区域だけが接する湖の向きを返す(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	r, ok := districtAt(raws, lakeSeed, plane.Coord[consts.Chunk]{X: 8, Y: -5}, 15, 0, DefaultGenParams(raws).WideArea)
	require.True(t, ok)
	require.Equal(t, rawschema.DistrictId("lakeside"), r.kind.Id)

	d, ok := r.waterSide(raws, 0, plane.Coord[consts.Chunk]{X: 1}, DefaultGenParams(raws).WideArea)
	require.True(t, ok)
	assert.Equal(t, plane.Coord[consts.Chunk]{Y: -1}, d)

	// 湖に接しない種類の区域は、隣に湖があっても向きを持たない
	kind := *r.kind
	kind.Shore = nil
	r.kind = &kind
	_, ok = r.waterSide(raws, 0, plane.Coord[consts.Chunk]{X: 1}, DefaultGenParams(raws).WideArea)
	assert.False(t, ok)
}

func TestChunkPlace_湖のチャンクは湖の記号で湖に接する区域は施設の記号(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	cat := zoneCatalogFrom(raws)
	got := map[string]rune{}
	for name, c := range map[string]plane.Coord[consts.Chunk]{"湖": {X: 9, Y: -6}, "取水場": {X: 9, Y: -5}, "キャンプ場": {X: 11, Y: -5}} {
		got[name] = chunkPlace(raws, cat, lakeSeed, c, 15, 0, DefaultGenParams(raws).WideArea)
	}
	assert.Equal(t, map[string]rune{"湖": 'w', "取水場": 'I', "キャンプ場": 'c'}, got)
}

func TestRoadAt_道は湖と湖に接する区域に入らず南の門の前まで来る(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	r, ok := districtAt(raws, lakeSeed, plane.Coord[consts.Chunk]{X: 8, Y: -5}, 15, 0, DefaultGenParams(raws).WideArea)
	require.True(t, ok)
	require.Equal(t, rawschema.DistrictId("lakeside"), r.kind.Id)

	var inside []plane.Coord[consts.Chunk]
	for y := r.anchor.Y - 1; y < r.anchor.Y+r.h; y++ {
		for x := r.anchor.X; x < r.anchor.X+r.w; x++ {
			c := plane.Coord[consts.Chunk]{X: x, Y: y}
			if _, ok := roadAt(raws, lakeSeed, c, 15, 0, DefaultGenParams(raws).WideArea); ok {
				inside = append(inside, c)
			}
		}
	}
	assert.Equal(t, []plane.Coord[consts.Chunk](nil), inside)

	_, south := gateColumns(r, lotsOf(raws, zoneCatalogFrom(raws), r, 0, DefaultGenParams(raws).WideArea))
	ports, ok := roadAt(raws, lakeSeed, plane.Coord[consts.Chunk]{X: south, Y: r.anchor.Y + r.h}, 15, 0, DefaultGenParams(raws).WideArea)
	require.True(t, ok)
	assert.Contains(t, ports, roadPort{dir: RoadN, lane: laneGate, road: raws.RoadNetwork.Trunk})
}

func TestLayShorePiers_取水場の桟橋は入口の扉の2列から北の湖へ伸び板は全て水の上にある(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	r, ok := districtAt(raws, lakeSeed, plane.Coord[consts.Chunk]{X: 8, Y: -5}, 15, 0, DefaultGenParams(raws).WideArea)
	require.True(t, ok)
	require.Equal(t, rawschema.DistrictId("lakeside"), r.kind.Id)
	lots := lotsOf(raws, zoneCatalogFrom(raws), r, 0, DefaultGenParams(raws).WideArea)
	i := slices.IndexFunc(lots, func(b buildingLot) bool { return b.facility == "water_intake" })
	require.GreaterOrEqual(t, i, 0)
	lot := lots[i]
	loader, err := maptemplate.FacilityTemplates()
	require.NoError(t, err)
	_, room, err := loader.FacilityRoom(lot.facility, lot.roomEdges(lot.entrance()), 0)
	require.NoError(t, err)
	var doors []consts.Tile
	for x, c := range room[0] {
		if c.Prop == "door" {
			doors = append(doors, urbanStreetW+consts.Tile(x))
		}
	}

	entrance := r.anchor.Add(lot.anchor).Add(lot.entrance())
	lake := entrance.Add(plane.Coord[consts.Chunk]{Y: -1})
	_, reg := terrainAt(raws, lakeSeed, lake, 15, 0, DefaultGenParams(raws).WideArea)
	s := lakeShape{wa: DefaultGenParams(raws).WideArea,
		water: &reg.Lake.Water, runSeed: lakeSeed, threshold: reg.Lake.Threshold, chunkW: 30, chunkH: 30,
		lake: func(n plane.Coord[consts.Chunk]) bool {
			return isLake(raws, lakeSeed, n, 15, 0, DefaultGenParams(raws).WideArea)
		},
		piers: map[plane.Coord[consts.Tile]]bool{},
	}
	layShorePiers(raws, lakeSeed, lake, 15, 0, s, DefaultGenParams(raws).WideArea)
	require.NotEmpty(t, s.piers)
	origin := entrance.X.Tiles(30)
	var columns []consts.Tile
	var onLand []plane.Coord[consts.Tile]
	for p := range s.piers {
		if x := p.X - origin; !slices.Contains(columns, x) {
			columns = append(columns, x)
		}
		if s.depth(p) < 0 {
			onLand = append(onLand, p)
		}
	}
	slices.Sort(columns)
	assert.Equal(t, []consts.Tile{19, 20}, doors)
	assert.Equal(t, doors, columns)
	assert.Equal(t, []plane.Coord[consts.Tile](nil), onLand)
}

func TestLayPier_湖の細い所で深さが浅くなり始めたら対岸まで張らずに止める(t *testing.T) {
	t.Parallel()
	// 辺 10 のチャンクで、閾値を -1 にして等高線の内を全て水にし、揺れを持たせない
	s := lakeShape{wa: DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea, water: &rawschema.LakeWater{BeachWidth: 1, ShallowWidth: 1, PierLength: 100, ShoreCell: 8}, threshold: -1, chunkW: 10, chunkH: 10, lake: func(c plane.Coord[consts.Chunk]) bool { return c.Y == 0 }, piers: map[plane.Coord[consts.Tile]]bool{}}
	s.layPier(plane.Coord[consts.Tile]{X: 5, Y: 15}, plane.Coord[consts.Tile]{Y: -1}, 40)

	var ys []consts.Tile
	for p := range s.piers {
		if p.X == 5 {
			ys = append(ys, p.Y)
		}
	}
	slices.Sort(ys)
	// 行 0 のチャンクはタイル 0 から 9 で、真ん中の 4 と 5 が一番深い
	assert.Equal(t, []consts.Tile{4, 5, 6, 7, 8, 9}, ys)
}

func TestLayPier_深い水へ桟橋の長さだけ入ったら止める(t *testing.T) {
	t.Parallel()
	// 辺 10 のチャンクで、閾値を -1 にして等高線の内を全て水にし、揺れを持たせない
	s := lakeShape{wa: DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea, water: &rawschema.LakeWater{BeachWidth: 1, ShallowWidth: 1, PierLength: 3, ShoreCell: 8}, threshold: -1, chunkW: 10, chunkH: 10, lake: func(c plane.Coord[consts.Chunk]) bool { return c.Y <= 0 }, piers: map[plane.Coord[consts.Tile]]bool{}}
	s.layPier(plane.Coord[consts.Tile]{X: 5, Y: 15}, plane.Coord[consts.Tile]{Y: -1}, 40)

	var ys []consts.Tile
	for p := range s.piers {
		if p.X == 5 {
			ys = append(ys, p.Y)
		}
	}
	slices.Sort(ys)
	assert.Equal(t, []consts.Tile{5, 6, 7, 8, 9}, ys)
}

func TestLakeShape_岸から浜と浅瀬と深い水の順に並び湖でないチャンクは陸(t *testing.T) {
	t.Parallel()
	// 辺 10 のチャンクで、閾値を -1 にして等高線の内を全て水にし、揺れを持たせない
	s := lakeShape{wa: DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea, water: &rawschema.LakeWater{Deep: "deep", Shallow: "shallow", Beach: "beach", BeachWidth: 1, ShallowWidth: 2, ShoreCell: 8}, threshold: -1, chunkW: 10, chunkH: 10, lake: func(c plane.Coord[consts.Chunk]) bool { return c.Y <= 0 }, piers: map[plane.Coord[consts.Tile]]bool{}}
	var got []string
	for y := consts.Tile(11); y >= 4; y-- {
		tile, ok := s.tileAt(plane.Coord[consts.Tile]{X: 5, Y: y})
		if !ok {
			tile = "land"
		}
		got = append(got, string(tile))
	}
	assert.Equal(t, []string{"land", "land", "beach", "shallow", "shallow", "deep", "deep", "deep"}, got)
}

func TestQuarterTurnsToward_反転の有無によらず北の辺を向きの側へ回す(t *testing.T) {
	t.Parallel()
	cells := [][]maptemplate.MapCell{{{Terrain: "n"}, {Terrain: "n"}, {Terrain: "n"}}, {{}, {}, {}}, {{}, {}, {}}}
	for _, mirror := range []bool{false, true} {
		got := map[plane.Coord[consts.Chunk]][][2]int{}
		for _, d := range []plane.Coord[consts.Chunk]{{Y: -1}, {X: -1}, {Y: 1}, {X: 1}} {
			for y, row := range maptemplate.TransformCells(cells, quarterTurnsToward(d), mirror) {
				for x, c := range row {
					if c.Terrain == "n" {
						got[d] = append(got[d], [2]int{x, y})
					}
				}
			}
		}
		assert.Equal(t, map[plane.Coord[consts.Chunk]][][2]int{
			{Y: -1}: {{0, 0}, {1, 0}, {2, 0}},
			{X: -1}: {{0, 0}, {0, 1}, {0, 2}},
			{Y: 1}:  {{0, 2}, {1, 2}, {2, 2}},
			{X: 1}:  {{2, 0}, {2, 1}, {2, 2}},
		}, got, "mirror=%v", mirror)
	}
}

func TestLandmarkLot_真ん中に建てられなければ同じ大きさで真ん中に一番近い区画に置く(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	r, ok := districtAt(raws, lakeSeed, plane.Coord[consts.Chunk]{X: 8, Y: -5}, 15, 0, DefaultGenParams(raws).WideArea)
	require.True(t, ok)
	require.Equal(t, rawschema.DistrictId("lakeside"), r.kind.Id)
	// 湖の区域の実データは 1×1 だけなので、架空の 2×1 の施設と東の半分だけを空ける fits で大きさを順に試す規則を確かめる
	f := rawschema.Facility{Id: "wide", Zones: []rawschema.FacilityZone{{Zone: "lake_shore"}}, Footprints: &[]rawschema.FacilityFootprint{{W: 2, H: 1, Weight: 1}}}
	eastHalf := func(x, y, w, h consts.Chunk, _ rawschema.ZoneId) bool {
		return y == 0 && h == 1 && x >= 2 && x+w <= r.w
	}

	anchor, w, h, ok := landmarkLot(r, f, eastHalf)
	require.True(t, ok)
	assert.Equal(t, []consts.Chunk{2, 0, 2, 1}, []consts.Chunk{anchor.X, anchor.Y, w, h})
}

func TestFacilityTemplates_湖に接する区域の地区に建つ施設は主の施設のほかは1棟の絵で湖へ回せる(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	loader, err := maptemplate.FacilityTemplates()
	require.NoError(t, err)

	got := map[string]bool{}
	for _, d := range raw.PtrSlice(raws.Districts) {
		if d.Shore == nil || !*d.Shore {
			continue
		}
		zones := raw.DistrictZones(d)
		for _, f := range raw.PtrSlice(raws.Facilities) {
			if slices.ContainsFunc(f.Zones, func(z rawschema.FacilityZone) bool { return slices.Contains(zones, z.Zone) }) {
				got[string(f.Id)] = loader.HasRooms(f.Id)
			}
		}
	}
	assert.Equal(t, map[string]bool{"lakeside_plaza": false, "campsite": false, "fishing_hut": false, "water_intake": true}, got)
}

func TestPlanUrbanChunk_部屋の絵の施設は北でない側の湖へ向けられない(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	loader, err := maptemplate.FacilityTemplates()
	require.NoError(t, err)
	lot := buildingLot{facility: "water_intake", w: 3, h: 1, interior: rawschema.FacilityInteriorHall, facesWater: true, turns: 2}

	_, _, err = planUrbanChunk(raws, loader, lot, lot.entrance(), 30, 30, 0, rand.New(rand.NewPCG(0, 0)), streetTiles{}, allStreetBands)
	require.ErrorIs(t, err, errRoomFacilityNotNorthWater)
}

func TestFacilityTemplates_湖畔の1棟の絵の北の板は桟橋の2列にそろう(t *testing.T) {
	t.Parallel()
	loader, err := maptemplate.FacilityTemplates()
	require.NoError(t, err)

	got := map[string][]consts.Tile{}
	for _, fac := range []rawschema.FacilityId{"lakeside_plaza", "campsite", "fishing_hut"} {
		for _, name := range loader.FacilityChunkNames(fac) {
			_, _, cells, err := loader.LoadTemplateByName(name, 0)
			require.NoError(t, err)
			for x, c := range cells[0] {
				if c.Terrain == "pier_plank" {
					got[name] = append(got[name], urbanStreetW+consts.Tile(x))
				}
			}
		}
	}
	center := facilityArtCenter(30, 30).X
	pier := []consts.Tile{center - 1, center}
	assert.Equal(t, map[string][]consts.Tile{
		"20x20_fishing_hut":            pier,
		"20x20_fishing_hut_boatshed":   pier,
		"20x20_fishing_hut_dock":       pier,
		"20x20_fishing_hut_net_yard":   pier,
		"20x20_fishing_hut_smokehouse": pier,
		"20x20_fishing_hut_stilts":     pier,
		"20x20_lakeside_boathouse":     pier,
	}, got)
}
