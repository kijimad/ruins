package overworld

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAreaAt_区域だけが区域ごとのキーを持つ(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	const runSeed uint64 = 12345
	const cols consts.Chunk = 7
	var wasteland, urban, crash int
	for y := consts.Chunk(-80); y < 10; y++ {
		for x := range cols {
			c := consts.Coord[consts.Chunk]{X: x, Y: y}
			area := AreaAt(raws, runSeed, c, cols, 0)
			switch chunkTypeAt(raws, runSeed, c, cols, 0) {
			case chunkCrashSite:
				crash++
				assert.Equal(t, Area{Name: "Crash Site"}, area)
			case chunkUrban:
				urban++
				r, _ := districtAt(raws, runSeed, c, cols, 0)
				assert.Equal(t, AreaKey{District: r.kind.Id, Anchor: r.anchor}, area.Key, "区域の種類と原点で区域を区別する")
				assert.Equal(t, i18n.Msgid(r.kind.Name), area.Name)
				l := r.local(c)
				assert.Equal(t, r.builds(l), area.Building != "", "%v の建物の名前", c)
			case chunkWasteland:
				wasteland++
				names := map[terrainKind]i18n.Msgid{terrainOpen: "Wasteland", terrainForest: "Forest", terrainLake: "Lake"}
				kind, _ := shownTerrainAt(raws, runSeed, c, cols, 0)
				assert.Equal(t, Area{Name: names[kind]}, area)
			case chunkRoad:
				wasteland++
				assert.Equal(t, Area{Name: "Wasteland"}, area)
			case chunkSettlement, chunkLandmark:
				assert.Equal(t, AreaKey{}, area.Key, "小さな場所はスプラッシュを出さない")
				assert.NotEmpty(t, area.Name)
				assert.Empty(t, area.Building)
			}
		}
	}
	require.Positive(t, urban, "区域のチャンクがある")
	require.Positive(t, wasteland, "荒れ地のチャンクがある")
	assert.Equal(t, 1, crash, "墜落現場は開始チャンクの1つだけ")
}

// TestPlayerArea_オーバーワールド以外ならfalse は、現ステージが帯データを持たない間は
// マクロ地図のスプラッシュ判定を走らせないことを固定する。
func TestPlayerArea_オーバーワールド以外ならfalse(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)

	_, ok := PlayerArea(world)
	assert.False(t, ok)
}

// TestPlayerArea_帯はあってもプレイヤーが居なければfalse は、帯データはあっても
// プレイヤーが居ない間は区域を引けないことを固定する。
func TestPlayerArea_帯はあってもプレイヤーが居なければfalse(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	query.EnsureSeamlessBand(world)

	_, ok := PlayerArea(world)
	assert.False(t, ok, "プレイヤーが居ない")
}

// TestPlayerArea_プレイヤーが居てもChunkWが未確定ならfalse は、ゼロ除算を防ぐガードが
// 効いていることを固定する。ガードが外れると ChunkW==0 での除算で panic する。
func TestPlayerArea_プレイヤーが居てもChunkWが未確定ならfalse(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	require.NoError(t, NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, testChunkW, testChunkH, testCols, testRows), &NewGameParams{RunSeed: 99}).Start(world))
	query.GetSeamlessBand(world).ChunkW = 0

	_, ok := PlayerArea(world)
	assert.False(t, ok, "ChunkWが未確定")
}

// TestPlayerArea_プレイヤーの帯ローカル座標から区域を返す は、帯が確定した後は
// プレイヤーの帯ローカル座標をチャンク座標に変換して AreaAt を直接呼んだ場合と同じ区域を返すことを固定する。
func TestPlayerArea_プレイヤーの帯ローカル座標から区域を返す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	require.NoError(t, NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("o", 0, testChunkW, testChunkH, testCols, testRows), &NewGameParams{RunSeed: 99}).Start(world))

	sb := query.GetSeamlessBand(world)
	require.NotNil(t, sb)
	tile, ok := query.PlayerBandTile(world)
	require.True(t, ok)
	wantCoord := consts.Coord[consts.Chunk]{X: consts.Chunk(int(tile.X) / int(sb.ChunkW)), Y: sb.AbsChunkRow(tile.Y)}
	want := AreaAt(world.Resources.RawMaster, sb.RunSeed, wantCoord, sb.Cols, sb.SpawnChunkY())

	got, ok := PlayerArea(world)
	require.True(t, ok)
	assert.Equal(t, want, got)
}
