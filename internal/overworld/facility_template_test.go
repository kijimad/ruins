package overworld

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/maptemplate"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFacilityTemplates_扉が塞がらず全ての床へ入れる は施設の絵を seed と向きを変えて展開し、扉の両側が通れて、
// 通れる全てのマスへ区画の縁から歩いて入れることを確かめる。部品が扉の前に家具を置く組み合わせもここで落とす
func TestFacilityTemplates_扉が塞がらず全ての床へ入れる(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	loader, err := maptemplate.FacilityTemplates()
	require.NoError(t, err)

	rules := newCellRules(raws)

	for _, fac := range loader.Facilities() {
		// 部屋の絵を組む建物は building_test.go で確かめる
		if loader.HasRooms(fac) {
			continue
		}
		for seed := range uint64(200) {
			_, base, err := loader.FacilityChunk(fac, seed)
			require.NoError(t, err)
			for turns := range 4 {
				for _, mirror := range []bool{false, true} {
					cells := maptemplate.TransformCells(base, turns, mirror)
					name := fmt.Sprintf("%s seed=%d turns=%d mirror=%v", fac, seed, turns, mirror)
					assert.Empty(t, unreachableCells(cells, rules), name)
				}
			}
		}
	}
}

// cellRules は施設の絵のマスが通れるかを決める、タイルと置物の行の性質
type cellRules struct {
	blockedTile, blockedProp, costly, door, storage map[string]bool
}

// newCellRules は raw の行から、通れないタイルと置物、移動コストを持つ置物、扉と収納の置物を集める
func newCellRules(raws rawschema.Raws) cellRules {
	r := cellRules{blockedTile: map[string]bool{}, blockedProp: map[string]bool{}, costly: map[string]bool{}, door: map[string]bool{}, storage: map[string]bool{}}
	tiles, props := raw.PtrSlice(raws.Tiles), raw.PtrSlice(raws.Props)
	for i := range tiles {
		r.blockedTile[string(tiles[i].Id)] = tiles[i].Passable == nil
	}
	for i := range props {
		r.blockedProp[string(props[i].Id)] = props[i].Passable == nil
		r.costly[string(props[i].Id)] = props[i].Passable != nil && props[i].Passable.Cost != nil
		r.door[string(props[i].Id)] = props[i].Door != nil
		r.storage[string(props[i].Id)] = props[i].Storage != nil
	}
	return r
}

// unreachableCells は扉の片側が塞がっている扉と、区画の縁から歩いて入れない置物の無い通れるマスと、
// 歩いて入れるマスから探せない収納を返す
func unreachableCells(cells [][]maptemplate.MapCell, rules cellRules) []string {
	h, w := len(cells), len(cells[0])
	passable := func(x, y int) bool {
		if x < 0 || y < 0 || x >= w || y >= h {
			return false
		}
		c := cells[y][x]
		if rules.blockedTile[c.Terrain] {
			return false
		}
		return c.Prop == "" || rules.door[c.Prop] || !rules.blockedProp[c.Prop]
	}

	// 扉の両側は置物の無い床にする。のれんは店の入口の内側に掛ける物なので、扉の前に置いてよい。扉が続く二重扉もよい
	free := func(x, y int) bool {
		if !passable(x, y) {
			return false
		}
		prop := cells[y][x].Prop
		return prop == "" || prop == "noren" || rules.door[prop]
	}
	bad := blockedDoors(cells, rules.door, free)

	seen := map[[2]int]bool{}
	var queue [][2]int
	for y := range h {
		for x := range w {
			if (x == 0 || y == 0 || x == w-1 || y == h-1) && passable(x, y) {
				seen[[2]int{x, y}] = true
				queue = append(queue, [2]int{x, y})
			}
		}
	}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			n := [2]int{c[0] + d[0], c[1] + d[1]}
			if seen[n] || !passable(n[0], n[1]) {
				continue
			}
			seen[n] = true
			queue = append(queue, n)
		}
	}
	for y := range h {
		for x := range w {
			// 移動コストを持つ家具のマスは通り道でなく囲まれていてもよい。収納は下で探せるかを確かめる
			if passable(x, y) && !rules.costly[cells[y][x].Prop] && !seen[[2]int{x, y}] {
				bad = append(bad, fmt.Sprintf("unreachable %s at %d,%d", cells[y][x].Terrain, x, y))
			}
		}
	}
	return append(bad, unsearchableStorage(cells, rules.storage, seen)...)
}

