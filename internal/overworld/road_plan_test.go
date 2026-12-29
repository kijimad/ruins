package overworld

import (
	"fmt"
	"slices"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/maptemplate"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// planTest* は計画を確かめる範囲。開始の行を挟んで北へ3計画区間ほど見る
const (
	planTestTop    consts.Chunk = -100
	planTestBottom consts.Chunk = 19
	planTestCols   consts.Chunk = 9
	planTestSpawn  consts.Chunk = 4
)

func TestPlanAt_道の出入り口の先は道か行き先につながる(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	opposite := map[RoadDir]RoadDir{RoadN: RoadS, RoadS: RoadN, RoadE: RoadW, RoadW: RoadE}
	for seed := range uint64(20) {
		for y := planTestTop; y <= planTestBottom; y++ {
			for x := range planTestCols {
				c := plane.Coord[consts.Chunk]{X: x, Y: y}
				ports, ok := roadAt(raws, seed, c, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
				if !ok {
					continue
				}
				for _, p := range ports {
					n := c.Add(stepOf(p.dir))
					kind := chunkTypeAt(raws, seed, n, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
					if p.lane == laneGate {
						assert.Equal(t, chunkUrban, kind, "seed=%d %v の門の出入り口の先は区域", seed, c)
						continue
					}
					switch kind {
					case chunkRoad:
						back, _ := roadAt(raws, seed, n, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
						assert.Contains(t, back, roadPort{dir: opposite[p.dir], road: p.road}, "seed=%d %v から %v へ同じ種類の道が続く", seed, c, n)
					case chunkSettlement:
						assert.Equal(t, opposite[p.dir], settlementFacing(raws, seed, n, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea), "seed=%d 集落 %v は道の側を向く", seed, n)
					case chunkCrashSite:
					default:
						assert.Fail(t, "出入り口の先が道でも行き先でもない", "seed=%d %v -> %v %s", seed, c, n, kind)
					}
				}
			}
		}
	}
}

func TestPlanAt_区域と集落と墜落現場に道が届く(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	network := *raws.RoadNetwork
	reached := func(seed uint64, c plane.Coord[consts.Chunk], want RoadDir, lane portLane, road rawschema.RoadId) bool {
		ports, ok := roadAt(raws, seed, c, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
		return ok && slices.Contains(ports, roadPort{dir: want, lane: lane, road: road})
	}
	var districts, settlements int
	for seed := range uint64(20) {
		// 区域は北と南の両方の門の外に、門へ向かう出入り口がある。湖に接する区域は南の門だけ
		for _, r := range districtsBetween(raws, seed, planTestTop+1, planTestBottom-1, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea) {
			if r.anchor.Y-1 < planTestTop || r.anchor.Y+r.h > planTestBottom {
				continue
			}
			districts++
			north, south := gateColumns(r, lotsOf(raws, zoneCatalogFrom(raws), r, planTestSpawn, DefaultGenParams(raws).WideArea))
			// 湖に接する区域の北は湖なので、北の門を持たない
			if r.kind.Shore == nil || !*r.kind.Shore {
				assert.True(t, reached(seed, plane.Coord[consts.Chunk]{X: north, Y: r.anchor.Y - 1}, RoadS, laneGate, roadOr(r.kind.Road, network)),
					"seed=%d 区域 %s %v の北の門", seed, r.kind.Id, r.anchor)
			}
			assert.True(t, reached(seed, plane.Coord[consts.Chunk]{X: south, Y: r.anchor.Y + r.h}, RoadN, laneGate, roadOr(r.kind.Road, network)),
				"seed=%d 区域 %s %v の南の門", seed, r.kind.Id, r.anchor)
		}
		// 墜落現場は北か南の隣に、墜落現場の行が指す道の出入り口がある
		s := spawnChunkOf(planTestCols, planTestSpawn)
		crash := roadOr(crashSiteAt(raws, seed, s).Road, network)
		assert.True(t,
			reached(seed, plane.Coord[consts.Chunk]{X: s.X, Y: s.Y - 1}, RoadS, laneCenter, crash) ||
				reached(seed, plane.Coord[consts.Chunk]{X: s.X, Y: s.Y + 1}, RoadN, laneCenter, crash),
			"seed=%d 墜落現場", seed)
		// 集落は道のある側の隣に、集落へ向かう出入り口がある
		for y := planTestTop; y <= planTestBottom; y++ {
			for c, facing := range planAt(raws, seed, y, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea).settlements {
				if c.Y != y {
					continue
				}
				settlements++
				back := map[RoadDir]RoadDir{RoadN: RoadS, RoadS: RoadN, RoadE: RoadW, RoadW: RoadE}
				assert.True(t, reached(seed, c.Add(stepOf(facing)), back[facing], laneEntrance, roadOr(settlementAt(raws, seed, c, DefaultGenParams(raws).WideArea).Road, network)), "seed=%d 集落 %v", seed, c)
			}
		}
	}
	require.Positive(t, districts, "前提: 区域がある")
	require.Positive(t, settlements, "前提: 集落がある")
}

func TestPlanAt_幹線は計画区間の境目で途切れない(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	rows := consts.Chunk(raws.RoadNetwork.SpanRows)
	for seed := range uint64(20) {
		for k := plane.FloorDiv(planTestTop, rows) + 1; k <= plane.FloorDiv(planTestBottom, rows); k++ {
			b := k * rows
			x, ok := trunkX(raws, seed, b, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
			require.True(t, ok)
			below, _ := roadAt(raws, seed, plane.Coord[consts.Chunk]{X: x, Y: b}, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
			above, _ := roadAt(raws, seed, plane.Coord[consts.Chunk]{X: x, Y: b - 1}, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
			assert.Contains(t, below, roadPort{dir: RoadN, road: raws.RoadNetwork.Trunk}, "seed=%d 境目 %d の南", seed, b)
			assert.Contains(t, above, roadPort{dir: RoadS, road: raws.RoadNetwork.Trunk}, "seed=%d 境目 %d の北", seed, b)
		}
	}
}

func TestFacingCells_全ての集落の絵は玄関を4方向へ向けられ玄関の縁に柵が無い(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	fence, door := fenceOf(raws), doorOf(raws)
	loader, err := maptemplate.FacilityTemplates()
	require.NoError(t, err)
	for _, st := range raw.PtrSlice(raws.Settlements) {
		for _, name := range loader.FacilityChunkNames(st.Facility) {
			_, _, cells, err := loader.LoadTemplateByName(name, 1)
			require.NoError(t, err, name)
			var sides []RoadDir
			for turns := range 4 {
				for _, mirror := range []bool{false, true} {
					tc := maptemplate.TransformCells(cells, turns, mirror)
					side := entranceSide(tc, fence, door)
					require.NotZero(t, side, "%s turns=%d mirror=%v の玄関の側が決まる", name, turns, mirror)
					if !slices.Contains(sides, side) {
						sides = append(sides, side)
					}
					// 玄関の位置の縁のマスは柵でない。道はここから施設へ入る
					at := entranceOf(tc, side, fence, door)
					assert.False(t, fence(edgeLine(tc, side, 0)[at]), "%s turns=%d mirror=%v side=%d", name, turns, mirror, side)
				}
			}
			assert.ElementsMatch(t, []RoadDir{RoadN, RoadE, RoadS, RoadW}, sides, name)
		}
	}
}

func TestFenceOf(t *testing.T) {
	t.Parallel()
	fence := fenceOf(testutil.InitTestWorld(t).Resources.RawMaster)

	tests := []struct {
		name string
		prop string
		want bool
	}{
		{"木の柵は柵", "fence", true},
		{"生け垣は柵", "hedge", true},
		{"金網のフェンスは柵", "chain_link_fence", true},
		{"有刺鉄線の柵は柵", "security_fence", true},
		{"隣とつながる形でない扉は柵でない", "door", false},
		{"置物の無いマスは柵でない", "", false},
		{"raw に無い id は柵でない", "no_such_prop", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, fence(maptemplate.MapCell{Prop: tt.prop}))
		})
	}
}

func TestDoorOf(t *testing.T) {
	t.Parallel()
	door := doorOf(testutil.InitTestWorld(t).Resources.RawMaster)

	tests := []struct {
		name string
		prop string
		want bool
	}{
		{"扉の欄を持つ置物は扉", "door", true},
		{"扉の欄を持たない柵は扉でない", "fence", false},
		{"置物の無いマスは扉でない", "", false},
		{"raw に無い id は扉でない", "no_such_prop", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, door(maptemplate.MapCell{Prop: tt.prop}))
		})
	}
}

// TestFenceOf_隣とつながる形の置物は柵の類だけ は fenceOf が前提にする raw の形を固定する。柵でない物をこの形で描くときは
// fenceOf の判定を見直す
func TestFenceOf_隣とつながる形の置物は柵の類だけ(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	var linked []string
	for _, p := range raw.PtrSlice(raws.Props) {
		if p.SpriteRender.HasShape(rawschema.Linked) {
			linked = append(linked, string(p.Id))
		}
	}
	assert.ElementsMatch(t, []string{"fence", "chain_link_fence", "security_fence", "hedge", "iron_bars"}, linked)
}

func TestEntranceSide(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	fence, door := fenceOf(raws), doorOf(raws)

	grid := func(rows ...string) [][]maptemplate.MapCell {
		cells := make([][]maptemplate.MapCell, len(rows))
		for y, r := range rows {
			cells[y] = make([]maptemplate.MapCell, len(r))
			for x, ch := range r {
				switch ch {
				case 'f':
					cells[y][x].Prop = "fence"
				case 'h':
					cells[y][x].Prop = "hedge"
				case 's':
					cells[y][x].Prop = "security_fence"
				case '+':
					cells[y][x].Prop = "door"
				}
			}
		}
		return cells
	}
	tests := []struct {
		name  string
		cells [][]maptemplate.MapCell
		want  RoadDir
	}{
		{"柵のある絵は扉の近さでなく柵の切れ目の側", grid("ffffffff", "f+.....f", "f......f", "f.....+f", "fff,,fff"), RoadS},
		{"柵の無い絵は縁に最も近い扉の側", grid(",,,,,,", ",,,,,+", ",,,,,,"), RoadE},
		{"柵に切れ目が無ければ決まらない", grid("ffff", "f++f", "ffff"), 0},
		{"生け垣も柵として切れ目の側を選ぶ", grid("hhhhhhhh", "h+.....h", "h......h", "h.....+h", "hhh,,hhh"), RoadS},
		{"有刺鉄線の柵と木の柵が混ざった縁も柵として数える", grid("ssssffff", "s+.....f", "s......f", "s.....+f", "sss,,fff"), RoadS},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, entranceSide(tt.cells, fence, door))
		})
	}
}

func TestNewChunkGen_集落の扉は道の側を向き道が集落の縁まで届く(t *testing.T) {
	t.Parallel()

	const chunkW, chunkH consts.Tile = 30, 30
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	var seed uint64
	var s plane.Coord[consts.Chunk]
	var facing RoadDir
	for sd := uint64(1); sd < 50 && facing == 0; sd++ {
		for y := consts.Chunk(1); y < 9 && facing == 0; y++ {
			for x := range planTestCols {
				c := plane.Coord[consts.Chunk]{X: x, Y: y}
				// 帯を作らずに生成するので、生成の側は開始の行を0とみなす
				if f := settlementFacing(raws, sd, c, planTestCols, 0, DefaultGenParams(raws).WideArea); f != 0 && chunkTypeAt(raws, sd, c, planTestCols, 0, DefaultGenParams(raws).WideArea) == chunkSettlement {
					seed, s, facing = sd, c, f
					break
				}
			}
		}
	}
	require.NotZero(t, facing, "前提: 集落が見つかる")

	world := testutil.InitTestWorld(t)
	gen := NewChunkGen(world, seed, chunkW, chunkH, planTestCols, mapplanner.PlannerTypeOverworldField, DefaultGenParams(world.Resources.RawMaster))
	road := s.Add(stepOf(facing))
	for _, c := range []plane.Coord[consts.Chunk]{s, road} {
		require.NoError(t, gen(c, c.X.Tiles(chunkW), c.Y.Tiles(chunkH)))
	}

	// 道は、道のチャンクの集落に面する縁から、集落の施設の絵の手前まで、玄関の位置を通って舗装される
	l, err := settlementLayoutAt(raws, seed, s, planTestCols, 0, chunkW, chunkH, DefaultGenParams(raws).WideArea)
	require.NoError(t, err)
	s0 := plane.Coord[consts.Tile]{X: s.X.Tiles(chunkW), Y: s.Y.Tiles(chunkH)}
	w, h := consts.Tile(len(l.cells[0])), consts.Tile(len(l.cells))
	// path は道のチャンクの縁のマスから、施設の絵の手前のマスまで、集落のチャンクの中の座標で並べる
	var path []plane.Coord[consts.Tile]
	switch facing {
	case RoadN:
		for y := consts.Tile(-1); y < l.origin.Y; y++ {
			path = append(path, plane.Coord[consts.Tile]{X: l.entrance, Y: y})
		}
	case RoadS:
		for y := l.origin.Y + h; y <= chunkH; y++ {
			path = append(path, plane.Coord[consts.Tile]{X: l.entrance, Y: y})
		}
	case RoadW:
		for x := consts.Tile(-1); x < l.origin.X; x++ {
			path = append(path, plane.Coord[consts.Tile]{X: x, Y: l.entrance})
		}
	case RoadE:
		for x := l.origin.X + w; x <= chunkW; x++ {
			path = append(path, plane.Coord[consts.Tile]{X: x, Y: l.entrance})
		}
	}
	tiles := (&tileIndex{world: world, loX: 0, hiX: planTestCols.Tiles(chunkW)}).get()
	// 玄関の列は、集落の行が指す道のタイルで舗装される
	spec, ok := roadSpecOf(raws, roadOr(settlementAt(raws, seed, s, DefaultGenParams(raws).WideArea).Road, *raws.RoadNetwork))
	require.True(t, ok)
	paved := make([]string, 0, len(path))
	want := make([]string, 0, len(path))
	for _, p := range path {
		paved = append(paved, string(tileIDAt(world, tiles, s0.Add(p))))
		want = append(want, string(spec.tiles.street))
	}
	assert.Equal(t, want, paved, "道は集落の施設の玄関の前まで届く")

	// 集落の施設には、建物の道の側の半分に扉がある
	near := false
	q := ecs.NewFilter2[gc.Door, gc.GridElement](world.ECS).Query()
	for q.Next() {
		_, g := q.Get()
		p := g.Sub(s0).Sub(l.origin)
		if p.X < 0 || p.X >= w || p.Y < 0 || p.Y >= h {
			continue
		}
		// d は建物の道の側の辺からの距離、size は道へ向かう向きの建物の大きさ
		var d, size consts.Tile
		switch facing {
		case RoadN:
			d, size = p.Y, h
		case RoadS:
			d, size = h-1-p.Y, h
		case RoadW:
			d, size = p.X, w
		case RoadE:
			d, size = w-1-p.X, w
		}
		near = near || d < size/2
	}
	q.Close()
	assert.True(t, near, "扉は道の側を向く")
}

func TestEntranceOf(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	fence, door := fenceOf(raws), doorOf(raws)

	grid := func(rows ...string) [][]maptemplate.MapCell {
		cells := make([][]maptemplate.MapCell, len(rows))
		for y, r := range rows {
			cells[y] = make([]maptemplate.MapCell, len(r))
			for x, ch := range r {
				switch ch {
				case 'f':
					cells[y][x].Prop = "fence"
				case 'h':
					cells[y][x].Prop = "hedge"
				case 's':
					cells[y][x].Prop = "security_fence"
				case '+':
					cells[y][x].Prop = "door"
				}
			}
		}
		return cells
	}
	tests := []struct {
		name  string
		cells [][]maptemplate.MapCell
		side  RoadDir
		want  consts.Tile
	}{
		{"柵の切れ目の真ん中を大きい側へ寄せる", grid("fffff,,fff", "f........f", "ffffffffff"), RoadN, 6},
		{"南の縁の柵の切れ目", grid("ffffffffff", "f........f", "ff,,,fffff"), RoadS, 3},
		{"生け垣の切れ目の真ん中", grid("hhhhh,,hhh", "h........h", "hhhhhhhhhh"), RoadN, 6},
		{"西の縁の柵の切れ目は縦に数える", grid("fff", "f..", ",..", ",..", "fff"), RoadW, 3},
		{"縁の角の柵の無いマスは切れ目と取り違えない", grid(".ffff..ffff.", ".f........f.", ".ffffffffff."), RoadN, 6},
		{"柵が無ければ最も近い扉の並び", grid(",,,,,,,,", ",,,,,,,,", ",,,++,,,", ",,,,,,,,"), RoadN, 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, entranceOf(tt.cells, tt.side, fence, door))
		})
	}
}

