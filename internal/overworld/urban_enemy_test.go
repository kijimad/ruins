package overworld

import (
	"math/rand/v2"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 特定のテーブル id は綴りを追うだけになるので固定しない。
func TestUrbanEnemyTableFor_施設行の敵テーブルを引く(t *testing.T) {
	t.Parallel()

	master := testutil.InitTestWorld(t).Resources.RawMaster

	et, err := urbanEnemyTableFor(master, "clinic")
	require.NoError(t, err)
	assert.NotEmpty(t, et.Id, "施設行の enemyTable が指すテーブルを引く")

	_, err = urbanEnemyTableFor(master, "unknown_facility")
	require.Error(t, err, "未登録の施設は silent フォールバックせず error")
}

func TestUrbanEnemyTableFor_敵テーブルが実在しなければerror(t *testing.T) {
	t.Parallel()

	master := testutil.InitTestWorld(t).Resources.RawMaster
	master.Facilities = &[]rawschema.Facility{
		{Id: "clinic", EnemyTable: "no_such_table"},
	}

	_, err := urbanEnemyTableFor(master, "clinic")
	require.Error(t, err, "enemyTable が実在しなければ設定ミスとして error")
}

func TestFacilities_全施設が敵テーブルを引ける(t *testing.T) {
	t.Parallel()

	master := testutil.InitTestWorld(t).Resources.RawMaster
	facilities := raw.PtrSlice(master.Facilities)
	require.NotEmpty(t, facilities, "施設が定義されている")
	for _, f := range facilities {
		_, err := urbanEnemyTableFor(master, f.Id)
		assert.NoErrorf(t, err, "施設 %q の enemyTable が引ける", f.Id)
	}
}

func TestSpawnUrbanEnemies_敵の数のダイスに倍率を掛ける(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		multiplier float64
		want       int
	}{
		{"倍率1はダイスの目のまま", 1, 4},
		{"倍率0.5は半分", 0.5, 2},
		{"倍率2は倍", 2, 8},
		{"倍率0は湧かせない", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			g := chunkGeom{chunkW: 10, chunkH: 10}
			noWall := func(_, _ consts.Tile) bool { return false }

			require.NoError(t, spawnUrbanEnemies(world, g, rand.New(rand.NewPCG(1, 1)), random.MustParseDice("4d1"), tt.multiplier, "store", raw.MinDanger, noWall, map[plane.Coord[consts.Tile]]bool{}))

			got := 0
			q := ecs.NewFilter1[gc.FactionEnemy](world.ECS).Query()
			for q.Next() {
				got++
			}
			assert.Equal(t, tt.want, got)
		})
	}
}