// unsearchableStorage は、歩いて入れるマス seen の上にも8方向の隣にも無い収納を返す。
// 収納は拾うメニュー nearbyPickupActions が足元と周囲8マスから開く
func unsearchableStorage(cells [][]maptemplate.MapCell, storage map[string]bool, seen map[[2]int]bool) []string {
	var bad []string
	for y := range cells {
		for x := range cells[y] {
			if !storage[cells[y][x].Prop] {
				continue
			}
			searchable := false
			for dy := -1; dy <= 1 && !searchable; dy++ {
				for dx := -1; dx <= 1 && !searchable; dx++ {
					searchable = seen[[2]int{x + dx, y + dy}]
				}
			}
			if !searchable {
				bad = append(bad, fmt.Sprintf("unsearchable %s at %d,%d", cells[y][x].Prop, x, y))
			}
		}
	}
	return bad
}

// blockedDoors は両側の向かい合うマスが出入口として空いていない扉を返す
func blockedDoors(cells [][]maptemplate.MapCell, door map[string]bool, passable func(x, y int) bool) []string {
	var bad []string
	for y := range cells {
		for x := range cells[y] {
			if !door[cells[y][x].Prop] {
				continue
			}
			throughX := passable(x-1, y) && passable(x+1, y)
			throughY := passable(x, y-1) && passable(x, y+1)
			if !throughX && !throughY {
				bad = append(bad, fmt.Sprintf("door blocked at %d,%d", x, y))
			}
		}
	}
	return bad
}

func TestUnreachableCells_扉の両側に置物があると塞がっているとする(t *testing.T) {
	t.Parallel()

	rules := cellRules{
		blockedTile: map[string]bool{"wall": true},
		blockedProp: map[string]bool{},
		costly:      map[string]bool{},
		door:        map[string]bool{"door": true},
		storage:     map[string]bool{},
	}
	tests := []struct {
		name string
		prop string
		want []string
	}{
		{"何も無ければ通る", "", nil},
		{"移動コストの無いベッドでも塞がる", "bed", []string{"door blocked at 1,1"}},
		{"のれんは通る", "noren", nil},
		{"扉が続く二重扉は通る", "door", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cells := [][]maptemplate.MapCell{
				{{}, {}, {}},
				{{Terrain: "wall"}, {Prop: "door"}, {Terrain: "wall"}},
				{{}, {Prop: tt.prop}, {}},
			}
			assert.Equal(t, tt.want, unreachableCells(cells, rules))
		})
	}
}

func TestUnsearchableStorage_歩いて入れるマスの上か隣に無い収納を返す(t *testing.T) {
	t.Parallel()

	storage := map[string]bool{"crate": true}
	cells := [][]maptemplate.MapCell{
		{{}, {}, {}, {Prop: "crate"}},
		{{Prop: "crate"}, {}, {}, {}},
	}
	seen := map[[2]int]bool{{0, 0}: true, {1, 0}: true}

	assert.Equal(t, []string{"unsearchable crate at 3,0"}, unsearchableStorage(cells, storage, seen))
}

func TestFacilityTemplates_収納家具は戦利品表を持つ(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	loader, err := maptemplate.FacilityTemplates()
	require.NoError(t, err)

	storage := map[string]bool{}
	for _, p := range raw.PtrSlice(raws.Props) {
		storage[string(p.Id)] = p.Storage != nil
	}
	for _, fac := range loader.Facilities() {
		// 部屋の絵を組む建物は building_test.go で確かめる
		if loader.HasRooms(fac) {
			continue
		}
		for seed := range uint64(200) {
			_, cells, err := loader.FacilityChunk(fac, seed)
			require.NoError(t, err)
			for y, row := range cells {
				for x, c := range row {
					if storage[c.Prop] {
						assert.NotEmpty(t, c.LootTable, "%s seed=%d %s at %d,%d", fac, seed, c.Prop, x, y)
					}
				}
			}
		}
	}
}

