package maingame

import (
	"context"
	"fmt"
	"runtime"
	"runtime/trace"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/kijimaD/ruins/assets"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/config"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/crashreport"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/loader"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/screeneffect"
	gs "github.com/kijimaD/ruins/internal/systems"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// MainGame はebiten.Game interfaceを満たす
type MainGame struct {
	World        w.World
	StateMachine es.StateMachine[w.World]
	renderer     renderer
}

// NewMainGame はMainGameを初期化する
func NewMainGame(world w.World, stateMachine es.StateMachine[w.World]) (*MainGame, error) {
	filters, err := buildScreenFilters(world.Resources.Config.DisableScreenFilter)
	if err != nil {
		return nil, err
	}

	return &MainGame{
		World:        world,
		StateMachine: stateMachine,
		renderer:     newRenderer(screeneffect.NewPipeline(filters...)),
	}, nil
}

// buildScreenFilters は画面に重ねるポスト処理フィルタを設定に応じて組み立てる。
// フィルタを切ったときはシェーダを組み立てず、素通しのパイプラインになるよう空を返す。
func buildScreenFilters(disableScreenFilter bool) ([]screeneffect.Filter, error) {
	if disableScreenFilter {
		return nil, nil
	}

	shaderSrc, err := assets.FS.ReadFile("file/shaders/retro.kage")
	if err != nil {
		return nil, fmt.Errorf("failed to load shader file: %w", err)
	}
	retroFilter, err := screeneffect.NewRetroFilter(shaderSrc)
	if err != nil {
		return nil, fmt.Errorf("failed to initialize retro filter: %w", err)
	}

	return []screeneffect.Filter{retroFilter}, nil
}

// Layout は論理解像度を返す。スプライトが32x32固定のため論理解像度は固定とし、
// ウィンドウサイズへの拡大縮小は Ebiten に任せる（ウィンドウは可変）。
// interface method のためシグネチャは変更できない
func (game *MainGame) Layout(_, _ int) (int, int) {
	defer crashreport.Guard()
	return consts.GameWidth, consts.GameHeight
}

// actionToggleMonitor はパフォーマンスモニターの表示を切り替える操作
const actionToggleMonitor inputmapper.ActionID = "toggle_monitor"

// globalKeys は画面によらず読むキー。画面の表と別に読むので MustMerge では重なりを止められない。
// F キーは画面の外の表だけが使い、そのことは internal/lintrule のテストが確かめる
var globalKeys = keybind.MustMerge([]keybind.Binding{
	{Key: ebiten.KeyF3, Press: keybind.PressJust, Action: actionToggleMonitor},
})

// toggleMonitor は画面によらず読むキーでモニターの表示を切り替える。
// モニターは再生で切り替えるものではないので、入力元は見ずにキーボードから読む
func toggleMonitor(in keybind.Input, cfg *config.Config) {
	if _, ok := keybind.Convert(in.Keyboard, globalKeys); ok {
		cfg.ShowMonitor = !cfg.ShowMonitor
	}
}

// Update はゲームの更新処理を行う
func (game *MainGame) Update() error {
	defer crashreport.Guard()
	region := trace.StartRegion(context.Background(), "Update")
	defer region.End()

	game.tickPlayTime()

	toggleMonitor(game.World.Resources.Input, game.World.Resources.Config)

	if err := game.StateMachine.Update(game.World); err != nil {
		return err
	}

	// ステートが空になったらゲームを終了
	if game.StateMachine.GetStateCount() == 0 {
		return ebiten.Termination
	}

	return nil
}

// tickPlayTime はラン進行中だけ累積プレイ実時間を進める。プレイヤー不在のメインメニューは数えない。
func (game *MainGame) tickPlayTime() {
	if _, err := query.GetPlayerEntity(game.World); err != nil {
		return
	}
	query.GetPlayTime(game.World).Tick(time.Now())
}

// Draw はゲームの描画処理を行う
// interface method だからシグネチャは変更できない
func (game *MainGame) Draw(screen *ebiten.Image) {
	defer crashreport.Guard()
	region := trace.StartRegion(context.Background(), "Draw")
	defer region.End()

	game.renderer.Draw(screen, game.StateMachine.GetStates(), game.World)

	// パフォーマンスモニターは最前面のデバッグ表示なので、ポスト処理の外で screen へ直に描く。
	if game.World.Resources.Config.ShowMonitor {
		ebitenutil.DebugPrint(screen, getPerformanceInfo())
	}
}

// getPerformanceInfo はパフォーマンス情報を文字列として返す
func getPerformanceInfo() string {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	// 最後のGCからの経過時間を計算
	var lastGCTime string
	if mem.LastGC > 0 {
		lastGC := time.Unix(0, int64(mem.LastGC))
		elapsed := time.Since(lastGC)
		lastGCTime = fmt.Sprintf("%.2fs", elapsed.Seconds())
	} else {
		lastGCTime = "N/A"
	}

	return fmt.Sprintf(`FPS: %.1f
Alloc: %.2fMB
HeapInuse: %.2fMB
StackInuse: %.2fMB
Sys: %.2fMB
NextGC: %.2fMB
TotalAlloc: %.2fMB
Mallocs: %d
Frees: %d
GC: %d
LastGC: %s
PauseTotalNs: %.2fms
Goroutines: %d
`,
		ebiten.ActualFPS(),
		float64(mem.Alloc/1024/1024),      // 現在割り当てられているメモリ
		float64(mem.HeapInuse/1024/1024),  // ヒープで実際に使用中のメモリ
		float64(mem.StackInuse/1024/1024), // スタックで使用中のメモリ
		float64(mem.Sys/1024/1024),        // OSから取得した総メモリ
		float64(mem.NextGC/1024/1024),     // 次回GC実行予定サイズ
		float64(mem.TotalAlloc/1024/1024), // 起動後から割り当てられたヒープオブジェクトの累計バイト数
		mem.Mallocs,                       // 割り当てられたヒープオブジェクトの回数
		mem.Frees,                         // 解放されたヒープオブジェクトの回数
		mem.NumGC,                         // GC実行回数
		lastGCTime,                        // 最後のGC実行からの経過時間
		float64(mem.PauseTotalNs)/1000000, // GC停止時間の累計（ミリ秒）
		runtime.NumGoroutine(),            // 実行中のGoroutine数
	)
}

// InitWorld はゲームワールドを初期化する
func InitWorld(cfg *config.Config) (w.World, error) {
	world, err := w.InitWorld(&gc.Components{}, cfg)
	if err != nil {
		return w.World{}, err
	}

	// ScreenDimensions は描画の基準（カメラ中心・HUD配置）であり、Layout が返す論理解像度と
	// 一致させる。論理解像度は固定のため consts の値を渡す。ウィンドウサイズ（cfg.User）とは
	// 分離する。cfg.User で大きなウィンドウを指定しても描画基準がズレないようにする
	world.Resources.SetScreenDimensions(consts.GameWidth, consts.GameHeight)

	// Rawデータを読み込む
	rw, err := loader.LoadRaws()
	if err != nil {
		return w.World{}, err
	}
	world.Resources.RawMaster = rw
	defs, err := raw.NewConditionDefs(rw)
	if err != nil {
		return w.World{}, err
	}
	world.Resources.ConditionDefs = defs
	skillDefs, err := raw.NewSkillDefs(rw)
	if err != nil {
		return w.World{}, err
	}
	world.Resources.SkillDefs = skillDefs
	world.Resources.WeatherDefs = raw.NewWeatherDefs(rw)
	world.Resources.TileEnvDefs = raw.NewTileEnvDefs(rw)
	world.Resources.NeedDefs = raw.NewNeedDefs(rw)
	materialDefs, err := raw.NewMaterialDefs(rw)
	if err != nil {
		return w.World{}, err
	}
	world.Resources.MaterialDefs = materialDefs
	world.Resources.CalendarDefs = raw.NewCalendarDefs(rw)

	// スプライトシートを読み込む
	spriteSheets, err := loader.LoadSpriteSheets(rw)
	if err != nil {
		return w.World{}, err
	}
	world.Resources.SetSpriteSheets(spriteSheets)

	// UIリソースを読み込む
	uir, err := loader.LoadUIResources()
	if err != nil {
		return w.World{}, err
	}
	world.Resources.UIResources = uir

	world.Updaters, world.Renderers = gs.InitializeSystems(world)

	return world, nil
}
