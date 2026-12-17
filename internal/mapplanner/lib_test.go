package mapplanner

import (
	"math/rand/v2"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/stretchr/testify/assert"
)

func TestPlannerTypeByName_絵を使わない間取りを名前で引ける(t *testing.T) {
	t.Parallel()

	pt, ok := PlannerTypeByName(*CreateTestRawMaster(), "small_room")
	assert.True(t, ok)
	assert.Equal(t, "small_room", pt.Name)
}

func TestPlannerTypeByName_絵の間取りも名前で引ける(t *testing.T) {
	t.Parallel()

	pt, ok := PlannerTypeByName(*CreateTestRawMaster(), "debug_town")
	assert.True(t, ok)
	assert.Equal(t, "debug_town", pt.Name)
}

func TestPlannerTypeByName_存在しない名前はfalseを返す(t *testing.T) {
	t.Parallel()

	pt, ok := PlannerTypeByName(*CreateTestRawMaster(), "存在しないプランナー")
	assert.False(t, ok)
	assert.Equal(t, PlannerType{}, pt)
}

// newRandomPositionNearTestPlan は randomPositionNear 検証用の5x5全壁マップを作る。
// 中心タイルだけを floor / wall で使い分けられるよう呼び出し側に委ねる
func newRandomPositionNearTestPlan(centerFloor bool, centerX, centerY consts.Tile) *MetaPlan {
	width, height := consts.Tile(5), consts.Tile(5)
	tiles := make([]rawschema.Tile, int(width)*int(height))
	plan := &MetaPlan{
		Level: gc.Level{
			TileWidth:  width,
			TileHeight: height,
		},
		Tiles:     tiles,
		RawMaster: CreateTestRawMaster(),
		RNG:       rand.New(rand.NewPCG(1, 2)),
	}
	for i := range tiles {
		tiles[i] = plan.GetTile("wall")
	}
	if centerFloor {
		idx := plan.Level.CoordToIndex(plane.Coord[consts.Tile]{X: centerX, Y: centerY})
		tiles[idx] = plan.GetTile("floor")
	}
	return plan
}

func TestMetaPlan_randomPositionNear_中心が部屋内かつスポーン可能なら座標を返す(t *testing.T) {
	t.Parallel()

	centerX, centerY := consts.Tile(2), consts.Tile(2)
	plan := newRandomPositionNearTestPlan(true, centerX, centerY)
	room := gc.Rect{Min: plane.Coord[consts.Tile]{X: 1, Y: 1}, Max: plane.Coord[consts.Tile]{X: 3, Y: 3}}

	// radius=0 なので候補座標は常に中心そのものになり、乱数に依存せず決定的に検証できる
	tx, ty, ok := plan.randomPositionNear(centerX, centerY, 0, room, w.World{}, 1)
	assert.True(t, ok)
	assert.Equal(t, centerX, tx)
	assert.Equal(t, centerY, ty)
}

func TestMetaPlan_randomPositionNear_スポーン不可なタイルなら試行回数内で失敗する(t *testing.T) {
	t.Parallel()

	centerX, centerY := consts.Tile(2), consts.Tile(2)
	plan := newRandomPositionNearTestPlan(false, centerX, centerY) // 中心を壁のままにする
	room := gc.Rect{Min: plane.Coord[consts.Tile]{X: 1, Y: 1}, Max: plane.Coord[consts.Tile]{X: 3, Y: 3}}

	tx, ty, ok := plan.randomPositionNear(centerX, centerY, 0, room, w.World{}, 3)
	assert.False(t, ok)
	assert.Equal(t, consts.Tile(0), tx)
	assert.Equal(t, consts.Tile(0), ty)
}