func TestFacilityTemplates_全施設に絵がある(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	loader, err := maptemplate.FacilityTemplates()
	require.NoError(t, err)

	facilities := raw.PtrSlice(raws.Facilities)
	want := make([]rawschema.FacilityId, 0, len(facilities))
	for _, f := range facilities {
		want = append(want, f.Id)
	}
	assert.ElementsMatch(t, want, loader.Facilities())
}

func TestSpawnFacility_窓に挟まれた扉は縦向きになる(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	cells := [][]maptemplate.MapCell{{
		{Terrain: "floor_linoleum", Prop: "window"},
		{Terrain: "floor_linoleum", Prop: "door"},
		{Terrain: "floor_linoleum", Prop: "window"},
	}}
	g := chunkGeom{chunkW: 3, chunkH: 1, tiles: &tileIndex{world: world, loX: 0, hiX: 3}}
	_, _, err := spawnFacility(world, g, cells, 0, 0, "store", raw.MinDanger, 1, DefaultGenParams(world.Resources.RawMaster).Facility)
	require.NoError(t, err)

	var got []gc.DoorOrientation
	q := ecs.NewFilter1[gc.Door](world.ECS).Query()
	for q.Next() {
		got = append(got, q.Get().Orientation)
	}
	assert.Equal(t, []gc.DoorOrientation{gc.DoorOrientationVertical}, got)
}

func TestSpawnFacility_扉の向きを決める隣の置物の行が無ければエラー(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	cells := [][]maptemplate.MapCell{{
		{Terrain: "floor_linoleum", Prop: "door"},
		{Terrain: "floor_linoleum", Prop: "no_such_prop"},
	}}
	g := chunkGeom{chunkW: 2, chunkH: 1, tiles: &tileIndex{world: world, loX: 0, hiX: 2}}
	_, _, err := spawnFacility(world, g, cells, 0, 0, "store", raw.MinDanger, 1, DefaultGenParams(world.Resources.RawMaster).Facility)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "no_such_prop", Collection: "Props"}, notFound)
	// 置物を置く前に、扉の向きを決める時点で止まるので、先に並べた扉も置かれない
	doors := 0
	q := ecs.NewFilter1[gc.Door](world.ECS).Query()
	for q.Next() {
		doors++
	}
	assert.Equal(t, 0, doors)
}

func TestSpawnFacility_窓は通れず視線を通し下の床も塞がない(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	cells := [][]maptemplate.MapCell{{{Terrain: "floor_linoleum", Prop: "window"}}}
	g := chunkGeom{chunkW: 1, chunkH: 1, tiles: &tileIndex{world: world, loX: 0, hiX: 1}}
	_, _, err := spawnFacility(world, g, cells, 0, 0, "store", raw.MinDanger, 1, DefaultGenParams(world.Resources.RawMaster).Facility)
	require.NoError(t, err)

	type traits struct{ pass, view bool }
	got := map[string]traits{}
	q := ecs.NewFilter1[gc.GridElement](world.ECS).Query()
	for q.Next() {
		e := q.Entity()
		kind := "tile"
		if world.Components.Prop.Has(e) {
			kind = "prop"
		}
		got[kind] = traits{pass: !world.Components.Passage.Get(e).Passable, view: !world.Components.Visibility.Get(e).SeeThrough}
	}
	assert.Equal(t, map[string]traits{
		"prop": {pass: true, view: false},
		"tile": {pass: false, view: false},
	}, got)
}

