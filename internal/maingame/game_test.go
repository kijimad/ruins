package maingame

import (
	"runtime"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/config"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	gs "github.com/kijimaD/ruins/internal/states"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

// busyState は WorldBusy を満たす試験用のステート
type busyState struct {
	es.BaseState[w.World]
	busy bool
}

func (s *busyState) OnStart(w.World) error  { return nil }
func (s *busyState) OnStop(w.World) error   { return nil }
func (s *busyState) OnPause(w.World) error  { return nil }
func (s *busyState) OnResume(w.World) error { return nil }
func (s *busyState) Update(w.World) (es.Transition[w.World], error) {
	return es.Transition[w.World]{Type: es.TransNone}, nil
}
func (s *busyState) Draw(w.World, *ebiten.Image) error { return nil }
func (s *busyState) WorldBusy() bool                   { return s.busy }

// plainState は WorldBusy を満たさない試験用のステート
type plainState struct {
	es.BaseState[w.World]
}

func (s *plainState) OnStart(w.World) error  { return nil }
func (s *plainState) OnStop(w.World) error   { return nil }
func (s *plainState) OnPause(w.World) error  { return nil }
func (s *plainState) OnResume(w.World) error { return nil }
func (s *plainState) Update(w.World) (es.Transition[w.World], error) {
	return es.Transition[w.World]{Type: es.TransNone}, nil
}
func (s *plainState) Draw(w.World, *ebiten.Image) error { return nil }

func TestMainGame_worldBusy_一番上のステートが使用中と答えるときだけ真(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t)
	got := map[string]bool{}
	for name, s := range map[string]es.State[w.World]{
		"使用中":          &busyState{busy: true},
		"使用中でない":       &busyState{busy: false},
		"使用中を答えないステート": &plainState{},
	} {
		sm, err := es.Init(s, world)
		require.NoError(t, err)
		got[name] = (&MainGame{World: world, StateMachine: sm}).worldBusy()
	}
	assert.Equal(t, map[string]bool{"使用中": true, "使用中でない": false, "使用中を答えないステート": false}, got)
}
