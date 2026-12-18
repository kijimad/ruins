package dungeon

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/mapspawner"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// errSnapshotOutOfRange は計画に無い段を頼んだときに返す
var errSnapshotOutOfRange = errors.New("snapshot index out of range")

// hiddenPlayerCoord は地図の外の座標。地図生成の可視化で、プレイヤーを描かせないために置く
var hiddenPlayerCoord = plane.Coord[consts.Tile]{X: -100, Y: -100}

// PlanSnapshot は world に置いた、地図の計画の途中の段
type PlanSnapshot struct {
	// Label は段の名前
	Label string
	// Count は計画の段の数
	Count int
	// Width と Height は地図の寸法。テンプレートの計画は渡した寸法でなく自分の寸法を持つので、立てた計画から読む
	Width, Height consts.Tile
}

// SpawnPlanSnapshot は planner で seed の計画を段ごとに記録しながら立て、index 番目の段の途中の姿を world に置く。
// 地図生成の過程を見せるためのもので、全てのマスを見えるようにし、プレイヤーを地図の外へ出す。
// 計画に無い段を頼むとエラーを返す。負の index は計画を立てる前に弾く
func SpawnPlanSnapshot(world w.World, planner mapplanner.PlannerType, seed uint64, index int) (PlanSnapshot, error) {
	if index < 0 {
		return PlanSnapshot{}, fmt.Errorf("%w: %d", errSnapshotOutOfRange, index)
	}
	chain, err := mapplanner.BuildChain(world, consts.MapTileWidth, consts.MapTileHeight, seed, planner)
	if err != nil {
		return PlanSnapshot{}, fmt.Errorf("failed to create PlannerChain: %w", err)
	}
	chain.Recording = true
	if err := chain.Plan(); err != nil {
		return PlanSnapshot{}, fmt.Errorf("failed to execute plan: %w", err)
	}
	if index >= len(chain.Snapshots) {
		return PlanSnapshot{}, fmt.Errorf("%w: %d of %d", errSnapshotOutOfRange, index, len(chain.Snapshots))
	}

	width, height := chain.PlanData.Level.TileWidth, chain.PlanData.Level.TileHeight
	snap := chain.Snapshots[index]
	tiles := slices.Clone(snap.Tiles)
	plan := &mapplanner.MetaPlan{
		Danger:    chain.PlanData.Danger,
		RawMaster: &world.Resources.RawMaster,
		Level: gc.Level{
			TileWidth:  width,
			TileHeight: height,
		},
		Tiles:       tiles,
		Rooms:       snap.Rooms,
		Corridors:   snap.Corridors,
		NPCs:        snap.NPCs,
		Items:       snap.Items,
		Props:       snap.Props,
		Doors:       snap.Doors,
		NextPortals: snap.NextPortals,
		SpawnPoints: snap.SpawnPoints,
		// 収納の中身の抽選が乱数を引くので、シードから決まる乱数を渡して描画を毎回同じにする
		RNG: rand.New(rand.NewPCG(seed, seed)),
	}
	// 計画の前のフェーズの空のタイルは void で描く
	for i := range tiles {
		if tiles[i].Id == "" {
			tiles[i] = plan.GetTile("void")
		}
	}
	if _, err := mapspawner.Spawn(world, plan); err != nil {
		return PlanSnapshot{}, fmt.Errorf("failed to spawn snapshot %d: %w", index, err)
	}

	revealAllTiles(world, width, height)
	hidePlayer(world)
	return PlanSnapshot{Label: snap.Label, Count: len(chain.Snapshots), Width: width, Height: height}, nil
}

// ClearPlanSnapshot は、プレイヤーとプレイヤーの持ち物を除いて、地図の上の物と描く物を全て消す。
// SpawnPlanSnapshot が置いた物だけを選ぶのでなく全てを消すので、地図生成の可視化のための world で使う。
// クエリの反復中は world がロックされるので、集めてから消す
func ClearPlanSnapshot(world w.World) {
	var toRemove []ecs.Entity
	spriteRenderQuery := ecs.NewFilter1[gc.SpriteRender](world.ECS).Query()
	for spriteRenderQuery.Next() {
		entity := spriteRenderQuery.Entity()
		if !world.Components.Player.Has(entity) &&
			!world.Components.LocationInBackpack.Has(entity) &&
			!world.Components.LocationEquipped.Has(entity) {
			toRemove = append(toRemove, entity)
		}
	}
	gridElementQuery := ecs.NewFilter1[gc.GridElement](world.ECS).Query()
	for gridElementQuery.Next() {
		entity := gridElementQuery.Entity()
		if !world.Components.Player.Has(entity) {
			toRemove = append(toRemove, entity)
		}
	}
	lifecycle.RemoveOwnedEntities(world, toRemove)
	for _, entity := range toRemove {
		if world.ECS.Alive(entity) {
			world.ECS.RemoveEntity(entity)
		}
	}

	query.InvalidateSpatialIndex(world)
}

// revealAllTiles は地図の全てのタイルを見える状態にする
func revealAllTiles(world w.World, width, height consts.Tile) {
	vs := query.GetVisionState(world)
	vs.VisibleTiles = make(map[gc.GridElement]bool)
	for y := range height {
		for x := range width {
			vs.VisibleTiles[gc.GridElement{Coord: plane.Coord[consts.Tile]{X: x, Y: y}}] = true
		}
	}
}

// hidePlayer はプレイヤーを地図の外へ動かして描かれないようにする
func hidePlayer(world w.World) {
	playerQuery := ecs.NewFilter2[gc.Player, gc.GridElement](world.ECS).Query()
	for playerQuery.Next() {
		entity := playerQuery.Entity()
		world.Components.GridElement.Get(entity).Coord = hiddenPlayerCoord
	}
}