func TestSpawnFacility_畳は屋内で庭は下地のまま屋外(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	for y := range testChunkSide - urbanStreetW {
		for x := range testChunkSide - urbanStreetW {
			_, err := lifecycle.SpawnTile(world, "dirt_tundra", x, y, new(15))
			require.NoError(t, err)
		}
	}
	loader, err := maptemplate.FacilityTemplates()
	require.NoError(t, err)
	_, _, cells, err := loader.LoadTemplateByName("20x20_house_hiraya", 1)
	require.NoError(t, err)
	lot := testChunkSide - urbanStreetW
	g := chunkGeom{chunkW: lot, chunkH: lot, tiles: &tileIndex{world: world, loX: 0, hiX: lot}}
	_, _, err = spawnFacility(world, g, cells, 0, 0, "house", raw.MinDanger, 1, DefaultGenParams(world.Resources.RawMaster).Facility)
	require.NoError(t, err)

	got := map[string]map[rawschema.Shelter]int{}
	for _, e := range g.tiles.get() {
		if !world.Components.TileEnvironment.Has(e) {
			continue
		}
		id := world.Components.TileSource.Get(e).ID
		if got[string(id)] == nil {
			got[string(id)] = map[rawschema.Shelter]int{}
		}
		got[string(id)][world.Components.TileEnvironment.Get(e).Shelter]++
	}
	for _, id := range []string{"floor_tatami", "dirt_tundra"} {
		require.NotEmpty(t, got[id], id)
	}
	assert.Equal(t, []rawschema.Shelter{rawschema.Indoor}, slices.Collect(maps.Keys(got["floor_tatami"])))
	assert.Equal(t, []rawschema.Shelter{rawschema.Outdoor}, slices.Collect(maps.Keys(got["dirt_tundra"])), "庭は置かれた場所の下地のまま")
}

func TestVoidEnclosedTall_通れるマスに接しない高さのある地形だけを虚空にする(t *testing.T) {
	t.Parallel()

	parse := func(rows []string) [][]maptemplate.MapCell {
		cells := make([][]maptemplate.MapCell, len(rows))
		for y, row := range rows {
			cells[y] = make([]maptemplate.MapCell, len(row))
			for x, ch := range row {
				switch ch {
				case '#':
					cells[y][x] = maptemplate.MapCell{Terrain: consts.TileNameWall}
				case 'w':
					cells[y][x] = maptemplate.MapCell{Terrain: consts.TileNameWall, Prop: "window"}
				default:
					cells[y][x] = maptemplate.MapCell{Terrain: consts.TileNameFloor}
				}
			}
		}
		return cells
	}
	render := func(cells [][]maptemplate.MapCell) []string {
		out := make([]string, len(cells))
		for y, row := range cells {
			for _, c := range row {
				switch {
				case c.Terrain == consts.TileNameVoid:
					out[y] += " "
				case c.Prop != "":
					out[y] += "w"
				case c.Terrain == consts.TileNameWall:
					out[y] += "#"
				default:
					out[y] += "."
				}
			}
		}
		return out
	}
	blocks := func(terrain string) bool { return terrain == consts.TileNameWall || terrain == consts.TileNameVoid }
	isTall := func(terrain string) bool { return terrain == consts.TileNameWall }
	rows := []string{
		"######",
		"######",
		"##w###",
		"######",
		"#....#",
	}

	walled := parse(rows)
	voidEnclosedTall(walled, blocks, isTall, func(int, int) bool { return false })
	assert.Equal(t, []string{
		"      ",
		"      ",
		"  w   ",
		"######",
		"#....#",
	}, render(walled), "マスの外を壁と数えると、外周の壁も床に接しなければ虚空になる")

	open := parse(rows)
	voidEnclosedTall(open, blocks, isTall, func(int, int) bool { return true })
	assert.Equal(t, []string{
		"######",
		"#    #",
		"# w  #",
		"######",
		"#....#",
	}, render(open), "マスの外を通れると数えると、外周の壁は残る")

	east := parse(rows)
	voidEnclosedTall(east, blocks, isTall, func(x, _ int) bool { return x >= 6 })
	assert.Equal(t, []string{
		"     #",
		"     #",
		"  w  #",
		"######",
		"#....#",
	}, render(east), "通れる外に面する辺の壁だけが残る")

	// 高さのない通れない地形は、囲まれていても虚空にしない
	water := [][]maptemplate.MapCell{
		{{Terrain: "deep_water"}, {Terrain: "deep_water"}, {Terrain: "deep_water"}},
		{{Terrain: "deep_water"}, {Terrain: "deep_water"}, {Terrain: "deep_water"}},
		{{Terrain: "deep_water"}, {Terrain: "deep_water"}, {Terrain: "deep_water"}},
	}
	voidEnclosedTall(water, func(string) bool { return true }, isTall, func(int, int) bool { return false })
	assert.Equal(t, "deep_water", water[1][1].Terrain, "囲まれた水は水のまま")
}

