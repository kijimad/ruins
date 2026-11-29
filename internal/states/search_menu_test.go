package states

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFilterChoices(t *testing.T) {
	t.Parallel()
	choices := []Choice{
		{Label: "Spawns", Header: true},
		{Label: "Spawn enemy: stray dog (territorial)"},
		{Label: "Spawn prop: hearth"},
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
		{"空なら見出しの外の全てを返す", "", []string{"Spawn enemy: stray dog (territorial)", "Spawn prop: hearth", "Advance season"}},
		{"大文字と小文字を区別しない", "SPAWN", []string{"Spawn enemy: stray dog (territorial)", "Spawn prop: hearth"}},
		{"空白で区切った語を全て含む行だけを返す", "spawn dog", []string{"Spawn enemy: stray dog (territorial)"}},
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
		assert.True(t, nonText[b.Key], "文字になるキーを操作に使わない: %v", b.Key)
	}
}

func TestAppendText(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		current  string
		typed    string
		maxLen   int
		reserved string
		want     string
	}{
		{"打った文字を後ろに足す", "sp", "awn", 40, "", "spawn"},
		{"予約した文字と改行は足さない", "", "dog?\n", 40, searchHelpRune, "dog"},
		{"最大の文字数で止める", "abc", "def", 4, "", "abcd"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, _ := appendText(tt.current, []rune(tt.typed), tt.maxLen, tt.reserved)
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
	world.Resources.InputSource = func() (inputmapper.ActionID, bool) { return "", false }
	st.query = "dog"
	_, err := st.Update(world)
	require.NoError(t, err)

	world.Resources.InputSource = func() (inputmapper.ActionID, bool) { return inputmapper.ActionMenuSelect, true }
	tr, err := st.Update(world)

	require.NoError(t, err)
	assert.Equal(t, es.TransPop, tr.Type)
	assert.Equal(t, []string{"dog"}, ran)
}

func TestSearchMenuState_文字が変わるとカーソルを先頭へ戻す(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	st := NewSearchMenu(func(w.World) []Choice {
		return []Choice{{Label: "Spawn prop: hearth"}, {Label: "Spawn enemy: rat"}, {Label: "Spawn enemy: stray dog"}}
	})
	require.NoError(t, st.OnStart(world))
	world.Resources.InputSource = func() (inputmapper.ActionID, bool) { return "", false }
	_, err := st.Update(world)
	require.NoError(t, err)
	world.Resources.InputSource = func() (inputmapper.ActionID, bool) { return inputmapper.ActionMenuDown, true }
	_, err = st.Update(world)
	require.NoError(t, err)
	require.Equal(t, 1, st.cursor())

	world.Resources.InputSource = func() (inputmapper.ActionID, bool) { return "", false }
	st.query = "enemy"
	_, err = st.Update(world)

	require.NoError(t, err)
	assert.Equal(t, 0, st.cursor())
}

func TestSearchMenuState_DoAction(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		query   string
		action  inputmapper.ActionID
		want    es.TransType
		wantRan bool
	}{
		{"Esc で閉じる", "", inputmapper.ActionMenuCancel, es.TransPop, false},
		{"使えない行は選んでも実行しない", "locked", inputmapper.ActionMenuSelect, es.TransNone, false},
		{"一致する行が無ければ選んでも何もしない", "turret", inputmapper.ActionMenuSelect, es.TransNone, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t, testutil.WithUI())
			ran := false
			st := NewSearchMenu(func(w.World) []Choice {
				return []Choice{{Label: "Spawn prop: locked door", Disabled: true, Run: func(w.World) (es.Transition[w.World], error) {
					ran = true
					return es.Transition[w.World]{Type: es.TransPop}, nil
				}}}
			})
			require.NoError(t, st.OnStart(world))
			world.Resources.InputSource = func() (inputmapper.ActionID, bool) { return "", false }
			st.query = tt.query
			_, err := st.Update(world)
			require.NoError(t, err)

			tr, err := st.DoAction(world, tt.action)

			require.NoError(t, err)
			assert.Equal(t, tt.want, tr.Type)
			assert.Equal(t, tt.wantRan, ran)
		})
	}
}
