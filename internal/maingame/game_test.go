package maingame

import (
	"runtime"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/config"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/input"
	"github.com/kijimaD/ruins/internal/keybind"
	gs "github.com/kijimaD/ruins/internal/states"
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

func TestToggleMonitor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		shown bool
		kb    input.MockKeyboard
		want  bool
	}{
		{"F3を押した瞬間に表示する", false, input.MockKeyboard{ebiten.KeyF3: 1}, true},
		{"表示中にF3を押した瞬間に消す", true, input.MockKeyboard{ebiten.KeyF3: 1}, false},
		{"F3を押し続けても切り替え直さない", false, input.MockKeyboard{ebiten.KeyF3: 2}, false},
		{"メニューのタブを戻すShift+Tabでは切り替わらない", false, input.MockKeyboard{ebiten.KeyShiftLeft: 1, ebiten.KeyTab: 1}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cfg := &config.Config{ShowMonitor: tt.shown}

			toggleMonitor(keybind.Input{Keyboard: tt.kb}, cfg)

			assert.Equal(t, tt.want, cfg.ShowMonitor)
		})
	}
}
