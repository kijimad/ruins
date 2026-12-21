package dungeon

import (
	"math/rand/v2"
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSelectPlanner(t *testing.T) {
	t.Parallel()

	t.Run("空のプールの場合はエラーを返す", func(t *testing.T) {
		t.Parallel()
		def := DungeonDefinition{
			name:        "テスト",
			plannerPool: []PlannerWeight{},
		}
		rng := rand.New(rand.NewPCG(12345, 0))
		_, err := def.SelectPlanner(rng)
		require.ErrorIs(t, err, errEmptyPlannerPool)
	})

	t.Run("単一要素のプールはその要素を返す", func(t *testing.T) {
		t.Parallel()
		def := DungeonDefinition{
			plannerPool: []PlannerWeight{
				{PlannerType: mapplanner.LayoutPlannerType("cave"), Weight: 1},
			},
		}
		rng := rand.New(rand.NewPCG(12345, 0))
		result, err := def.SelectPlanner(rng)
		require.NoError(t, err)
		assert.Equal(t, mapplanner.LayoutPlannerType("cave").Name, result.Name)
	})

	t.Run("重みに応じて選択される", func(t *testing.T) {
		t.Parallel()
		def := DungeonDefinition{
			plannerPool: []PlannerWeight{
				{PlannerType: mapplanner.LayoutPlannerType("forest"), Weight: 100},
				{PlannerType: mapplanner.LayoutPlannerType("cave"), Weight: 1},
			},
		}

		forestCount := 0
		caveCount := 0
		rng := rand.New(rand.NewPCG(12345, 0))
		for range 100 {
			result, err := def.SelectPlanner(rng)
			require.NoError(t, err)
			switch result.Name {
			case mapplanner.LayoutPlannerType("forest").Name:
				forestCount++
			case mapplanner.LayoutPlannerType("cave").Name:
				caveCount++
			}
		}

		// 森の方が多いはず
		assert.Greater(t, forestCount, caveCount)
	})

	t.Run("重みが0のみの場合はエラーを返す", func(t *testing.T) {
		t.Parallel()
		def := DungeonDefinition{
			name: "テスト",
			plannerPool: []PlannerWeight{
				{PlannerType: mapplanner.LayoutPlannerType("ruins"), Weight: 0},
				{PlannerType: mapplanner.LayoutPlannerType("cave"), Weight: 0},
			},
		}
		rng := rand.New(rand.NewPCG(12345, 0))
		_, err := def.SelectPlanner(rng)
		require.ErrorIs(t, err, errZeroPlannerWeight)
	})

	t.Run("同じシードで生成された初期状態のRNGでは同じ結果を返す", func(t *testing.T) {
		t.Parallel()
		def := DungeonDefinition{
			plannerPool: []PlannerWeight{
				{PlannerType: mapplanner.LayoutPlannerType("forest"), Weight: 1},
				{PlannerType: mapplanner.LayoutPlannerType("cave"), Weight: 1},
				{PlannerType: mapplanner.LayoutPlannerType("ruins"), Weight: 1},
			},
		}

		rng1 := rand.New(rand.NewPCG(12345, 0))
		result1, err := def.SelectPlanner(rng1)
		require.NoError(t, err)

		rng2 := rand.New(rand.NewPCG(12345, 0))
		result2, err := def.SelectPlanner(rng2)
		require.NoError(t, err)

		assert.Equal(t, result1.Name, result2.Name)
	})

	t.Run("異なるシードのRNGでは異なる結果を返す可能性がある", func(t *testing.T) {
		t.Parallel()
		def := DungeonDefinition{
			plannerPool: []PlannerWeight{
				{PlannerType: mapplanner.LayoutPlannerType("forest"), Weight: 1},
				{PlannerType: mapplanner.LayoutPlannerType("cave"), Weight: 1},
				{PlannerType: mapplanner.LayoutPlannerType("ruins"), Weight: 1},
			},
		}

		differentCount := 0
		for i := range 100 {
			rng1 := rand.New(rand.NewPCG(uint64(i), 0))
			result1, err := def.SelectPlanner(rng1)
			require.NoError(t, err)

			rng2 := rand.New(rand.NewPCG(uint64(i+1000), 0))
			result2, err := def.SelectPlanner(rng2)
			require.NoError(t, err)

			if result1.Name != result2.Name {
				differentCount++
			}
		}

		// 異なる結果が一定数あるはず
		assert.Greater(t, differentCount, 10)
	})
}

func TestNewOverworldDefinition_フィールドを保持する(t *testing.T) {
	t.Parallel()

	def := NewOverworldDefinition("テスト帯", 7, consts.Tile(30), consts.Tile(40), consts.Chunk(2), consts.Chunk(3))

	assert.Equal(t, "テスト帯", def.Name())
	assert.Equal(t, 7, def.BaseTemperature())
	chunkW, chunkH, cols, rows := def.BandShape()
	assert.Equal(t, consts.Tile(30), chunkW)
	assert.Equal(t, consts.Tile(40), chunkH)
	assert.Equal(t, consts.Chunk(2), cols)
	assert.Equal(t, consts.Chunk(3), rows)
}
