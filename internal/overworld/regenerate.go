package overworld

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/kijimaD/ruins/internal/worldstream"
	"github.com/mlange-42/ark/ecs"
)

// Regenerate は帯の生成の調整値を p に変え、今の帯の全チャンクを同じ RunSeed と北の位置のまま p で作り直す。
// 帯の上の実体のうちプレイヤーと乗り物と車体の設備だけを残し、ほかと探索履歴は消す。p が値の検査で落ちたときは何も変えずにエラーを返す
func (dr *Driver) Regenerate(world w.World, p gc.GenParams) error {
	if err := ValidateGenParams(p); err != nil {
		return err
	}
	sb := query.GetSeamlessBand(world)
	// 生成の関数は値を閉じ込めるので、帯の値と一緒に差し替える
	sb.GenParams = p
	dr.gen = NewChunkGen(world, sb.RunSeed, sb.ChunkW, sb.ChunkH, max(sb.Cols, 1), dr.planner, p)

	keep := map[ecs.Entity]bool{}
	for _, vehicle := range query.VehiclesOnStage(world) {
		keep[vehicle] = true
		for _, f := range query.BodyFacilities(world, vehicle) {
			keep[f] = true
		}
	}
	isPlayer := worldstream.KeepPlayer(world)
	worldstream.RemoveEntitiesInYRange(world, 0, dr.band.Height(), func(e ecs.Entity) bool { return keep[e] || isPlayer(e) })
	query.GetCurrentStageField(world).ExploredTiles = make(map[gc.GridElement]bool)
	// 視界の入力はタイルを含まず、プレイヤーもターンも変わらないことがあるので、地形を変えたことを伝える
	query.GetVisionState(world).Invalidate()

	if err := dr.generateBandChunks(world, sb.ChunkW, sb.ChunkH); err != nil {
		return err
	}
	query.InvalidateSpatialIndex(world)

	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	if err := lifecycle.MovePlayerToPosition(world, walkableSpawnNear(world, world.Components.GridElement.Get(player).Coord)); err != nil {
		return err
	}
	return settleVehicles(world, func(vehicle ecs.Entity) plane.Coord[consts.Tile] {
		return world.Components.GridElement.Get(vehicle).Coord
	})
}
