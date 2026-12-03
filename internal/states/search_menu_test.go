package states

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/dungeon"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/input"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFilterChoices(t *testing.T) {
	t.Parallel()
	choices := []Choice{
		{Label: "Close"},
		{Label: "Spawns", Header: true},
		{Label: "Spawn enemy: stray dog (territorial)"},
		{Label: "Spawn prop: hearth", Disabled: true},
		{Label: "Time", Header: true},
		{Label: "Advance season"},
	}
	labels := func(cs []Choice) []string {
		out := make([]string, 0, len(cs))
		for _, c := range cs {
			out = append(out, c.Label)
		}
		return out
	}
	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{"空なら見出しと全ての選択肢を返す", "", []string{"Close", "Spawns", "Spawn enemy: stray dog (territorial)", "Spawn prop: hearth", "Time", "Advance season"}},
		{"大文字と小文字を区別しない", "SPAWN", []string{"Spawns", "Spawn enemy: stray dog (territorial)", "Spawn prop: hearth"}},
		{"空白で区切った語を全て含む行と、その見出しだけを返す", "spawn dog", []string{"Spawns", "Spawn enemy: stray dog (territorial)"}},
		{"見出しの名前では絞り込まない", "time", []string{}},
		{"最初の見出しより前の選択肢は見出しを付けずに返す", "close", []string{"Close"}},
		{"使えない選択肢も一致すれば見出しを付けて返す", "hearth", []string{"Spawns", "Spawn prop: hearth"}},
		{"一致しなければ空", "turret", []string{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, labels(filterChoices(choices, tt.query)))
		})
	}
}

func TestSearchKeys_文字にならないキーとヘルプだけを使う(t *testing.T) {
	t.Parallel()
	nonText := map[ebiten.Key]bool{
		ebiten.KeyArrowLeft: true, ebiten.KeyArrowRight: true, ebiten.KeyArrowUp: true, ebiten.KeyArrowDown: true,
		ebiten.KeyEnter: true, ebiten.KeyEscape: true,
	}
	for _, b := range searchKeys {
		if b.Action == inputmapper.ActionOpenKeyHelp {
			assert.Equal(t, keybind.Binding{Key: ebiten.KeySlash, Shift: keybind.ShiftRequired, Press: keybind.PressJust, Action: inputmapper.ActionOpenKeyHelp, Label: "Help"}, b, "ヘルプはほかのメニューと同じ ? で開く")
			continue
		}
		assert.True(t, nonText[b.Key], "文字になるキーを操作に使わない。文字にならないキーなら nonText に足す: %v", b.Key)
	}
}

func TestSearchKeys_EnterとShift付きのEnterを分ける(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		kb   input.MockKeyboard
		want inputmapper.ActionID
	}{
		{"Enterで選んで閉じる", input.MockKeyboard{ebiten.KeyEnter: 1}, inputmapper.ActionMenuSelect},
		{"Shift+Enterで選んで留まる", input.MockKeyboard{ebiten.KeyEnter: 1, ebiten.KeyShiftLeft: 1}, actionSelectStay},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := keybind.Convert(tt.kb, searchKeys)

			require.True(t, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSearchMenuState_絞り込んだ行の先頭を選んで実行する(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	var ran []string
	run := func(label string) func(w.World) (es.Transition[w.World], error) {
		return func(w.World) (es.Transition[w.World], error) {
			ran = append(ran, label)
			return es.Transition[w.World]{Type: es.TransPop}, nil
		}
	}
	st := NewSearchMenu(func(w.World) []Choice {
		return []Choice{
			{Label: "Spawn prop: hearth", Run: run("hearth")},
			{Label: "Spawn enemy: stray dog", Run: run("dog")},
		}
	})
	require.NoError(t, st.OnStart(world))
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return "", false }
	st.query = "dog"
	_, err := st.Update(world)
	require.NoError(t, err)

	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return inputmapper.ActionMenuSelect, true }
	tr, err := st.Update(world)

	require.NoError(t, err)
	assert.Equal(t, es.TransPop, tr.Type)
	assert.Equal(t, []string{"dog"}, ran)
}

