package states

import (
	"fmt"
	"math/rand/v2"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/mapspawner"
	gs "github.com/kijimaD/ruins/internal/systems"
	w "github.com/kijimaD/ruins/internal/world"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// MapGenVisualizerState はマップ生成過程を可視化するVRT専用ステート
type MapGenVisualizerState struct {
	es.BaseState[w.World]
	snapshots []mapplanner.Snapshot
	// PlannerType は使用するプランナータイプ
	PlannerType mapplanner.PlannerType
	// Seed は乱数シード
	Seed uint64
	// SnapshotIndex は表示するスナップショットのインデックス
	SnapshotIndex int

	mapWidth  consts.Tile
	mapHeight consts.Tile
	danger    consts.Danger
}

var _ es.State[w.World] = &MapGenVisualizerState{}

// OnPause は一時停止時の処理
func (st *MapGenVisualizerState) OnPause(_ w.World) error { return nil }

// OnResume は再開時の処理
func (st *MapGenVisualizerState) OnResume(_ w.World) error { return nil }

// OnStart はスナップショットを生成してエンティティをスポーンする
func (st *MapGenVisualizerState) OnStart(world w.World) error {
	seed := st.Seed
	if seed == 0 {
		seed = world.Resources.Config.RNG.Uint64()
	}

	chain, err := mapplanner.BuildChain(world, consts.MapTileWidth, consts.MapTileHeight, seed, st.PlannerType)
	if err != nil {
		return fmt.Errorf("failed to create PlannerChain: %w", err)
	}
	chain.Recording = true

	if err := chain.Plan(); err != nil {
		return fmt.Errorf("failed to execute plan: %w", err)
	}

	// チェーン実行後の実際のマップサイズを使用する。テンプレートベースのPlannerは引数のwidth/heightを無視するため
	st.mapWidth = chain.PlanData.Level.TileWidth
	st.mapHeight = chain.PlanData.Level.TileHeight
	st.danger = chain.PlanData.Danger

	st.snapshots = chain.Snapshots
	if st.SnapshotIndex < 0 || st.SnapshotIndex >= len(st.snapshots) {
		return fmt.Errorf("SnapshotIndex %d out of range, snapshot count %d", st.SnapshotIndex, len(st.snapshots))
	}

	// カメラをマップ全体が見えるように設定する
	st.setupCamera(world)

	return st.spawnSnapshot(world)
}

// OnStop はエンティティを削除する
func (st *MapGenVisualizerState) OnStop(world w.World) error {
	st.clearEntities(world)
	return nil
}

// Update はVRT専用のため何もしない
func (st *MapGenVisualizerState) Update(_ w.World) (es.Transition[w.World], error) {
	return st.ConsumeTransition(), nil
}

// Draw はスプライトとHUDを描画する
func (st *MapGenVisualizerState) Draw(world w.World, screen *ebiten.Image) error {
	// RenderSpriteSystemで描画する
	if sys, ok := world.Renderers[(&gs.RenderSpriteSystem{}).String()]; ok {
		if err := sys.Draw(world, screen); err != nil {
			return err
		}
	}

	// HUD: フェーズ情報を表示する
	if st.SnapshotIndex < len(st.snapshots) {
		snap := st.snapshots[st.SnapshotIndex]
		info := fmt.Sprintf("Phase %d/%d: %s", st.SnapshotIndex+1, len(st.snapshots), snap.Label)
		ebitenutil.DebugPrint(screen, info)
	}

	return nil
}

// setupCamera はマップ全体が画面に収まるようにカメラを設定する
func (st *MapGenVisualizerState) setupCamera(world w.World) {
	tileSize := float64(consts.TileSize)
	mapPixelW := float64(st.mapWidth) * tileSize
	mapPixelH := float64(st.mapHeight) * tileSize

	screenW := float64(world.Resources.ScreenDimensions.Width)
	screenH := float64(world.Resources.ScreenDimensions.Height)

	// マップ全体が画面に収まるスケールを計算する
	scaleX := screenW / mapPixelW
	scaleY := screenH / mapPixelH
	scale := scaleX
	if scaleY < scale {
		scale = scaleY
	}
	// 少し余白を持たせる
	scale *= 0.9

	centerX := mapPixelW / 2
	centerY := mapPixelH / 2

	cameraQuery := ecs.NewFilter1[gc.Camera](world.ECS).Query()
	for cameraQuery.Next() {
		entity := cameraQuery.Entity()
		camera := world.Components.Camera.Get(entity)
		camera.Scale = scale
		camera.Pos.X = consts.WorldPixel(centerX)
		camera.Pos.Y = consts.WorldPixel(centerY)
		camera.Target.X = consts.WorldPixel(centerX)
		camera.Target.Y = consts.WorldPixel(centerY)
	}
}

// spawnSnapshot は現在のスナップショットからエンティティを生成する
func (st *MapGenVisualizerState) spawnSnapshot(world w.World) error {
	snap := st.snapshots[st.SnapshotIndex]

	tiles := slices.Clone(snap.Tiles)
	plan := &mapplanner.MetaPlan{
		Danger:    st.danger,
		RawMaster: &world.Resources.RawMaster,
		Level: gc.Level{
			TileWidth:  st.mapWidth,
			TileHeight: st.mapHeight,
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
		RNG: rand.New(rand.NewPCG(st.Seed, st.Seed)),
	}
	// 計画の前のフェーズの空のタイルは void で描く
	for i := range tiles {
		if tiles[i].Id == "" {
			tiles[i] = plan.GetTile("void")
		}
	}

	if _, err := mapspawner.Spawn(world, plan); err != nil {
		return fmt.Errorf("failed to spawn snapshot %d: %w", st.SnapshotIndex, err)
	}

	// 全タイルを可視にする
	st.revealAllTiles(world)

	// プレイヤーを画面外に移動して非表示にする
	st.hidePlayer(world)

	return nil
}

// revealAllTiles は全タイルを可視状態にする
func (st *MapGenVisualizerState) revealAllTiles(world w.World) {
	vs := query.GetVisionState(world)
	vs.VisibleTiles = make(map[gc.GridElement]bool)
	for y := consts.Tile(0); y < st.mapHeight; y++ {
		for x := consts.Tile(0); x < st.mapWidth; x++ {
			vs.VisibleTiles[gc.GridElement{Coord: plane.Coord[consts.Tile]{X: x, Y: y}}] = true
		}
	}
}

// hidePlayer はプレイヤーを画面外に移動して描画されないようにする
func (st *MapGenVisualizerState) hidePlayer(world w.World) {
	playerQuery := ecs.NewFilter2[gc.Player, gc.GridElement](world.ECS).Query()
	for playerQuery.Next() {
		entity := playerQuery.Entity()
		ge := world.Components.GridElement.Get(entity)
		ge.X = -100
		ge.Y = -100
	}
}

// clearEntities はスポーンしたエンティティを削除する。クエリの反復中は world がロックされるので、集めてから消す
func (st *MapGenVisualizerState) clearEntities(world w.World) {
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
