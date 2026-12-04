package maingame

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/config"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	gs "github.com/kijimaD/ruins/internal/states"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testHostGame はテスト実行中にebitenグラフィックスコンテキストを維持するゲーム。
// vrt.RunTestMain と同じ役割だが、vrt は maingame.InitWorld を使うため import できず
// ここでだけ使う最小限を複製する。
type testHostGame struct {
	testFunc func() int
	started  bool
}

func (g *testHostGame) Update() error {
	if !g.started {
		g.started = true
		go func() {
			code := g.testFunc()
			// テスト完了後、ebitenのシャットダウン処理でEGL/X11ドライバがsegfaultすることがあるため、
			// テスト結果が確定した時点で即座にプロセスを終了する
			os.Exit(code)
		}()
	}
	return nil
}
func (g *testHostGame) Draw(_ *ebiten.Image)       {}
func (g *testHostGame) Layout(_, _ int) (int, int) { return 1, 1 }

// TestMain は ebiten のゲームループ内で全テストを走らせる。screen.At による
// ピクセル読み取りは ebiten のゲームが開始していないと ReadPixels がパニックするため必要。
func TestMain(m *testing.M) {
	g := &testHostGame{testFunc: m.Run}
	if err := ebiten.RunGame(g); err != nil {
		fmt.Fprintf(os.Stderr, "RunGame failed: %v\n", err)
		os.Exit(1)
	}
}

// fakeState は Update の戻り値を外から差し込めるテスト用ステート。
// 本体の StateMachine を直接操作し、本体コードを変えずにエラー伝播や終了判定の分岐を再現する。
type fakeState struct {
	updateFn func() (es.Transition[w.World], error)
}

var _ es.State[w.World] = (*fakeState)(nil)

func (f *fakeState) OnStart(_ w.World) error  { return nil }
func (f *fakeState) OnStop(_ w.World) error   { return nil }
func (f *fakeState) OnPause(_ w.World) error  { return nil }
func (f *fakeState) OnResume(_ w.World) error { return nil }
func (f *fakeState) Update(_ w.World) (es.Transition[w.World], error) {
	return f.updateFn()
}
func (f *fakeState) Draw(_ w.World, _ *ebiten.Image) error { return nil }

// TestNewMainGame は、DisableScreenFilter の真偽どちらでも NewMainGame が
// エラーなく構築でき、組み込まれたパイプラインで Draw がパニックしないことを確認する。
func TestNewMainGame(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                string
		disableScreenFilter bool
	}{
		{"フィルタ有効時はレトロフィルタ込みで構築する", false},
		{"フィルタ無効時はフィルタなしで構築する", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := &config.Config{Profile: config.ProfileDevelopment}
			cfg.ApplyProfileDefaults()
			cfg.DisableScreenFilter = tt.disableScreenFilter
			world, err := InitWorld(cfg)
			require.NoError(t, err)

			stateMachine, err := es.Init(&gs.MainMenuState{}, world)
			require.NoError(t, err)

			game, err := NewMainGame(world, stateMachine)
			require.NoError(t, err)
			require.NotNil(t, game)

			screen := ebiten.NewImage(consts.GameWidth, consts.GameHeight)
			assert.NotPanics(t, func() {
				game.Draw(screen)
			})
		})
	}
}

// TestBuildScreenFilters は、DisableScreenFilter の真偽でフィルタの組み立てが
// 分岐し、有効時はレトロフィルタ1枚、無効時は空になることを確認する。
func TestBuildScreenFilters(t *testing.T) {
	t.Parallel()

	t.Run("フィルタ有効時はレトロフィルタを1枚組み込む", func(t *testing.T) {
		t.Parallel()

		filters, err := buildScreenFilters(false)
		require.NoError(t, err)
		assert.Len(t, filters, 1)
	})

	t.Run("フィルタ無効時は空にして素通しにする", func(t *testing.T) {
		t.Parallel()

		filters, err := buildScreenFilters(true)
		require.NoError(t, err)
		assert.Empty(t, filters)
	})
}

// TestGetPerformanceInfo_GC実施後は経過時間を表示する は、
// runtime.GC() 実施後に LastGC が "N/A" ではなく経過秒数として表示され、
// 期待するフィールドが期待する順序で並ぶことを確認する。
func TestGetPerformanceInfo_GC実施後は経過時間を表示する(t *testing.T) {
	t.Parallel()

	runtime.GC()

	info := getPerformanceInfo()

	assert.Regexp(t,
		`^FPS: .+\nAlloc: .+MB\nHeapInuse: .+MB\nStackInuse: .+MB\nSys: .+MB\nNextGC: .+MB\nTotalAlloc: .+MB\nMallocs: \d+\nFrees: \d+\nGC: \d+\nLastGC: \d+\.\d\ds\nPauseTotalNs: .+ms\nGoroutines: \d+\n$`,
		info,
	)
	assert.NotContains(t, info, "N/A", "直前にGCしているのでLastGCはN/Aにならない")
}

