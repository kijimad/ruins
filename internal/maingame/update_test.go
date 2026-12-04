package maingame

import (
	"errors"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/config"
	"github.com/kijimaD/ruins/internal/consts"
	es "github.com/kijimaD/ruins/internal/engine/states"
	gs "github.com/kijimaD/ruins/internal/states"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeState は Update の戻り値を外から差し込めるテスト用ステート。
// 本体の StateMachine を直接操作し、本体コードを変えずにエラー伝播や終了判定の分岐を再現する。
type fakeState struct {
	updateFn func() (es.Transition[w.World], error)
}

func (f *fakeState) OnStart(_ w.World) error  { return nil }
func (f *fakeState) OnStop(_ w.World) error   { return nil }
func (f *fakeState) OnPause(_ w.World) error  { return nil }
func (f *fakeState) OnResume(_ w.World) error { return nil }
func (f *fakeState) Update(_ w.World) (es.Transition[w.World], error) {
	return f.updateFn()
}
func (f *fakeState) Draw(_ w.World, _ *ebiten.Image) error { return nil }

// TestMainGame_Update_ステートのエラーをそのまま返す は、アクティブなステートの Update が
// エラーを返したとき、MainGame.Update がそのエラーをそのまま返すことを確認する。
func TestMainGame_Update_ステートのエラーをそのまま返す(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{Profile: config.ProfileDevelopment}
	cfg.ApplyProfileDefaults()
	world, err := InitWorld(cfg)
	require.NoError(t, err)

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

	cfg := &config.Config{Profile: config.ProfileDevelopment}
	cfg.ApplyProfileDefaults()
	world, err := InitWorld(cfg)
	require.NoError(t, err)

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

	cfg := &config.Config{Profile: config.ProfileDevelopment}
	cfg.ApplyProfileDefaults()
	world, err := InitWorld(cfg)
	require.NoError(t, err)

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

// TestMainGame_Draw_パフォーマンスモニタ表示時もパニックしない は、
// Config.ShowMonitor が真のとき Draw がパフォーマンス情報の描画を試みてもパニックしないことを確認する。
func TestMainGame_Draw_パフォーマンスモニタ表示時もパニックしない(t *testing.T) {
	t.Parallel()

	cfg := &config.Config{Profile: config.ProfileDevelopment}
	cfg.ApplyProfileDefaults()
	cfg.ShowMonitor = true
	world, err := InitWorld(cfg)
	require.NoError(t, err)

	stateMachine, err := es.Init(&gs.MainMenuState{}, world)
	require.NoError(t, err)
	game := &MainGame{World: world, StateMachine: stateMachine}

	screen := ebiten.NewImage(consts.GameWidth, consts.GameHeight)
	assert.NotPanics(t, func() {
		game.Draw(screen)
	})
}