// TestFacilityTemplates_置物の下の地形は置物より塞がない は、壊したら下の地形が現れる置物の前提を固定する。
// 通行を塞ぐ置物の下は通れ、視線を通す置物の下は視線を通す。下の地形が塞ぐと、置物の性質が打ち消される
func TestFacilityTemplates_置物の下の地形は置物より塞がない(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	loader, err := maptemplate.FacilityTemplates()
	require.NoError(t, err)
	tiles := map[string]rawschema.Tile{}
	for _, tl := range raw.PtrSlice(raws.Tiles) {
		tiles[string(tl.Id)] = tl
	}
	props := map[string]rawschema.Prop{}
	for _, p := range raw.PtrSlice(raws.Props) {
		props[string(p.Id)] = p
	}

	var bad []string
	for _, fac := range loader.Facilities() {
		for _, name := range loader.FacilityChunkNames(fac) {
			_, _, cells, err := loader.LoadTemplateByName(name, 1)
			require.NoError(t, err)
			for y, row := range cells {
				for x, c := range row {
					p, ok := props[c.Prop]
					if !ok {
						continue
					}
					// ground は下地を残す予約語で行が無く、通れる地面として扱う
					tl, known := tiles[c.Terrain]
					if (p.Passable == nil && known && tl.Passable == nil) || (p.SeeThrough && known && !tl.SeeThrough) {
						bad = append(bad, fmt.Sprintf("%s %d,%d %s on %s", name, x, y, c.Prop, c.Terrain))
					}
				}
			}
		}
	}
	assert.Empty(t, bad)
}

// TestFacilityTemplates_部品は通れる地形の上にだけ重ねる は施設の絵の部品の記号から部品の大きさの範囲が、記号のマスを除いて
// 通れる地形の文字だけでできていることを確かめる。部品は範囲の地形も置物も上書きするので、壁や扉や家具にかかると絵が黙って壊れる
func TestFacilityTemplates_部品は通れる地形の上にだけ重ねる(t *testing.T) {
	t.Parallel()

	rules := newCellRules(testutil.InitTestWorld(t).Resources.RawMaster)
	loader, err := maptemplate.FacilityTemplates()
	require.NoError(t, err)

	var bad []string
	for _, fac := range loader.Facilities() {
		for _, name := range loader.FacilityChunkNames(fac) {
			_, palette, _, err := loader.LoadTemplateByName(name, 1)
			require.NoError(t, err)
			chunks, err := loader.GetChunks(name)
			require.NoError(t, err)
			for _, chunk := range chunks {
				lines := chunk.GetMapLines()
				for y, line := range lines {
					for x, ch := range []rune(line) {
						entry, ok := palette.Nested[string(ch)]
						if !ok {
							continue
						}
						w, h := 1, 1
						for _, ref := range entry.Chunks {
							// null は何も置かない候補で、部品の絵を持たない
							if ref.Name == "null" {
								continue
							}
							parts, err := loader.GetChunks(ref.Name)
							require.NoError(t, err, "%s %q", name, ch)
							for _, p := range parts {
								w, h = max(w, p.Size.W), max(h, p.Size.H)
							}
						}
						for dy := range h {
							for dx := range w {
								if dx == 0 && dy == 0 {
									continue
								}
								if y+dy >= len(lines) || x+dx >= len([]rune(lines[y+dy])) {
									bad = append(bad, fmt.Sprintf("%s %q at %d,%d overflows at %d,%d", name, ch, x, y, x+dx, y+dy))
									continue
								}
								under := string([]rune(lines[y+dy])[x+dx])
								tile, isTerrain := palette.Terrain[under]
								if !isTerrain || rules.blockedTile[tile] {
									bad = append(bad, fmt.Sprintf("%s %q at %d,%d covers %q at %d,%d", name, ch, x, y, under, x+dx, y+dy))
								}
							}
						}
					}
				}
			}
		}
	}
	assert.Empty(t, bad)
}

