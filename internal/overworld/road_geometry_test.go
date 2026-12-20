package overworld

import (
	"slices"
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRoadChunkSegs(t *testing.T) {
	t.Parallel()
	// チャンク (1,2) の中心は (36,60)。幅4の帯は中心線の -2 から +1 なので、中心の四角は 34 から 37。
	// 出入り口の辺はチャンクの縁の外へ1マス延びる
	c := plane.Coord[consts.Chunk]{X: 1, Y: 2}
	tests := []struct {
		name  string
		ports []lanedPort
		want  []roadSeg
	}{
		{"縁の中央の出入り口は中心の四角を含めて縁の外まで伸ばす", []lanedPort{{dir: RoadN, at: 12}, {dir: RoadE, at: 12}}, []roadSeg{
			{orient: orientVertical, fixed: 36, lo: 47, hi: 61},
			{orient: orientHorizontal, fixed: 60, lo: 34, hi: 48},
		}},
		{"縁の中央から外れた出入り口だけなら、その列のまま中心の行まで伸ばす", []lanedPort{{dir: RoadS, at: urbanStreetW / 2}}, []roadSeg{
			{orient: orientVertical, fixed: 24 + urbanStreetW/2, lo: 58, hi: 72},
		}},
		{"西から来て門の列で南へ折れる道は、門の列で折れて中心まで伸びない", []lanedPort{{dir: RoadW, at: 12}, {dir: RoadS, at: urbanStreetW / 2}}, []roadSeg{
			{orient: orientHorizontal, fixed: 60, lo: 23, hi: 24 + urbanStreetW/2 + 1},
			{orient: orientVertical, fixed: 24 + urbanStreetW/2, lo: 58, hi: 72},
		}},
		{"東西に抜ける道に門の列で北から入る丁字路は、門の列で交わる", []lanedPort{{dir: RoadW, at: 12}, {dir: RoadE, at: 12}, {dir: RoadN, at: urbanStreetW / 2}}, []roadSeg{
			{orient: orientHorizontal, fixed: 60, lo: 23, hi: 24 + urbanStreetW/2 + 1},
			{orient: orientHorizontal, fixed: 60, lo: 24 + urbanStreetW/2 - 2, hi: 48},
			{orient: orientVertical, fixed: 24 + urbanStreetW/2, lo: 47, hi: 61},
		}},
		{"南北の出入り口が別の列なら、中心の列で折れる", []lanedPort{{dir: RoadN, at: 12}, {dir: RoadS, at: urbanStreetW / 2}}, []roadSeg{
			{orient: orientVertical, fixed: 36, lo: 47, hi: 61},
			{orient: orientVertical, fixed: 24 + urbanStreetW/2, lo: 58, hi: 72},
			{orient: orientHorizontal, fixed: 60, lo: 24 + urbanStreetW/2 - 2, hi: 37},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, roadChunkSegs(c, tt.ports, roadHub(tt.ports, 24, 24), 4, 24, 24))
		})
	}
}

func TestRoadHub_種類の違う道は同じ点で折れ狭い道が広い道の折れる所まで届く(t *testing.T) {
	t.Parallel()
	c := plane.Coord[consts.Chunk]{X: 1, Y: 2}
	trunk := []lanedPort{{dir: RoadW, at: 12}, {dir: RoadN, at: urbanStreetW / 2}}
	lane := []lanedPort{{dir: RoadE, at: 7}}
	hub := roadHub(append(slices.Clone(trunk), lane...), 24, 24)
	assert.Equal(t, plane.Coord[consts.Tile]{X: urbanStreetW / 2, Y: 12}, hub)

	// 幹線は門の列で北へ折れ、砂利道は東の縁から門の列まで来て、中心の行の幹線へ折れる
	assert.Equal(t, []roadSeg{
		{orient: orientHorizontal, fixed: 60, lo: 23, hi: 24 + urbanStreetW/2 + 2},
		{orient: orientVertical, fixed: 24 + urbanStreetW/2, lo: 47, hi: 62},
	}, roadChunkSegs(c, trunk, hub, 6, 24, 24))
	assert.Equal(t, []roadSeg{
		{orient: orientHorizontal, fixed: 55, lo: 24 + urbanStreetW/2 - 2, hi: 48},
		{orient: orientVertical, fixed: 24 + urbanStreetW/2, lo: 53, hi: 61},
	}, roadChunkSegs(c, lane, hub, 4, 24, 24))
}

