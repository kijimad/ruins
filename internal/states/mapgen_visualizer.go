package states

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/mapplanner"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// MapGenVisualizerState はマップ生成過程を可視化するVRT専用ステート
type MapGenVisualizerState struct {
	es.BaseState[w.World]

	// PlannerType は使用するプランナータイプ
	PlannerType mapplanner.PlannerType
	// Seed は計画の乱数シード。0 もそのまま種として使う
	Seed uint64
	// SnapshotIndex は表示するスナップショットのインデックス
	SnapshotIndex int

	snapshot dungeon.PlanSnapshot
}

var _ es.State[w.World] = &MapGenVisualizerState{}

// OnPause は一時停止時の処理
func (st *MapGenVisualizerState) OnPause(_ w.World) error { return nil }

// OnResume は再開時の処理
func (st *MapGenVisualizerState) OnResume(_ w.World) error { return nil }

// OnStart は計画の途中の段を world に置き、地図全体が見えるようにカメラを合わせる
func (st *MapGenVisualizerState) OnStart(world w.World) error {
	snapshot, err := dungeon.SpawnPlanSnapshot(world, st.PlannerType, st.Seed, st.SnapshotIndex)
	if err != nil {
		return err
	}
	st.snapshot = snapshot
	st.setupCamera(world)
	return nil
}

// OnStop は置いた段を消す
func (st *MapGenVisualizerState) OnStop(world w.World) error {
	dungeon.ClearPlanSnapshot(world)
	return nil
}

// Update はVRT専用のため何もしない
func (st *MapGenVisualizerState) Update(_ w.World) (es.Transition[w.World], error) {
	return st.ConsumeTransition(), nil
}

// Draw はスプライトとHUDを描画する
func (st *MapGenVisualizerState) Draw(world w.World, screen *ebiten.Image) error {
	if err := world.Drawing.Draw(world, screen, w.DrawSprites); err != nil {
		return err
	}

	// HUD: フェーズ情報を表示する
	info := fmt.Sprintf("Phase %d/%d: %s", st.SnapshotIndex+1, st.snapshot.Count, st.snapshot.Label)
	ebitenutil.DebugPrint(screen, info)

	return nil
}

// setupCamera はマップ全体が画面に収まるようにカメラを設定する
func (st *MapGenVisualizerState) setupCamera(world w.World) {
	tileSize := float64(consts.TileSize)
	mapPixelW := float64(st.snapshot.Width) * tileSize
	mapPixelH := float64(st.snapshot.Height) * tileSize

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
