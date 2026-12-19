package states_test

import (
	"fmt"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/overworld"
	gs "github.com/kijimaD/ruins/internal/states"
	"github.com/kijimaD/ruins/internal/vrt"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/require"
)

// benchDungeons はフレーム・ターンのベンチで使う実ダンジョンのビルダー。
var benchDungeons = []struct {
	name string
	bt   mapplanner.PlannerType
}{
	{"SmallRoom", mapplanner.LayoutPlannerType("small_room")},
	{"BigRoom", mapplanner.LayoutPlannerType("big_room")},
	{"Cave", mapplanner.LayoutPlannerType("cave")},
}

// BenchmarkDungeonFrame は実ダンジョンの1フレームを Update / Draw に分けて実時間を計測する。
//
// これで「Update 側の最適化（AIフェーズ等）が実フレームの何%をカバーするか」が分かる。
// 60fps のフレーム予算は約16.67ms/frame。
//
// 注意：steady-state（入力待ち）では TurnSystem は Player フェーズで待機し AI フェーズは走らない。
// つまり Update 計測は「通常プレイの Update（AIスパイクを含まない）」を表し、Draw との比が
// 通常プレイで描画が占める割合を示す。AIスパイク自体は BenchmarkProcessAll で別途計測している。
// Draw は塗り終えるまでを測る。CI の llvmpipe では塗りも CPU が担うので、GPU のある実機より描画の割合が大きく出る。
// custom metric "gridEnts" は GridElement を持つエンティティ数（≒タイル数）で、Draw のスケール要因。
func BenchmarkDungeonFrame(b *testing.B) {
	for i := range benchDungeons {
		bld := &benchDungeons[i]
		world := vrt.InitReplayWorld(b)
		sm, err := es.Init(&gs.DungeonState{NewFloor: &dungeon.Floor{Name: dungeon.DebugID, Depth: 1, Planner: bld.bt}}, world)
		require.NoError(b, err)
		for range 5 {
			require.NoError(b, sm.Update(world))
		}
		screen := ebiten.NewImage(consts.GameWidth, consts.GameHeight)
		pix := make([]byte, 4*consts.GameWidth*consts.GameHeight)

		countQuery := ecs.NewFilter1[gc.GridElement](world.ECS).Query()
		gridEnts := float64(countQuery.Count())
		countQuery.Close()

		b.Run(bld.name+"/Update", func(b *testing.B) {
			for range b.N {
				require.NoError(b, sm.Update(world))
			}
			b.ReportMetric(gridEnts, "gridEnts")
		})
		b.Run(bld.name+"/Draw", func(b *testing.B) {
			for range b.N {
				drawFrame(b, &sm, world, screen, pix)
			}
			b.ReportMetric(gridEnts, "gridEnts")
		})
	}
}

// BenchmarkTurn は実ダンジョンで1ゲームターン全体の実時間を測る。Input.Source に待機アクションを流し、
// 入力処理も TurnSystem も含む実フレーム sm.Update を、ターン番号が1つ進むまで回す。内部を直接いじらず
// 実プレイと同じ経路でターンを進めるので、入力・行動・AI・ターン末を丸ごと計測できる。
//
// 反復ごとにワールドが1ターン進み状態は累積する。実プレイの流れを測るため毎回リセットしない。
func BenchmarkTurn(b *testing.B) {
	for i := range benchDungeons {
		bld := &benchDungeons[i]
		world := vrt.InitReplayWorld(b)
		sm, err := es.Init(&gs.DungeonState{NewFloor: &dungeon.Floor{Name: dungeon.DebugID, Depth: 1, Planner: bld.bt}}, world)
		require.NoError(b, err)
		// 毎フレーム待機を供給し、プレイヤーが行動してターンが進むようにする
		world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return gs.ActionWait, true }
		for range 5 {
			require.NoError(b, sm.Update(world))
		}

		b.Run(bld.name, func(b *testing.B) {
			for range b.N {
				// 回す回数は b.N で決まり、長く回すと敵に倒されて死亡画面へ移る。ターンごとに HP を戻して同じ状況を保つ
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
		})
	}
}