// TestRoadSegsAt_門の列で折れる幹線のチャンクでは砂利道も同じ列で折れて幹線に重なる は、西から来て区域の門の列で南へ折れる幹線と、
// 東の集落へ向かう砂利道が同じチャンクにあるとき、砂利道が幹線の折れる四角まで来て、間に土を残さないことを固定する
func TestRoadSegsAt_門の列で折れる幹線のチャンクでは砂利道も同じ列で折れて幹線に重なる(t *testing.T) {
	t.Parallel()
	raws := testutil.InitTestWorld(t).Resources.RawMaster
	c := plane.Coord[consts.Chunk]{X: 3, Y: -8}
	ports, ok := roadAt(raws, 7, c, 15, 0, DefaultGenParams(raws).WideArea)
	require.True(t, ok)
	require.ElementsMatch(t, []roadPort{
		{dir: RoadW, road: "highway"},
		{dir: RoadS, lane: laneGate, road: "highway"},
		{dir: RoadE, lane: laneEntrance, road: "gravel_road"},
	}, ports, "前提: 西から来る幹線が門の列で南へ折れ、東へ砂利道が出る")

	classes, ok, err := roadSegsAt(raws, 7, c, 15, 0, 30, 30, DefaultGenParams(raws).WideArea)
	require.NoError(t, err)
	require.True(t, ok)
	got := map[consts.Tile][]roadSeg{}
	for _, k := range classes {
		got[k.spec.width] = k.segs
	}
	// 門の列はチャンクの西の縁 90 から 5 の 95。幹線は幅 10 で 95 の四角の東の端 99 まで、砂利道は幅 4 で 93 から東の縁まで
	assert.Equal(t, map[consts.Tile][]roadSeg{
		10: {
			{orient: orientHorizontal, fixed: -225, lo: 89, hi: 99},
			{orient: orientVertical, fixed: 95, lo: -230, hi: -210},
		},
		4: {
			{orient: orientHorizontal, fixed: -226, lo: 93, hi: 120},
			{orient: orientVertical, fixed: 95, lo: -228, hi: -224},
		},
	}, got)
}

func TestRoadHub_南北の出入り口が別の列なら幅の広い道の列で折れる(t *testing.T) {
	t.Parallel()
	got := map[string]plane.Coord[consts.Tile]{
		"門へ折れる幹線と南の集落への砂利道": roadHub([]lanedPort{{dir: RoadW, at: 15, width: 10}, {dir: RoadN, at: urbanStreetW / 2, width: 10}, {dir: RoadS, at: 9, width: 4}}, 30, 30),
		"幹線どうしが別の列":         roadHub([]lanedPort{{dir: RoadN, at: 15, width: 10}, {dir: RoadS, at: urbanStreetW / 2, width: 10}}, 30, 30),
	}
	assert.Equal(t, map[string]plane.Coord[consts.Tile]{
		"門へ折れる幹線と南の集落への砂利道": {X: urbanStreetW / 2, Y: 15},
		"幹線どうしが別の列":         {X: 15, Y: 15},
	}, got)
}

// TestRoadHub_縁の近くの狭い道で折れても広い道の四角は縁からはみ出さない は、南北に抜ける幹線のチャンクへ東の出入り口から北や南の
// 縁の近くで砂利道が入るとき、折れる点を幹線の半幅まで内へ寄せることと、門の列で折れる点は動かないことを固定する
func TestRoadHub_縁の近くの狭い道で折れても広い道の四角は縁からはみ出さない(t *testing.T) {
	t.Parallel()
	got := map[string]plane.Coord[consts.Tile]{
		"北の縁の近く": roadHub([]lanedPort{{dir: RoadN, at: 15, width: 10}, {dir: RoadS, at: 15, width: 10}, {dir: RoadE, at: 2, width: 4}}, 30, 30),
		"南の縁の近く": roadHub([]lanedPort{{dir: RoadN, at: 15, width: 10}, {dir: RoadS, at: 15, width: 10}, {dir: RoadE, at: 28, width: 4}}, 30, 30),
		"門の列":    roadHub([]lanedPort{{dir: RoadW, at: 15, width: 10}, {dir: RoadN, at: urbanStreetW / 2, width: 10}}, 30, 30),
	}
	assert.Equal(t, map[string]plane.Coord[consts.Tile]{
		"北の縁の近く": {X: 15, Y: 5},
		"南の縁の近く": {X: 15, Y: 25},
		"門の列":    {X: urbanStreetW / 2, Y: 15},
	}, got)
}