// TestFacilityTemplates_囲いの外の床は屋外で内は屋内 は1棟の絵で、区画の縁から壁と通行を塞ぐ置物を越えずにたどれる床が屋外のタイルを、
// たどれない床が屋内のタイルを指すことを確かめる。部屋の絵は、角を切り欠いた庭の下地を除く床が全て屋内のタイルを指すことを確かめる。屋内外はタイルの種類で決まるので、絵が置き場所に合うタイルを選ぶ必要がある
func TestFacilityTemplates_囲いの外の床は屋外で内は屋内(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	loader, err := maptemplate.FacilityTemplates()
	require.NoError(t, err)

	rows := map[string]rawschema.Tile{}
	for _, tl := range raw.PtrSlice(raws.Tiles) {
		rows[string(tl.Id)] = tl
	}
	// ground は下地を残す予約語で行が無く、通れる地面として扱う
	terrainBlocks := func(id string) bool {
		tl, ok := rows[id]
		return ok && tl.Passable == nil
	}
	// 扉や窓のように通行を塞ぐ置物は、壁と同じく囲いになる
	propBlocks := map[string]bool{}
	for _, p := range raw.PtrSlice(raws.Props) {
		propBlocks[string(p.Id)] = p.Passable == nil
	}

	for _, fac := range loader.Facilities() {
		for _, name := range loader.FacilityChunkNames(fac) {
			for seed := range uint64(20) {
				chunk, _, cells, err := loader.LoadTemplateByName(name, seed)
				require.NoError(t, err)
				// 部屋の絵の縁の先は隣の部屋か建物の中の帯なので、角を切り欠いた庭の下地のほかは全て屋内
				outside := map[[2]int]bool{}
				if chunk.Edges != nil {
					for y, row := range cells {
						for x, c := range row {
							if c.Terrain == maptemplate.GroundTerrain {
								outside[[2]int{x, y}] = true
							}
						}
					}
				} else {
					outside = reachableFromEdge(cells, func(x, y int) bool {
						return terrainBlocks(cells[y][x].Terrain) || propBlocks[cells[y][x].Prop]
					})
				}
				var bad []string
				for y, row := range cells {
					for x, c := range row {
						if terrainBlocks(c.Terrain) || propBlocks[c.Prop] {
							continue
						}
						want := rawschema.Indoor
						if outside[[2]int{x, y}] {
							want = rawschema.Outdoor
						}
						if got := raw.TileShelter(rows[c.Terrain]); got != want {
							bad = append(bad, fmt.Sprintf("%d,%d %s is %s, want %s", x, y, c.Terrain, got, want))
						}
					}
				}
				assert.Empty(t, bad, "%s seed=%d", name, seed)
			}
		}
	}
}

// reachableFromEdge は縁のマスから、blocks のマスを越えずに4方向でたどれるマスを返す
func reachableFromEdge(cells [][]maptemplate.MapCell, blocks func(x, y int) bool) map[[2]int]bool {
	h, w := len(cells), len(cells[0])
	seen := map[[2]int]bool{}
	var queue [][2]int
	for y := range h {
		for x := range w {
			if (x == 0 || y == 0 || x == w-1 || y == h-1) && !blocks(x, y) {
				seen[[2]int{x, y}] = true
				queue = append(queue, [2]int{x, y})
			}
		}
	}
	for len(queue) > 0 {
		c := queue[0]
		queue = queue[1:]
		for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			n := [2]int{c[0] + d[0], c[1] + d[1]}
			if n[0] < 0 || n[1] < 0 || n[0] >= w || n[1] >= h || seen[n] || blocks(n[0], n[1]) {
				continue
			}
			seen[n] = true
			queue = append(queue, n)
		}
	}
	return seen
}