func TestMetaPlan_randomPositionNear_部屋の範囲外の座標は候補から除外する(t *testing.T) {
	t.Parallel()

	// 中心(0,0)は床にしてスポーン可能にするが、部屋の範囲外なので選ばれてはいけない
	centerX, centerY := consts.Tile(0), consts.Tile(0)
	plan := newRandomPositionNearTestPlan(true, centerX, centerY)
	room := gc.Rect{Min: plane.Coord[consts.Tile]{X: 1, Y: 1}, Max: plane.Coord[consts.Tile]{X: 3, Y: 3}}

	tx, ty, ok := plan.randomPositionNear(centerX, centerY, 0, room, w.World{}, 3)
	assert.False(t, ok)
	assert.Equal(t, consts.Tile(0), tx)
	assert.Equal(t, consts.Tile(0), ty)
}

// newEdgeTileTestPlan は境界判定検証用の3x3マップを作る。全タイルを floor にする
func newEdgeTileTestPlan() *MetaPlan {
	width, height := consts.Tile(3), consts.Tile(3)
	plan := &MetaPlan{
		Level: gc.Level{
			TileWidth:  width,
			TileHeight: height,
		},
		Tiles:     make([]rawschema.Tile, int(width)*int(height)),
		RawMaster: CreateTestRawMaster(),
	}
	for i := range plan.Tiles {
		plan.Tiles[i] = plan.GetTile(consts.TileNameFloor)
	}
	return plan
}

func TestMetaPlan_UpTile_上端は地図の外の通れないタイルを返す(t *testing.T) {
	t.Parallel()

	plan := newEdgeTileTestPlan()
	topIdx := plan.Level.CoordToIndex(plane.Coord[consts.Tile]{X: 1, Y: 0})

	tile := plan.UpTile(topIdx)

	assert.Equal(t, rawschema.Tile{}, tile)
}

func TestMetaPlan_UpTile_境界外でなければ上のタイルを返す(t *testing.T) {
	t.Parallel()

	plan := newEdgeTileTestPlan()
	centerIdx := plan.Level.CoordToIndex(plane.Coord[consts.Tile]{X: 1, Y: 1})

	tile := plan.UpTile(centerIdx)

	assert.Equal(t, plan.GetTile(consts.TileNameFloor), tile)
}

func TestMetaPlan_DownTile_下端は地図の外の通れないタイルを返す(t *testing.T) {
	t.Parallel()

	plan := newEdgeTileTestPlan()
	bottomIdx := plan.Level.CoordToIndex(plane.Coord[consts.Tile]{X: 1, Y: 2})

	tile := plan.DownTile(bottomIdx)

	assert.Equal(t, rawschema.Tile{}, tile)
}

func TestMetaPlan_DownTile_境界外でなければ下のタイルを返す(t *testing.T) {
	t.Parallel()

	plan := newEdgeTileTestPlan()
	centerIdx := plan.Level.CoordToIndex(plane.Coord[consts.Tile]{X: 1, Y: 1})

	tile := plan.DownTile(centerIdx)

	assert.Equal(t, plan.GetTile(consts.TileNameFloor), tile)
}

func TestMetaPlan_LeftTile_左端は地図の外の通れないタイルを返す(t *testing.T) {
	t.Parallel()

	plan := newEdgeTileTestPlan()
	leftIdx := plan.Level.CoordToIndex(plane.Coord[consts.Tile]{X: 0, Y: 1})

	tile := plan.LeftTile(leftIdx)

	assert.Equal(t, rawschema.Tile{}, tile)
}

func TestMetaPlan_LeftTile_境界外でなければ左のタイルを返す(t *testing.T) {
	t.Parallel()

	plan := newEdgeTileTestPlan()
	centerIdx := plan.Level.CoordToIndex(plane.Coord[consts.Tile]{X: 1, Y: 1})

	tile := plan.LeftTile(centerIdx)

	assert.Equal(t, plan.GetTile(consts.TileNameFloor), tile)
}