// TestMainGame_Update_ステートのエラーをそのまま返す は、アクティブなステートの Update が
// エラーを返したとき、MainGame.Update がそのエラーをそのまま返すことを確認する。
func TestMainGame_Update_ステートのエラーをそのまま返す(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	wantErr := errors.New("boom")
	state := &fakeState{updateFn: func() (es.Transition[w.World], error) {
		return es.Transition[w.World]{}, wantErr
	}}
	stateMachine, err := es.Init[w.World](state, world)
	require.NoError(t, err)

	game := &MainGame{World: world, StateMachine: stateMachine}

	err = game.Update()
	assert.ErrorIs(t, err, wantErr)
}

// TestMainGame_Update_ステートが空になると終了シグナルを返す は、前フレームの遷移で
// 全ステートの終了が持ち越され、次フレームでステート数が0になったとき
// MainGame.Update が ebiten.Termination を返すことを確認する。
func TestMainGame_Update_ステートが空になると終了シグナルを返す(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	state := &fakeState{updateFn: func() (es.Transition[w.World], error) {
		return es.Transition[w.World]{Type: es.TransQuit}, nil
	}}
	stateMachine, err := es.Init[w.World](state, world)
	require.NoError(t, err)

	game := &MainGame{World: world, StateMachine: stateMachine}

	// 1回目: ステートが TransQuit を返すが、遷移はまだ適用されずステートは残る
	err = game.Update()
	require.NoError(t, err)
	require.Equal(t, 1, game.StateMachine.GetStateCount())

	// 2回目: 持ち越した TransQuit が適用され、ステートが0になって終了を返す
	err = game.Update()
	assert.ErrorIs(t, err, ebiten.Termination)
}

// TestMainGame_tickPlayTime_プレイヤーがいればプレイ時間を進める は、プレイヤーエンティティが
// 存在するとき tickPlayTime が PlayTime.Tick を呼び、2回目以降の呼び出しで実経過が
// 累積されることを確認する。
func TestMainGame_tickPlayTime_プレイヤーがいればプレイ時間を進める(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)

	entity := world.ECS.NewEntity()
	world.Components.Player.Add(entity, &gc.Player{})

	game := &MainGame{World: world}

	pt := query.GetPlayTime(world)
	require.Zero(t, pt.Elapsed())

	game.tickPlayTime()
	assert.Zero(t, pt.Elapsed(), "初回のTickは起点を置くだけで累積は進まない")

	time.Sleep(time.Millisecond)
	game.tickPlayTime()
	assert.Positive(t, pt.Elapsed(), "2回目のTickでは前回からの経過が累積される")
}

// TestMainGame_tickPlayTime_プレイヤーが居なければ進めない は、メインメニューなど
// プレイヤーエンティティが存在しない間は tickPlayTime が早期returnし、
// 累積プレイ時間が進まないことを確認する。
func TestMainGame_tickPlayTime_プレイヤーが居なければ進めない(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	game := &MainGame{World: world}

	pt := query.GetPlayTime(world)
	require.Zero(t, pt.Elapsed())

	game.tickPlayTime()
	time.Sleep(time.Millisecond)
	game.tickPlayTime()

	assert.Zero(t, pt.Elapsed(), "プレイヤーが居ない間は早期returnして累積が進まない")
}

// TestMainGame_Draw_パフォーマンスモニタ表示は設定で分岐する は、Config.ShowMonitor の真偽で
// パフォーマンス情報の描画が分岐することを、screen に実際に色が付くかで確認する。
// renderer はゼロ値のまま使う。pipeline が nil の Apply は素通しなので、ShowMonitor=true の
// ときだけ DebugPrint が画面左上に文字を描き、色が付く。
func TestMainGame_Draw_パフォーマンスモニタ表示は設定で分岐する(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		showMonitor bool
		wantInk     bool
	}{
		{"表示時はパフォーマンス情報を描く", true, true},
		{"非表示時は何も描かない", false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			world := testutil.InitTestWorld(t)
			world.Resources.Config.ShowMonitor = tt.showMonitor
			state := &fakeState{updateFn: func() (es.Transition[w.World], error) {
				return es.Transition[w.World]{}, nil
			}}
			stateMachine, err := es.Init[w.World](state, world)
			require.NoError(t, err)
			game := &MainGame{World: world, StateMachine: stateMachine}

			screen := ebiten.NewImage(consts.GameWidth, consts.GameHeight)
			game.Draw(screen)

			assert.Equal(t, tt.wantInk, hasInk(screen, 80, 20), "左上のパフォーマンス情報表示域")
		})
	}
}

// hasInk は screen の (0,0)-(width,height) 矩形内に不透明なピクセルがあるかを返す。
func hasInk(screen *ebiten.Image, width, height int) bool {
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if _, _, _, a := screen.At(x, y).RGBA(); a != 0 {
				return true
			}
		}
	}
	return false
}