func TestTileIndex_範囲の置物と後から足した置物だけを置物のあるマスとして返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	at := func(x consts.Tile) plane.Coord[consts.Tile] { return plane.Coord[consts.Tile]{X: x} }
	for _, x := range []consts.Tile{1, 7} {
		_, err := lifecycle.SpawnProp(world, "window", x, 0)
		require.NoError(t, err)
	}
	ix := &tileIndex{world: world, loX: 0, hiX: 5}
	before := map[consts.Tile]bool{}
	for _, x := range []consts.Tile{1, 2, 3, 7} {
		before[x] = ix.hasProp(at(x))
	}

	prop, err := lifecycle.SpawnProp(world, "window", 2, 0)
	require.NoError(t, err)
	ix.addProp(prop, at(2))
	tile, err := lifecycle.SpawnTile(world, "dirt", 3, 0, new(0))
	require.NoError(t, err)
	ix.addProp(tile, at(3))
	edge, err := lifecycle.SpawnProp(world, "window", 5, 0)
	require.NoError(t, err)
	ix.addProp(edge, at(5))
	after := map[consts.Tile]bool{}
	for _, x := range []consts.Tile{1, 2, 3, 5, 7} {
		after[x] = ix.hasProp(at(x))
	}

	assert.Equal(t, map[consts.Tile]bool{1: true, 2: false, 3: false, 7: false}, before, "範囲の外の x=7 の置物は拾わない")
	assert.Equal(t, map[consts.Tile]bool{1: true, 2: true, 3: false, 5: false, 7: false}, after, "置物でないタイルと、範囲の端 hiX の外の置物は足さない")
}

func TestTileIndex_索引を作る前に足した置物は作るときの走査が拾う(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	ix := &tileIndex{world: world, loX: 0, hiX: 5}
	prop, err := lifecycle.SpawnProp(world, "window", 2, 0)
	require.NoError(t, err)
	ix.addProp(prop, plane.Coord[consts.Tile]{X: 2})
	assert.True(t, ix.hasProp(plane.Coord[consts.Tile]{X: 2}))
}

// TestFacilityTemplates_家と宿の備え付けは出る絵と出ない絵がある は家と宿の絵を部品まで展開し、暖炉が0か1つで、
// seed によって出る絵と出ない絵の両方があることを確かめる。家は寝心地を持つ寝床も、ある絵と無い絵の両方がある。
// 備え付けが家ごとに違うことが、家を探す理由になる
func TestFacilityTemplates_家と宿の備え付けは出る絵と出ない絵がある(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	loader, err := maptemplate.FacilityTemplates()
	require.NoError(t, err)

	bedding := map[string]bool{}
	props := raw.PtrSlice(raws.Props)
	for i := range props {
		bedding[string(props[i].Id)] = props[i].Bedding != nil
	}

	for _, fac := range []rawschema.FacilityId{"house", "ryokan", "minshuku"} {
		fireplaceCounts := map[int]bool{}
		hasBeds := map[bool]bool{}
		for _, name := range loader.FacilityChunkNames(fac) {
			chunks, err := loader.GetChunks(name)
			require.NoError(t, err)
			for _, chunk := range chunks {
				if chunk.Facility != fac {
					continue
				}
				for seed := range uint64(20) {
					cells, err := chunk.ExpandWithPlacements(loader, seed)
					require.NoError(t, err)
					fireplaces, beds := 0, 0
					for _, row := range cells {
						for _, c := range row {
							if c.Prop == "fireplace" {
								fireplaces++
							}
							if bedding[c.Prop] {
								beds++
							}
						}
					}
					fireplaceCounts[fireplaces] = true
					hasBeds[beds > 0] = true
				}
			}
		}
		assert.Equal(t, map[int]bool{0: true, 1: true}, fireplaceCounts, fac)
		if fac == "house" {
			assert.Equal(t, map[bool]bool{false: true, true: true}, hasBeds, fac)
		}
	}
}