func TestMetaPlan_RightTile_右端は地図の外の通れないタイルを返す(t *testing.T) {
	t.Parallel()

	plan := newEdgeTileTestPlan()
	rightIdx := plan.Level.CoordToIndex(plane.Coord[consts.Tile]{X: 2, Y: 1})

	tile := plan.RightTile(rightIdx)

	assert.Equal(t, rawschema.Tile{}, tile)
}

func TestMetaPlan_RightTile_境界外でなければ右のタイルを返す(t *testing.T) {
	t.Parallel()

	plan := newEdgeTileTestPlan()
	centerIdx := plan.Level.CoordToIndex(plane.Coord[consts.Tile]{X: 1, Y: 1})

	tile := plan.RightTile(centerIdx)

	assert.Equal(t, plan.GetTile(consts.TileNameFloor), tile)
}

func TestMetaPlan_existPlannedEntityOnTile_計画済みの種類ごとに座標が重なれば真を返す(t *testing.T) {
	t.Parallel()

	pos := plane.Coord[consts.Tile]{X: 2, Y: 3}
	tests := []struct {
		name string
		plan MetaPlan
	}{
		{"次のポータル", MetaPlan{NextPortals: []plane.Coord[consts.Tile]{pos}}},
		{"NPC", MetaPlan{NPCs: []NPCSpec{{Coord: pos}}}},
		{"アイテム", MetaPlan{Items: []ItemSpec{{Coord: pos}}}},
		{"Prop", MetaPlan{Props: []PropsSpec{{Coord: pos}}}},
		{"ドア", MetaPlan{Doors: []DoorSpec{{Coord: pos}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.True(t, tt.plan.existPlannedEntityOnTile(pos))
		})
	}
}

func TestMetaPlan_existPlannedEntityOnTile_座標が重ならなければ偽を返す(t *testing.T) {
	t.Parallel()

	other := plane.Coord[consts.Tile]{X: 9, Y: 9}
	plan := MetaPlan{
		NextPortals: []plane.Coord[consts.Tile]{other},
		NPCs:        []NPCSpec{{Coord: other}},
		Items:       []ItemSpec{{Coord: other}},
		Props:       []PropsSpec{{Coord: other}},
		Doors:       []DoorSpec{{Coord: other}},
	}
	assert.False(t, plan.existPlannedEntityOnTile(plane.Coord[consts.Tile]{X: 2, Y: 3}))
}

func TestMetaPlan_IsSpawnableTile(t *testing.T) {
	t.Parallel()

	pos := plane.Coord[consts.Tile]{X: 1, Y: 1}
	tests := []struct {
		name  string
		setup func(*MetaPlan)
		want  bool
	}{
		{"通行不可なタイルは偽", func(p *MetaPlan) {
			idx := p.Level.CoordToIndex(pos)
			p.Tiles[idx] = p.GetTile(consts.TileNameWall)
		}, false},
		{"計画済みエンティティがあれば偽", func(p *MetaPlan) {
			p.NPCs = []NPCSpec{{Coord: pos}}
		}, false},
		{"通行可能で計画済みエンティティが無ければ真", func(_ *MetaPlan) {}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			plan := newEdgeTileTestPlan()
			tt.setup(plan)
			assert.Equal(t, tt.want, plan.IsSpawnableTile(w.World{}, pos.X, pos.Y))
		})
	}
}

func TestMetaPlan_GetTile_RawMaster未設定ならpanicする(t *testing.T) {
	t.Parallel()

	plan := &MetaPlan{}

	assert.PanicsWithValue(t, "RawMaster is not set; tile generation from TOML is required", func() {
		plan.GetTile(consts.TileNameFloor)
	})
}

func TestMetaPlan_GetTile_存在しないタイル名ならpanicする(t *testing.T) {
	t.Parallel()

	plan := &MetaPlan{RawMaster: CreateTestRawMaster()}

	assert.PanicsWithValue(t, "tile generation error: key not found: no_such_tile in Tiles", func() {
		plan.GetTile("no_such_tile")
	})
}
