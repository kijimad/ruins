package overworld

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/testutil"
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
