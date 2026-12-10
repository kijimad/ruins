package states_test

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/dungeon"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/overworld"
	gs "github.com/kijimaD/ruins/internal/states"
	"github.com/kijimaD/ruins/internal/vrt"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/require"
)

// BenchmarkOverworldStart は新規開始で地上の帯を生成する実時間を測る。生成は帯のマスの数と置く物の数で重くなるので、
// チャンクの大きさや帯の枚数を変えたときの見張りにする。gridEnts は生成した帯で GridElement を持つエンティティの数
func BenchmarkOverworldStart(b *testing.B) {
	var gridEnts int
	for range b.N {
		b.StopTimer()
		world := vrt.InitReplayWorld(b)
		st, err := gs.NewOverworldState(mapplanner.PlannerTypeOverworldField, dungeon.DungeonOverworld, &overworld.NewGameParams{RunSeed: 6})()
		require.NoError(b, err)
		b.StartTimer()
		_, err = es.Init(st, world)
		require.NoError(b, err)
		b.StopTimer()
		q := ecs.NewFilter1[gc.GridElement](world.ECS).Query()
		gridEnts = q.Count()
		q.Close()
		b.StartTimer()
	}
	b.ReportMetric(float64(gridEnts), "gridEnts")
}

// BenchmarkOverworldTurn は地上で待機して1ターン進める実時間を測る。タイルを全て走査する処理は帯のマスの数で
// 重くなるので、チャンクの大きさや帯の枚数を変えたときの見張りにする
func BenchmarkOverworldTurn(b *testing.B) {
	world := vrt.InitReplayWorld(b)
	st, err := gs.NewOverworldState(mapplanner.PlannerTypeOverworldField, dungeon.DungeonOverworld, &overworld.NewGameParams{RunSeed: 6})()
	require.NoError(b, err)
	sm, err := es.Init(st, world)
	require.NoError(b, err)
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return gs.ActionWait, true }
	for range 5 {
		require.NoError(b, sm.Update(world))
	}
	b.ResetTimer()
	for range b.N {
		player, err := query.GetPlayerEntity(world)
		require.NoError(b, err)
		require.False(b, world.Components.Dead.Has(player), "1ターンで最大 HP を超えるダメージを受けて倒れた")
		hp := world.Components.HP.Get(player)
		hp.Current = hp.Max
		refillLights(world)

		start := query.GetTurnState(world).TurnNumber
		for query.GetTurnState(world).TurnNumber == start {
			require.NoError(b, sm.Update(world))
		}
	}
}