func TestPlanAt_道の網は区域の門と墜落現場を通ってひとつながり(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	// 範囲の端の計画区間は範囲の外とつながるので、計画区間をまるごと含む範囲を見る
	rows := consts.Chunk(raws.RoadNetwork.SpanRows)
	top, bottom := -5*rows, rows-1
	for seed := range uint64(20) {
		// 区域は門の出入り口どうしを、墜落現場は隣の出入り口どうしを、通り抜けとしてつなぐ
		roads := map[plane.Coord[consts.Chunk]][]roadPort{}
		for y := top; y <= bottom; y++ {
			for x := range planTestCols {
				c := plane.Coord[consts.Chunk]{X: x, Y: y}
				if ports, ok := roadAt(raws, seed, c, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea); ok {
					roads[c] = ports
				}
			}
		}
		require.NotEmpty(t, roads, "前提: seed=%d に道がある", seed)
		through := map[string][]plane.Coord[consts.Chunk]{}
		for c, ports := range roads {
			for _, p := range ports {
				n := c.Add(stepOf(p.dir))
				switch chunkTypeAt(raws, seed, n, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea) {
				case chunkUrban:
					r, _ := districtAt(raws, seed, n, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
					key := string(r.kind.Id) + r.anchor.String()
					through[key] = append(through[key], c)
				case chunkCrashSite:
					through["crash"] = append(through["crash"], c)
				case chunkWasteland, chunkSettlement, chunkRoad, chunkLandmark:
				}
			}
		}
		var start plane.Coord[consts.Chunk]
		for c := range roads {
			start = c
			break
		}
		seen := map[plane.Coord[consts.Chunk]]bool{start: true}
		queue := []plane.Coord[consts.Chunk]{start}
		visit := func(n plane.Coord[consts.Chunk]) {
			if _, ok := roads[n]; ok && !seen[n] {
				seen[n] = true
				queue = append(queue, n)
			}
		}
		for len(queue) > 0 {
			c := queue[0]
			queue = queue[1:]
			for _, p := range roads[c] {
				visit(c.Add(stepOf(p.dir)))
			}
			for _, group := range through {
				if slices.Contains(group, c) {
					for _, n := range group {
						visit(n)
					}
				}
			}
		}
		assert.Len(t, seen, len(roads), "seed=%d の道の網がひとつながり", seed)
	}
}

func TestPlanAt_行き先の前に集落と点在ランドマークを置かない(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	reserved := 0
	for seed := range uint64(20) {
		for y := planTestTop; y <= planTestBottom; y++ {
			for c := range planAt(raws, seed, y, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea).reserved {
				if c.Y != y {
					continue
				}
				reserved++
				kind := chunkTypeAt(raws, seed, c, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
				assert.Contains(t, []chunkType{chunkRoad, chunkWasteland}, kind, "seed=%d %v", seed, c)
			}
		}
	}
	require.Positive(t, reserved, "前提: 予約したチャンクがある")
}

func TestPlanSpan_記録しても計画は変わらず集落の段階の写しの道と予約が仕上がりと一致する(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	network, ok := roadNetworkOf(raws)
	require.True(t, ok)
	for seed := range uint64(5) {
		plain := planSpan(raws, seed, network, 0, planTestCols, planTestSpawn, nil, DefaultGenParams(raws).WideArea)
		rec := &mapRecorder{}
		recorded := planSpan(raws, seed, network, 0, planTestCols, planTestSpawn, rec, DefaultGenParams(raws).WideArea)
		labels := make([]string, 0, len(rec.snapshots))
		for _, s := range rec.snapshots {
			labels = append(labels, s.label)
		}
		require.GreaterOrEqual(t, len(labels), 5, "前提: 墜落現場、区域、幹線、行き先、集落の段階がある")
		assert.Equal(t, []string{"crash site", "districts", "trunk", "destinations"}, labels[:4])
		roads := rec.snapshots[4 : len(rec.snapshots)-1]
		require.NotEmpty(t, roads, "前提: 経路を1本以上足す")
		ports := 0
		for i, s := range roads {
			assert.Equal(t, fmt.Sprintf("road %d", i+1), s.label)
			n := 0
			for _, ps := range s.roads {
				n += len(ps)
			}
			assert.Greater(t, n, ports, "seed=%d %s で道の出入り口が増える", seed, s.label)
			ports = n
		}
		last := rec.snapshots[len(rec.snapshots)-1]
		assert.Equal(t, "settlements", last.label)
		assert.Equal(t, plain.roads, last.roads, "seed=%d", seed)
		assert.Equal(t, plain.reserved, last.reserved, "seed=%d", seed)
		assert.Equal(t, plain.roads, recorded.roads, "seed=%d 記録しても計画は変わらない", seed)
		assert.Equal(t, plain.settlements, recorded.settlements, "seed=%d 記録しても計画は変わらない", seed)
		assert.Equal(t, plain.reserved, recorded.reserved, "seed=%d 記録しても計画は変わらない", seed)
	}
}

func TestPlanAt_リージョンの表だけを替えると区域の出方と道の計画が変わる(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	const cols consts.Chunk = 15
	// 郊外に町が出る種とチャンクを探す
	var seed uint64
	var c plane.Coord[consts.Chunk]
	found := false
	for s := uint64(1); s < 200 && !found; s++ {
		for y := consts.Chunk(-14); y < -2 && !found; y++ {
			for x := range cols {
				if r, ok := districtAt(raws, s, plane.Coord[consts.Chunk]{X: x, Y: y}, cols, 0, DefaultGenParams(raws).WideArea); ok && r.kind.Id == "town" {
					seed, c, found = s, plane.Coord[consts.Chunk]{X: x, Y: y}, true
					break
				}
			}
		}
	}
	require.True(t, found, "前提: 郊外に町が出る")

	// 郊外から町を外したリージョンの表を、行を写して作る
	regions := slices.Clone(*raws.Regions)
	for i := range regions {
		if regions[i].Id == "outskirts" {
			regions[i].Districts = slices.DeleteFunc(slices.Clone(regions[i].Districts), func(id rawschema.DistrictId) bool { return id == "town" })
		}
	}
	without := raws
	without.Regions = &regions

	_, ok := districtAt(without, seed, c, cols, 0, DefaultGenParams(raws).WideArea)
	assert.False(t, ok, "郊外から町を外すと町は出ない")
	assert.NotSame(t, planAt(raws, seed, c.Y, cols, 0, DefaultGenParams(raws).WideArea), planAt(without, seed, c.Y, cols, 0, DefaultGenParams(raws).WideArea), "リージョンの表が違えば覚えた計画を使い回さない")
}

// TestPlanAt_幹線の道は狭い道を通らずに幹線へつながる は、幹線と同じ道の出入り口を持つ全てのチャンクが、
// 幹線と同じ道の出入り口だけをたどって幹線のチャンクから届くことを固定する。広い道が狭い道の途中から分かれると届かない。
// 経路は調べる範囲の外で幹線に着くことがあるので、たどる範囲は計画区間1つ分ずつ広げる
func TestPlanAt_幹線の道は狭い道を通らずに幹線へつながる(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	trunk := raws.RoadNetwork.Trunk
	margin := consts.Chunk(raws.RoadNetwork.SpanRows)
	for seed := range uint64(20) {
		var queue []plane.Coord[consts.Chunk]
		all := map[plane.Coord[consts.Chunk]]bool{}
		for y := planTestTop - margin; y <= planTestBottom+margin; y++ {
			for x := range planTestCols {
				c := plane.Coord[consts.Chunk]{X: x, Y: y}
				ports, _ := roadAt(raws, seed, c, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
				if slices.ContainsFunc(ports, func(p roadPort) bool { return p.road == trunk }) {
					all[c] = true
				}
				if _, ok := trunkPorts(raws, seed, c, planTestCols, planTestSpawn, trunk, DefaultGenParams(raws).WideArea); ok {
					queue = append(queue, c)
				}
			}
		}
		reached := map[plane.Coord[consts.Chunk]]bool{}
		for _, c := range queue {
			reached[c] = true
		}
		for len(queue) > 0 {
			c := queue[0]
			queue = queue[1:]
			ports, _ := roadAt(raws, seed, c, planTestCols, planTestSpawn, DefaultGenParams(raws).WideArea)
			for _, p := range ports {
				n := c.Add(stepOf(p.dir))
				if p.road != trunk || p.lane == laneGate || reached[n] || !all[n] {
					continue
				}
				reached[n] = true
				queue = append(queue, n)
			}
		}
		var unreached []plane.Coord[consts.Chunk]
		for c := range all {
			if c.Y >= planTestTop && c.Y <= planTestBottom && !reached[c] {
				unreached = append(unreached, c)
			}
		}
		assert.Empty(t, unreached, "seed=%d", seed)
	}
}

// TestConnectNodes_つなげない広い道の行き先があっても狭い道の行き先をつなぐ は、広い道で向かう行き先が塞がれて届かないとき、
// その行き先だけを諦め、狭い道で向かう行き先は網につなぐことを固定する
func TestConnectNodes_つなげない広い道の行き先があっても狭い道の行き先をつなぐ(t *testing.T) {
	t.Parallel()

	// 5×1 の帯の西端を網にし、東端の広い道の行き先は手前のチャンクを塞いで届かなくする
	at := func(x consts.Chunk) plane.Coord[consts.Chunk] { return plane.Coord[consts.Chunk]{X: x} }
	g := spanGrid{top: 0, bottom: 0, cols: 5, blocked: map[plane.Coord[consts.Chunk]]bool{at(3): true}}
	plan := &roadPlan{roads: map[plane.Coord[consts.Chunk]][]roadPort{}}
	start := []planNode{{terms: []planTerminal{{c: at(0)}}}}
	nodes := []planNode{
		{terms: []planTerminal{{c: at(4), port: roadPort{dir: RoadN, road: "wide"}}}, road: "wide", width: 10},
		{terms: []planTerminal{{c: at(2), port: roadPort{dir: RoadN, road: "narrow"}}}, road: "narrow", width: 4},
	}
	connectNodes(plan, g, start, nodes, nil)

	assert.Equal(t, map[plane.Coord[consts.Chunk]][]roadPort{
		at(0): {{dir: RoadE, road: "narrow"}},
		at(1): {{dir: RoadW, road: "narrow"}, {dir: RoadE, road: "narrow"}},
		at(2): {{dir: RoadW, road: "narrow"}, {dir: RoadN, road: "narrow"}},
	}, plan.roads)
}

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
