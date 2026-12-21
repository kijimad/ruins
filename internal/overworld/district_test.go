package overworld

import (
	"slices"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ringsLayers と rowsLayers は、今の町と研究所の敷地と同じ層
var (
	ringsLayers = []rawschema.DistrictLayer{
		{Zones: []rawschema.ZoneId{"residential", "industrial"}},
		{Zones: []rawschema.ZoneId{"downtown"}},
	}
	rowsLayers = []rawschema.DistrictLayer{
		{Zones: []rawschema.ZoneId{"campus_gate"}, Rows: new(1)},
		{Zones: []rawschema.ZoneId{"campus_inner"}},
		{Zones: []rawschema.ZoneId{"campus_quarantine"}, Rows: new(1)},
	}
)

// farSpawnRow は墜落現場の開始チャンクがどの区域にも当たらない遠い行。墜落現場と関係ない区域のテストで使う
const farSpawnRow consts.Chunk = -1 << 20

func TestDistrict_slotIn_大きさの候補から選び自分の枠に収める(t *testing.T) {
	t.Parallel()

	d := districtsFrom(rawschema.Raws{Districts: &[]rawschema.District{{
		Id: "town", Spacing: 7, Separation: 2, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers,
		Sizes: []rawschema.DistrictSize{{W: 2, H: 2, Weight: 1}, {W: 9, H: 5, Weight: 1}},
	}}}, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)[0]
	const cols consts.Chunk = 7

	seen := map[[2]consts.Chunk]bool{}
	for seed := range uint64(300) {
		for ry := range consts.Chunk(5) {
			r := d.slotIn(seed, ry, cols)
			seen[[2]consts.Chunk{r.w, r.h}] = true
			assert.GreaterOrEqual(t, r.anchor.Y, ry*7)
			assert.LessOrEqual(t, r.anchor.Y+r.h, ry*7+5, "区域は次の枠との空き separation を侵さない")
			assert.GreaterOrEqual(t, r.anchor.X, consts.Chunk(0))
			assert.LessOrEqual(t, r.anchor.X+r.w, cols)
		}
	}
	assert.Equal(t, map[[2]consts.Chunk]bool{{2, 2}: true, {7, 5}: true}, seen, "帯より広い候補は帯の全幅に詰める")
}

func TestDistrictAt_チャンクを含む区域を返す(t *testing.T) {
	t.Parallel()

	raws := rawschema.Raws{Districts: &[]rawschema.District{{
		Id: "town", Spacing: 7, Separation: 2, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers,
		Sizes: []rawschema.DistrictSize{{W: 3, H: 3, Weight: 1}},
	}}}
	const cols consts.Chunk = 7
	want := districtsFrom(raws, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)[0].slotIn(42, 2, cols)

	for y := consts.Chunk(14); y < 21; y++ {
		for x := range cols {
			c := plane.Coord[consts.Chunk]{X: x, Y: y}
			r, ok := districtAt(raws, 42, c, cols, farSpawnRow, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)
			require.Equal(t, want.contains(c), ok, "%v", c)
			if ok {
				assert.Equal(t, want, r)
			}
		}
	}
}

func TestDistrictSite_distance(t *testing.T) {
	t.Parallel()

	r := districtSite{anchor: plane.Coord[consts.Chunk]{X: 2, Y: 3}, w: 2, h: 3}
	for _, tt := range []struct {
		c    plane.Coord[consts.Chunk]
		want consts.Chunk
	}{
		{plane.Coord[consts.Chunk]{X: 3, Y: 5}, 0},
		{plane.Coord[consts.Chunk]{X: 1, Y: 4}, 1},
		{plane.Coord[consts.Chunk]{X: 6, Y: 4}, 3},
		{plane.Coord[consts.Chunk]{X: 0, Y: 0}, 3},
		{plane.Coord[consts.Chunk]{X: 3, Y: 8}, 3},
	} {
		assert.Equal(t, tt.want, r.distance(tt.c), "%v", tt.c)
	}
}

func TestDistrictAt_先の種類の区域と重なるか接する後の種類の区域は丸ごと出さない(t *testing.T) {
	t.Parallel()

	// 研究所の敷地は帯の全幅で縦の範囲が広く、町と必ず重なる
	raws := rawschema.Raws{Districts: &[]rawschema.District{
		{Id: "lab_campus", Spacing: 9, Separation: 1, Pattern: rawschema.DistrictPatternRows, Layers: rowsLayers, Fence: new(rawschema.PropId("fence")), Sizes: []rawschema.DistrictSize{{W: 7, H: 8, Weight: 1}}},
		{Id: "town", Spacing: 3, Separation: 1, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers, Sizes: []rawschema.DistrictSize{{W: 2, H: 2, Weight: 1}}},
	}}
	const cols consts.Chunk = 7
	ds := districtsFrom(raws, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)

	for seed := range uint64(30) {
		campus := ds[0].slotIn(seed, 0, cols)
		for y := range consts.Chunk(9) {
			for x := range cols {
				c := plane.Coord[consts.Chunk]{X: x, Y: y}
				r, ok := districtAt(raws, seed, c, cols, farSpawnRow, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)
				if campus.contains(c) {
					require.True(t, ok)
					assert.Equal(t, rawschema.DistrictId("lab_campus"), r.kind.Id, "seed=%d %v", seed, c)
					continue
				}
				town := ds[1].slotIn(seed, plane.FloorDiv(y, 3), cols)
				assert.Equal(t, town.contains(c) && !town.near(campus), ok, "seed=%d %v", seed, c)
			}
		}
	}
}

func TestDistrictSite_appears(t *testing.T) {
	t.Parallel()

	// 起点の行0から北へ6チャンクの行 -6 が北の端なら危険度は3で、北のリージョンに属す。行 -3 は危険度2で南のリージョンに属す。
	// 起点より南の行は深さが0に丸められ、危険度は1
	raws := rawschema.Raws{Regions: &[]rawschema.Region{
		{Id: "south", MinDanger: 1, MaxDanger: new(2), Weight: 1, Districts: []rawschema.DistrictId{"town"}},
		{Id: "north", MinDanger: 3, Weight: 1, Districts: []rawschema.DistrictId{"lab"}},
	}}
	plan := query.RegionsOf(raws, 1)
	tests := []struct {
		name  string
		kind  rawschema.DistrictId
		north consts.Chunk
		plan  query.RegionPlan
		want  bool
	}{
		{"北のリージョンが出す区域は出る", "lab", -6, plan, true},
		{"北のリージョンが出さない区域は出ない", "town", -6, plan, false},
		{"南のリージョンが出す区域は出る", "town", -3, plan, true},
		{"南のリージョンが出さない区域は出ない", "lab", -3, plan, false},
		{"起点より南は危険度1なので南のリージョンに属す", "town", 4, plan, true},
		{"リージョンの表が無ければ絞らない", "lab", -3, query.RegionPlan{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := districtSite{
				kind:   &rawschema.District{Id: tt.kind},
				anchor: plane.Coord[consts.Chunk]{Y: tt.north},
				w:      2,
				h:      2,
			}
			assert.Equal(t, tt.want, r.appears(tt.plan, 1, 7, 0))
		})
	}
}

func TestDistrictAt_北の端の行が属するリージョンが出さない区域は出さない(t *testing.T) {
	t.Parallel()

	raws := rawschema.Raws{
		Districts: &[]rawschema.District{{
			Id: "town", Spacing: 7, Separation: 2, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers,
			Sizes: []rawschema.DistrictSize{{W: 3, H: 3, Weight: 1}},
		}},
		Regions: &[]rawschema.Region{
			{Id: "south", MinDanger: 1, MaxDanger: new(3), Weight: 1, Districts: []rawschema.DistrictId{"farm"}},
			{Id: "north", MinDanger: 4, Weight: 1, Districts: []rawschema.DistrictId{"town"}},
		},
	}
	const cols consts.Chunk = 7
	d := districtsFrom(raws, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)[0]

	// 起点の行0の開始チャンクから離れた北の枠だけを見る。浅い区域と深い区域の両方が出てくる
	seen := map[bool]bool{}
	for seed := range uint64(20) {
		for ry := consts.Chunk(-8); ry < 0; ry++ {
			r := d.slotIn(seed, ry, cols)
			_, ok := districtAt(raws, seed, r.anchor, cols, 0, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)
			assert.Equal(t, query.DangerLevelForDepth(consts.NorthDepth(0, r.anchor.Y)) >= 4, ok, "seed=%d ry=%d", seed, ry)
			seen[ok] = true
		}
	}
	assert.Equal(t, map[bool]bool{true: true, false: true}, seen)
}

func TestDistrictAt_リージョンが出さない先の種類の区域は後の種類の区域を消さない(t *testing.T) {
	t.Parallel()

	// 研究所の敷地は帯の全幅で縦の範囲が広く、町と必ず重なる。起点より南の行は危険度1で南のリージョンに属し、研究所の敷地は出ない
	raws := rawschema.Raws{
		Districts: &[]rawschema.District{
			{Id: "lab_campus", Spacing: 9, Separation: 1, Pattern: rawschema.DistrictPatternRows, Layers: rowsLayers, Fence: new(rawschema.PropId("fence")), Sizes: []rawschema.DistrictSize{{W: 7, H: 8, Weight: 1}}},
			{Id: "town", Spacing: 3, Separation: 1, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers, Sizes: []rawschema.DistrictSize{{W: 2, H: 2, Weight: 1}}},
		},
		Regions: &[]rawschema.Region{
			{Id: "south", MinDanger: 1, MaxDanger: new(1), Weight: 1, Districts: []rawschema.DistrictId{"town"}},
			{Id: "north", MinDanger: 2, Weight: 1, Districts: []rawschema.DistrictId{"lab_campus", "town"}},
		},
	}
	const cols consts.Chunk = 7
	town := districtsFrom(raws, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)[1]

	for seed := range uint64(30) {
		for y := range consts.Chunk(9) {
			for x := range cols {
				c := plane.Coord[consts.Chunk]{X: x, Y: y}
				r, ok := districtAt(raws, seed, c, cols, farSpawnRow, DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea)
				require.Equal(t, town.slotIn(seed, plane.FloorDiv(y, 3), cols).contains(c), ok, "seed=%d %v", seed, c)
				if ok {
					assert.Equal(t, rawschema.DistrictId("town"), r.kind.Id)
				}
			}
		}
	}
}

func TestDistricts_全ての大きさは地上の列数より狭い(t *testing.T) {
	t.Parallel()

	// 区域が帯の全幅を塞ぐと、区域の外がひと続きでなくなり、道がその先の行き先へ届かない
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	_, _, cols, _ := dungeon.DungeonOverworld.BandShape()
	for _, d := range raw.PtrSlice(raws.Districts) {
		for _, size := range d.Sizes {
			assert.Less(t, consts.Chunk(size.W), cols, "%s の幅 %d", d.Id, size.W)
		}
	}
}

func TestDistricts_seed100個の全てで通信施設が起点から北へ90チャンク以内に建つ(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	cat := zoneCatalogFrom(raws)
	const within consts.Chunk = 90
	_, _, cols, rows := dungeon.DungeonOverworld.BandShape()
	spawnRow := gc.SeamlessBand{Rows: rows}.SpawnChunkY()
	for seed := range uint64(100) {
		found := false
		for depth := consts.Chunk(0); depth <= within && !found; depth++ {
			for x := range cols {
				c := plane.Coord[consts.Chunk]{X: x, Y: spawnRow - depth}
				if r, ok := districtAt(raws, seed, c, cols, spawnRow, DefaultGenParams(raws).WideArea); ok && urbanFacilityAt(raws, cat, r, c, spawnRow, DefaultGenParams(raws).WideArea) == "comms" {
					found = true
					break
				}
			}
		}
		assert.True(t, found, "seed=%d", seed)
	}
}

func TestDistricts_リージョンが出す区域は種の大半でそのリージョンの中に出る(t *testing.T) {
	t.Parallel()

	const (
		seeds = 100
		// 果てまで受け持つ段は、段の始まりからこのチャンク数までを見る
		openWindow consts.Chunk = 30
		// 優先の高い区域に消される分を見込んだ下限。地方都市は区域が7種類あり、帯の15列を取り合うので、
		// 使い回す町や後ろの行の区域は2割ほどまで下がる
		wantRate = 0.2
	)
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	_, _, cols, _ := dungeon.DungeonOverworld.BandShape()
	ds := districtsFrom(raws, DefaultGenParams(raws).WideArea)
	hits := map[string]int{}
	tries := map[string]int{}
	for seed := range uint64(seeds) {
		plan := query.RegionsOf(raws, seed)
		q := newSiteFinder(raws, seed, cols, 0, DefaultGenParams(raws).WideArea)
		for _, st := range raw.RegionStages(raws) {
			reg := plan.At(st.MinDanger)
			from := query.MinDepthForDanger(st.MinDanger)
			to := from + openWindow
			if st.MaxDanger != nil {
				to = query.MinDepthForDanger(*st.MaxDanger + 1)
			}
			for i, d := range ds {
				if !slices.Contains(reg.Districts, d.row.Id) {
					continue
				}
				key := string(reg.Id) + "/" + string(d.row.Id)
				tries[key]++
				spacing := consts.Chunk(d.row.Spacing)
				// 起点の行0より北は負の行で、深さ k の行は -k
				for ry := plane.FloorDiv(-to, spacing) - 1; ry <= plane.FloorDiv(-from, spacing)+1; ry++ {
					r := q.site(i, ry)
					depth := consts.NorthDepth(0, r.anchor.Y)
					if depth >= from && depth < to && q.shows(r, i) {
						hits[key]++
						break
					}
				}
			}
		}
	}
	for key, n := range tries {
		assert.GreaterOrEqual(t, float64(hits[key])/float64(n), wantRate, "%s: %d/%d", key, hits[key], n)
	}
}

func TestDistricts_発射場はどの種でもちょうど1つ果ての始まりから7チャンク以内に出る(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	_, _, cols, _ := dungeon.DungeonOverworld.BandShape()
	ds := districtsFrom(raws, DefaultGenParams(raws).WideArea)
	require.Equal(t, rawschema.DistrictId("launch_site"), ds[0].row.Id, "一度だけ出る区域は区域の行の先頭にある")
	d := ds[0]
	spacing := consts.Chunk(d.row.Spacing)
	for seed := range uint64(100) {
		plan := query.RegionsOf(raws, seed)
		q := newSiteFinder(raws, seed, cols, 0, DefaultGenParams(raws).WideArea)
		lo, ok := plan.FirstDangerWith(d.row.Id)
		require.True(t, ok, "seed=%d", seed)
		from := query.MinDepthForDanger(lo)
		var depths []consts.Chunk
		for ry := plane.FloorDiv(-(from + 60), spacing); ry <= plane.FloorDiv(-from, spacing)+1; ry++ {
			if r := q.site(0, ry); q.shows(r, 0) {
				depths = append(depths, consts.NorthDepth(0, r.anchor.Y)-from)
			}
		}
		require.Len(t, depths, 1, "seed=%d", seed)
		assert.LessOrEqual(t, depths[0], consts.Chunk(7), "seed=%d", seed)
	}
}

func TestDistricts_研究所の敷地はどの種でも研究圏に1つ以上出る(t *testing.T) {
	t.Parallel()

	// 深い人体改造を得る場所は研究所の敷地だけなので、出ない挑戦を作らない
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	_, _, cols, _ := dungeon.DungeonOverworld.BandShape()
	ds := districtsFrom(raws, DefaultGenParams(raws).WideArea)
	i := slices.IndexFunc(ds, func(d district) bool { return d.row.Id == "lab_campus" })
	require.GreaterOrEqual(t, i, 0)
	d := ds[i]
	spacing := consts.Chunk(d.row.Spacing)
	for seed := range uint64(100) {
		plan := query.RegionsOf(raws, seed)
		q := newSiteFinder(raws, seed, cols, 0, DefaultGenParams(raws).WideArea)
		lo, ok := plan.FirstDangerWith(d.row.Id)
		require.True(t, ok, "seed=%d", seed)
		from := query.MinDepthForDanger(lo)
		found := false
		for ry := plane.FloorDiv(-(from+18), spacing) - 1; ry <= plane.FloorDiv(-from, spacing)+1 && !found; ry++ {
			r := q.site(i, ry)
			found = plan.At(query.DangerLevelForDepth(consts.NorthDepth(0, r.anchor.Y))).Id == "research" && q.shows(r, i)
		}
		assert.True(t, found, "seed=%d", seed)
	}
}

func TestDistrictAt_後ろの行の種類を足しても前の行の種類の区域は変わらない(t *testing.T) {
	t.Parallel()

	// 重なりの判定が前の行だけを見るので今の作りでは必ず通る。判定や行の順の決まりを変えたときに落ちる
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	_, _, cols, _ := dungeon.DungeonOverworld.BandShape()
	all := raw.PtrSlice(raws.Districts)
	const seed = 0
	for k := 1; k < len(all); k++ {
		prefix := raws
		rows := slices.Clone(all[:k])
		prefix.Districts = &rows
		for y := consts.Chunk(-150); y < 5; y++ {
			for x := range cols {
				c := plane.Coord[consts.Chunk]{X: x, Y: y}
				before, okBefore := districtAt(prefix, seed, c, cols, 0, DefaultGenParams(raws).WideArea)
				after, okAfter := districtAt(raws, seed, c, cols, 0, DefaultGenParams(raws).WideArea)
				if okBefore {
					require.True(t, okAfter, "k=%d %v", k, c)
					assert.Equal(t, [4]any{before.kind.Id, before.anchor, before.w, before.h}, [4]any{after.kind.Id, after.anchor, after.w, after.h}, "k=%d %v", k, c)
					continue
				}
				if okAfter {
					assert.False(t, slices.ContainsFunc(rows, func(d rawschema.District) bool { return d.Id == after.kind.Id }), "k=%d %v: 足した種類だけが空いたチャンクに出る", k, c)
				}
			}
		}
	}
}

func TestDistrict_slotIn_覚えた枠は種類のずらしごとに引いた区域と同じ(t *testing.T) {
	t.Parallel()

	row := &rawschema.District{
		Id: "town", Spacing: 7, Separation: 2, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers,
		Sizes: []rawschema.DistrictSize{{W: 2, H: 2, Weight: 1}, {W: 3, H: 3, Weight: 1}},
	}
	a := district{row: row, salt: 1, spacing: 7}
	b := district{row: row, salt: 2, spacing: 7}
	differs := false
	for ry := range consts.Chunk(10) {
		ra, rb := a.slotIn(7, ry, 9), b.slotIn(7, ry, 9)
		assert.Equal(t, a.drawSlot(7, ry, 9), ra, "ry=%d", ry)
		assert.Equal(t, b.drawSlot(7, ry, 9), rb, "ry=%d", ry)
		differs = differs || ra != rb
	}
	assert.True(t, differs, "ずらしが違えば別の区域を引く")
}

func TestDistrict_slotIn_実データの全区域で覚えた枠は引いた区域と同じ(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	for _, d := range districtsFrom(raws, DefaultGenParams(raws).WideArea) {
		for seed := range uint64(3) {
			for ry := consts.Chunk(-3); ry < 3; ry++ {
				assert.Equal(t, d.drawSlot(seed, ry, 15), d.slotIn(seed, ry, 15), "%s seed=%d ry=%d", d.row.Id, seed, ry)
			}
		}
	}
}

// TestSiteFinder_同じ区域の表でも道の網とリージョンの表が違えば寄せ方を引き直す は、区域の表を共有した raws で、
// 道の網を外せば幹線の脇へ寄せず、リージョンの表を外せば先の種類の区域の出方が変わって寄せ方も変わることを固定する。
// 覚えた区域の鍵がこれらを含まなければ、先に引いた結果が使い回されて落ちる
func TestSiteFinder_同じ区域の表でも道の網とリージョンの表が違えば寄せ方を引き直す(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	_, _, cols, _ := dungeon.DungeonOverworld.BandShape()
	ds := districtsFrom(raws, DefaultGenParams(raws).WideArea)
	withoutNetwork, withoutRegions := raws, raws
	withoutNetwork.RoadNetwork = nil
	withoutRegions.Regions = nil
	var moved, regionsMatter bool
	for seed := uint64(1000); seed < 1020; seed++ {
		q, qn, qr := newSiteFinder(raws, seed, cols, 0, DefaultGenParams(raws).WideArea), newSiteFinder(withoutNetwork, seed, cols, 0, DefaultGenParams(raws).WideArea), newSiteFinder(withoutRegions, seed, cols, 0, DefaultGenParams(raws).WideArea)
		for i := range ds {
			for ry := consts.Chunk(-6); ry <= 0; ry++ {
				placed := q.site(i, ry)
				base := ds[i].slotIn(seed, ry, cols)
				require.Equal(t, base, qn.site(i, ry), "道の網が無ければ寄せない seed=%d %s ry=%d", seed, ds[i].row.Id, ry)
				moved = moved || placed.anchor != base.anchor
				regionsMatter = regionsMatter || qr.site(i, ry) != placed
			}
		}
	}
	assert.True(t, moved, "前提: 道の網があれば寄せる区域がある")
	assert.True(t, regionsMatter, "リージョンの表を外すと寄せ方の変わる区域がある")
}

func TestScaledSpacing_枠の高さに倍率を掛け中身が収まる高さより低くしない(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		multiplier float64
		want       consts.Chunk
	}{
		{"倍率1は行の高さのまま", 1, 10},
		{"倍率2は倍", 2, 20},
		{"倍率0.75は丸める", 0.75, 8},
		{"中身が収まる高さより低くしない", 0.3, 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, scaledSpacing(10, tt.multiplier, 6))
		})
	}
}