// BenchmarkOverworldFrame は地上の帯を既定の視点で描く1フレームの実時間を測る。描画は帯のタイル数でなく
// 画面に映りうる範囲の広さで重くなるので、帯の大きさを変えたときの見張りにする
func BenchmarkOverworldFrame(b *testing.B) {
	world := vrt.InitReplayWorld(b)
	st, err := gs.NewOverworldState(mapplanner.PlannerTypeOverworldField, dungeon.DungeonOverworld, &overworld.NewGameParams{RunSeed: 6})()
	require.NoError(b, err)
	sm, err := es.Init(st, world)
	require.NoError(b, err)
	for range 5 {
		require.NoError(b, sm.Update(world))
	}
	screen := ebiten.NewImage(consts.GameWidth, consts.GameHeight)
	pix := make([]byte, 4*consts.GameWidth*consts.GameHeight)
	b.ResetTimer()
	for range b.N {
		drawFrame(b, &sm, world, screen, pix)
	}
}

// BenchmarkOverworldStart は新規開始で地上の帯を生成する実時間を測る。gridEnts は帯で GridElement を持つエンティティの数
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

// BenchmarkOverworldTurn は地上で待機して1ターン進める実時間を測る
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

// BenchmarkRemains は跡が溜まった階で、1ターンと1フレームの描画の実時間を測る。跡は消えないので、溜まった数ごとの
// 重さを見て、時間で消す仕組みが要るかを判断する
func BenchmarkRemains(b *testing.B) {
	for _, n := range []int{0, 300, 1000} {
		world := vrt.InitReplayWorld(b)
		sm, err := es.Init(&gs.DungeonState{NewFloor: &dungeon.Floor{Name: dungeon.DebugID, Depth: 1, Planner: mapplanner.LayoutPlannerType("big_room")}}, world)
		require.NoError(b, err)
		world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return gs.ActionWait, true }
		for range 5 {
			require.NoError(b, sm.Update(world))
		}
		player, err := query.GetPlayerEntity(world)
		require.NoError(b, err)
		pc := world.Components.GridElement.Get(player).Coord
		for i := range n {
			c := plane.Coord[consts.Tile]{X: pc.X - 20 + consts.Tile(i%40), Y: pc.Y - 12 + consts.Tile(i/40)}
			_, err := lifecycle.SpawnRemains(world, "red_blood_stain", c)
			require.NoError(b, err)
		}
		screen := ebiten.NewImage(consts.GameWidth, consts.GameHeight)
		pix := make([]byte, 4*consts.GameWidth*consts.GameHeight)

		b.Run(fmt.Sprintf("%d/Turn", n), func(b *testing.B) {
			for range b.N {
				hp := world.Components.HP.Get(player)
				hp.Current = hp.Max
				refillLights(world)
				start := query.GetTurnState(world).TurnNumber
				for query.GetTurnState(world).TurnNumber == start {
					require.NoError(b, sm.Update(world))
				}
			}
		})
		b.Run(fmt.Sprintf("%d/Draw", n), func(b *testing.B) {
			for range b.N {
				drawFrame(b, &sm, world, screen, pix)
			}
		})
	}
}

// drawFrame は1フレームを描き、塗り終えるまで待つ。sm.Draw は命令を積むだけで返る。読み出しで命令を流し切らせないと、
// 塗りが描く速さに追いつかず、命令と頂点の写しが Go のヒープに溜まり続ける。pix は読み出しの受け皿で、値は使わない
func drawFrame(b *testing.B, sm *es.StateMachine[w.World], world w.World, screen *ebiten.Image, pix []byte) {
	b.Helper()
	require.NoError(b, sm.Draw(world, screen))
	screen.ReadPixels(pix)
}

// refillLights は残量を持つ灯りを満たす。手持ちや床の灯りが燃え尽きて暗い階を測らないよう反復ごとに戻す
func refillLights(world w.World) {
	q := ecs.NewFilter1[gc.Charge](world.ECS).Query()
	for q.Next() {
		charge := q.Get()
		charge.Current = charge.Max
	}
}
