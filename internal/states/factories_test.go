package states

import (
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func dungeonMenuLabels(world w.World) []string {
	_, choices := dungeonMenuChoices(world)
	labels := make([]string, len(choices))
	for i, c := range choices {
		labels[i] = c.Label
	}
	return labels
}

func TestNewOpeningState(t *testing.T) {
	t.Parallel()

	state, err := NewOpeningState()
	require.NoError(t, err)
	require.NotNil(t, state)
	ms, ok := state.(*MessageState)
	require.True(t, ok, "MessageState型である")

	// メッセージは翻訳のため world から OnStart で組む。ここでは build を直接呼んで内容を検証する
	world := testutil.InitTestWorld(t)
	require.NotNil(t, ms.build, "build が設定されている")
	md := ms.build(world)

	// 最初のページにテキストがある
	require.NotNil(t, md)
	assert.NotEmpty(t, md.TextSegmentLines)

	// 背景キーは持たない。土台のゲーム画面へモーダルとして重ねる
	assert.Empty(t, md.BackgroundKey)

	// 目的は1ページで簡潔に伝えるので後続ページは無い
	assert.False(t, md.HasNextMessages(), "1ページで完結する")
}

func TestDungeonMenuChoices_有効時はセーブ項目を出す(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	// InitTestWorld は開発プロファイルなのでセーブ・ロードが有効
	assert.Contains(t, dungeonMenuLabels(world), "Save game")
}

func TestDungeonMenuChoices_体験版はセーブ項目を出さない(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	// 体験版はセーブ・ロード無効。プロファイル既定の結果をここでは直接与える
	world.Resources.Config.SaveLoadEnabled = false
	assert.NotContains(t, dungeonMenuLabels(world), "Save game")
}

func TestNewGameOverMessageState(t *testing.T) {
	t.Parallel()

	state, err := NewGameOverMessageState()
	require.NoError(t, err)
	ms, ok := state.(*MessageState)
	require.True(t, ok, "MessageState型である")

	world := testutil.InitTestWorld(t)
	require.NotNil(t, ms.build, "build が設定されている")
	md := ms.build(world)

	require.NotNil(t, md)
	assert.NotEmpty(t, md.TextSegmentLines, "本文がある")
	assert.NotEmpty(t, md.Choices, "メインメニューへ戻る選択肢がある")
}

func TestNewMerchantDialogState(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	merchant := world.ECS.NewEntity()

	state, err := NewMerchantDialogState("商人", merchant, "merchant_greeting")
	require.NoError(t, err)
	ps, ok := state.(*PersistentMessageState)
	require.True(t, ok, "PersistentMessageState型である")

	require.NotNil(t, ps.build, "build が設定されている")
	md := ps.build(world)

	require.NotNil(t, md)
	assert.NotEmpty(t, md.TextSegmentLines, "本文がある")
	assert.Len(t, md.Choices, 2, "見る・取引しないの2択がある")
}

func TestHasStock_在庫を持つmemberだけが店を開く(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	merchant, err := lifecycle.SpawnNeutralNPC(world, plane.Coord[consts.Tile]{X: 1, Y: 1}, "merchant")
	require.NoError(t, err)
	soldier, err := lifecycle.SpawnNeutralNPC(world, plane.Coord[consts.Tile]{X: 2, Y: 1}, "old_soldier")
	require.NoError(t, err)

	assert.Equal(t, []bool{true, false}, []bool{hasStock(world, merchant), hasStock(world, soldier)})
}

func TestNewGameState_非同期ステップで世界を生成してから地上へ入れ替える(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t, testutil.WithUI())
	// 前のランから経過ターンが続いている状態にする。開始スペルは今のターンから数える
	query.GetGameTime(world).TotalTurns = 1000
	st, err := newGameState(world)()
	require.NoError(t, err)
	require.NoError(t, st.OnStart(world))
	screen := ebiten.NewImage(960, 720)

	// 生成のあいだもフレームごとに描き、待ちの画面が生成と同時に ECS を触らないことを -race で確かめる。
	// -race の生成は手元で約40秒、並列のテストと CI の遅さが重なると2分を超えるので、時間切れは長くとる
	var tr es.Transition[w.World]
	for deadline := time.Now().Add(10 * time.Minute); time.Now().Before(deadline); time.Sleep(16 * time.Millisecond) {
		require.NoError(t, st.Draw(world, screen))
		tr, err = st.Update(world)
		require.NoError(t, err)
		if tr.Type != es.TransNone {
			break
		}
	}
	require.Equal(t, es.TransReplace, tr.Type)
	require.NotEmpty(t, tr.NewStateFuncs)
	next, err := tr.NewStateFuncs[0]()
	require.NoError(t, err)
	require.IsType(t, &DungeonState{}, next)
	require.NoError(t, next.OnStart(world))

	_, err = query.GetPlayerEntity(world)
	require.NoError(t, err, "生成した地上にプレイヤーが居る")
	assert.True(t, query.IsOnOverworld(world))
	assert.Equal(t, gc.Weather{Current: gc.WeatherSnow, UntilTurn: 1000 + gc.InitialWeatherSpellTurns}, *query.GetWeather(world), "地上の新規ゲームは雪の開始スペルで始まる")
}