func TestDistrictsFrom_区域の枠の高さに倍率を掛ける(t *testing.T) {
	t.Parallel()
	raws := rawschema.Raws{Districts: &[]rawschema.District{{
		Id: "town", Spacing: 10, Separation: 2, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers,
		Sizes: []rawschema.DistrictSize{{W: 2, H: 2, Weight: 1}, {W: 3, H: 4, Weight: 1}},
	}}}
	tests := []struct {
		name       string
		multiplier float64
		want       consts.Chunk
	}{
		{"倍率1は行の高さのまま", 1, 10},
		{"倍率2は倍", 2, 20},
		{"一番高い区域と隙間が収まる高さで止める", 0.1, 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			wa := DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea
			wa.SpacingMultiplier = tt.multiplier
			assert.Equal(t, tt.want, districtsFrom(raws, wa)[0].spacing)
		})
	}
}

func TestPlacementFrom_地物の枠の高さに倍率を掛ける(t *testing.T) {
	t.Parallel()
	row := rawschema.PointFeature{Spacing: 6, Separation: 2, Salt: 3}
	tests := []struct {
		name       string
		multiplier float64
		want       Placement
	}{
		{"倍率1は行の高さのまま", 1, Placement{Spacing: 6, Separation: 2, Salt: 3}},
		{"倍率2は倍", 2, Placement{Spacing: 12, Separation: 2, Salt: 3}},
		{"隙間より1つ高い所で止める", 0.1, Placement{Spacing: 3, Separation: 2, Salt: 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			wa := DefaultGenParams(testutil.InitTestWorld(t).Resources.RawMaster).WideArea
			wa.SpacingMultiplier = tt.multiplier
			assert.Equal(t, tt.want, placementFrom(row, wa))
		})
	}
}