func TestSearchMenuState_見出しを飛ばして先頭の選択肢を選ぶ(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	var ran []string
	st := NewSearchMenu(func(w.World) []Choice {
		return []Choice{
			{Label: "Props", Header: true},
			{Label: "Spawn prop: hearth", Run: func(w.World) (es.Transition[w.World], error) {
				ran = append(ran, "hearth")
				return es.Transition[w.World]{Type: es.TransPop}, nil
			}},
		}
	})
	require.NoError(t, st.OnStart(world))
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return "", false }
	_, err := st.Update(world)
	require.NoError(t, err)

	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return inputmapper.ActionMenuSelect, true }
	tr, err := st.Update(world)

	require.NoError(t, err)
	assert.Equal(t, es.TransPop, tr.Type)
	assert.Equal(t, []string{"hearth"}, ran)
}

func TestSearchMenuState_見出しの下の選択肢を1段下げる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	st := NewSearchMenu(func(w.World) []Choice {
		return []Choice{{Label: "Close"}, {Label: "Props", Header: true}, {Label: "Spawn prop: hearth"}}
	})
	require.NoError(t, st.OnStart(world))
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return "", false }

	_, err := st.Update(world)

	require.NoError(t, err)
	assert.Equal(t, []int{0, 0, 1}, st.mount.GetProps().Indents)
}

func TestSearchMenuState_文字が変わるとカーソルを先頭へ戻す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	st := NewSearchMenu(func(w.World) []Choice {
		return []Choice{{Label: "Spawn prop: hearth"}, {Label: "Spawn enemy: rat"}, {Label: "Spawn enemy: stray dog"}}
	})
	require.NoError(t, st.OnStart(world))
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return "", false }
	_, err := st.Update(world)
	require.NoError(t, err)
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return inputmapper.ActionMenuDown, true }
	_, err = st.Update(world)
	require.NoError(t, err)
	require.Equal(t, 1, st.cursor())

	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return "", false }
	st.query = "enemy"
	_, err = st.Update(world)

	require.NoError(t, err)
	assert.Equal(t, 0, st.cursor())
}

func TestSearchMenuState_DoAction(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		query       string
		disabled    bool
		choiceTrans es.TransType
		action      inputmapper.ActionID
		want        es.TransType
		wantRan     bool
	}{
		{"Esc で閉じる", "", false, es.TransPop, inputmapper.ActionMenuCancel, es.TransPop, false},
		{"? でキー一覧のヘルプを開く", "", false, es.TransPop, inputmapper.ActionOpenKeyHelp, es.TransPush, false},
		{"選ぶと実行して行の遷移で閉じる", "", false, es.TransPop, inputmapper.ActionMenuSelect, es.TransPop, true},
		{"Shift と選ぶと実行しても閉じない", "", false, es.TransPop, actionSelectStay, es.TransNone, true},
		{"Shift と選んでも別の画面へ進む遷移は進む", "", false, es.TransPush, actionSelectStay, es.TransPush, true},
		{"カーソルの行が使えなければ選んでも実行しない", "", true, es.TransPop, inputmapper.ActionMenuSelect, es.TransNone, false},
		{"一致する行が無ければ選んでも何もしない", "turret", false, es.TransPop, inputmapper.ActionMenuSelect, es.TransNone, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t, testutil.WithUI())
			ran := false
			st := NewSearchMenu(func(w.World) []Choice {
				return []Choice{{Label: "Spawn prop: door", Run: func(w.World) (es.Transition[w.World], error) {
					ran = true
					return es.Transition[w.World]{Type: tt.choiceTrans}, nil
				}}}
			})
			require.NoError(t, st.OnStart(world))
			world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return "", false }
			st.query = tt.query
			_, err := st.Update(world)
			require.NoError(t, err)
			if tt.disabled {
				require.Equal(t, 0, st.cursor())
				st.matches[0].Disabled = true
			}

			tr, err := st.DoAction(world, tt.action)

			require.NoError(t, err)
			assert.Equal(t, tt.want, tr.Type)
			assert.Equal(t, tt.wantRan, ran)
		})
	}
}

func TestSearchMenuState_ステート遷移を求めた行はShiftと選んでも閉じる(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	st := NewSearchMenu(func(w.World) []Choice {
		return []Choice{{Label: "Generate debug stage", Run: popAfter(func(world w.World) error {
			return lifecycle.RequestStateChange(world, gc.WarpDungeonEnterWithPlannerEvent(dungeon.DebugTownID, debugTownLayout))
		})}}
	})
	require.NoError(t, st.OnStart(world))
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return "", false }
	_, err := st.Update(world)
	require.NoError(t, err)

	tr, err := st.DoAction(world, actionSelectStay)

	require.NoError(t, err)
	assert.Equal(t, es.TransPop, tr.Type, "閉じないと求めが処理されず、次の求めが重なってエラーになる")
	assert.True(t, lifecycle.HasStateChangeRequest(world))
}