func TestSpawnFacility_床の物を引く回数に倍率を掛ける(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		multiplier float64
		want       int
	}{
		{"倍率1は回数のまま", 1, 4},
		{"倍率0.5は半分", 0.5, 2},
		{"倍率2は倍", 2, 8},
		{"倍率0は置かない", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			raws := world.Resources.RawMaster
			groups := append(slices.Clone(*raws.ItemGroups), rawschema.ItemGroup{
				Id:      "test_item_group",
				Entries: []rawschema.ItemGroupEntry{{Id: "healing_potion", Weight: 1, Pack: "1d1"}},
			})
			raws.ItemGroups = &groups
			world.Resources.RawMaster = raws
			cells := [][]maptemplate.MapCell{{{Terrain: "floor_linoleum", ItemGroup: "test_item_group", ItemCount: 4}}}
			g := chunkGeom{chunkW: 1, chunkH: 1, tiles: &tileIndex{world: world, loX: 0, hiX: 1}}

			_, _, err := spawnFacility(world, g, cells, 0, 0, "store", raw.MinDanger, 1, gc.FacilityParams{LootMultiplier: tt.multiplier})
			require.NoError(t, err)

			got := []rawschema.ItemId{}
			q := ecs.NewFilter1[gc.LocationOnField](world.ECS).Query()
			for q.Next() {
				if world.Components.Item.Has(q.Entity()) {
					got = append(got, world.Components.ItemSource.Get(q.Entity()).ID)
				}
			}
			assert.Equal(t, slices.Repeat([]rawschema.ItemId{"healing_potion"}, tt.want), got)
		})
	}
}

func TestSpawnFacility_敵のマスに倍率を確率として掛ける(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		multiplier float64
		want       int
	}{
		{"倍率1は敵のマスに置く", 1, 1},
		{"倍率0は置かない", 0, 0},
		{"倍率2でも1マスに1体", 2, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			cells := [][]maptemplate.MapCell{{{Terrain: "floor_linoleum", Being: true}}}
			g := chunkGeom{chunkW: 1, chunkH: 1, tiles: &tileIndex{world: world, loX: 0, hiX: 1}}

			_, _, err := spawnFacility(world, g, cells, 0, 0, "store", raw.MinDanger, 1, gc.FacilityParams{LootMultiplier: 1, EnemyMultiplier: tt.multiplier})
			require.NoError(t, err)

			got := 0
			q := ecs.NewFilter1[gc.FactionEnemy](world.ECS).Query()
			for q.Next() {
				got++
			}
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReplaceWrecks_施設のマスの残骸だけを車体が施設に収まる所へ置き換える(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		area        query.TileSet
		wantVehicle bool
	}{
		{name: "車体が施設に収まれば乗り物にする", area: query.TileSet{{X: 5, Y: 5}: true, {X: 5, Y: 6}: true}, wantVehicle: true},
		{name: "車体が施設からはみ出すなら残骸を消すだけにする", area: query.TileSet{{X: 5, Y: 5}: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 0, Y: 0}, "ash")
			require.NoError(t, err)
			inside, err := lifecycle.SpawnProp(world, "broken_bicycle", 5, 5)
			require.NoError(t, err)
			outside, err := lifecycle.SpawnProp(world, "broken_bicycle", 20, 5)
			require.NoError(t, err)

			require.NoError(t, replaceWrecks(world, tt.area, rand.New(rand.NewPCG(1, 0x7))))

			vehicles := query.VehiclesOnStage(world)
			tiles := make([]plane.Coord[consts.Tile], 0, 2*len(vehicles))
			for _, v := range vehicles {
				tiles = append(tiles, query.BodyTiles(world, v)...)
			}
			want := []plane.Coord[consts.Tile]{}
			if tt.wantVehicle {
				want = []plane.Coord[consts.Tile]{{X: 5, Y: 5}, {X: 5, Y: 6}}
			}
			assert.ElementsMatch(t, want, tiles, "車体は施設のマスの中だけ")
			assert.Equal(t, []bool{false, true}, []bool{world.ECS.Alive(inside), world.ECS.Alive(outside)}, "施設の外の残骸は残る")
		})
	}
}
