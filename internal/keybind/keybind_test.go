package keybind

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/input"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/resources"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/stretchr/testify/assert"
)

// TestReadInput は本番と再生で唯一分岐する点の挙動を固定する。world が供給源を持つなら
// そこから読み、持たないならキーボードから変換する
func TestReadInput(t *testing.T) {
	t.Parallel()

	t.Run("供給源があればそこから読む", func(t *testing.T) {
		t.Parallel()
		world := w.World{Resources: &resources.Resources{
			InputSource: func() (inputmapper.ActionID, bool) { return inputmapper.ActionMenuSelect, true },
		}}

		action, ok := ReadInput(world, nil)

		assert.True(t, ok)
		assert.Equal(t, inputmapper.ActionMenuSelect, action)
	})

	t.Run("供給源が偽を返せば入力なしになる", func(t *testing.T) {
		t.Parallel()
		world := w.World{Resources: &resources.Resources{
			InputSource: func() (inputmapper.ActionID, bool) { return "", false },
		}}

		action, ok := ReadInput(world, nil)

		assert.False(t, ok, "供給源が尽きたフレームは入力なしとして扱う")
		assert.Equal(t, inputmapper.ActionID(""), action)
	})

	t.Run("供給源が無ければキーボード経路になる", func(t *testing.T) {
		t.Parallel()
		world := w.World{Resources: &resources.Resources{Keyboard: input.MockKeyboard{ebiten.KeyEscape: 1}}}

		action, ok := ReadInput(world, MenuCommon)

		assert.True(t, ok)
		assert.Equal(t, inputmapper.ActionMenuCancel, action)
	})
}

// TestConvertKeys はキー→Action 変換を固定する。従来は各 state のキー直読みに散っていて
// テストが届かなかった対応を、モックキーボードでまとめて検証する
func TestConvertKeys(t *testing.T) {
	t.Parallel()

	t.Run("共通キーの対応", func(t *testing.T) {
		t.Parallel()
		cases := []struct {
			name string
			kb   input.MockKeyboard
			want inputmapper.ActionID
		}{
			{"Escapeでキャンセル", input.MockKeyboard{ebiten.KeyEscape: 1}, inputmapper.ActionMenuCancel},
			{"左でページ前へ", input.MockKeyboard{ebiten.KeyArrowLeft: 1}, inputmapper.ActionMenuLeft},
			{"右でページ次へ", input.MockKeyboard{ebiten.KeyArrowRight: 1}, inputmapper.ActionMenuRight},
			{"上でカーソル上", input.MockKeyboard{ebiten.KeyArrowUp: 1}, inputmapper.ActionMenuUp},
			{"下でカーソル下", input.MockKeyboard{ebiten.KeyArrowDown: 1}, inputmapper.ActionMenuDown},
			{"Tabでタブ次へ", input.MockKeyboard{ebiten.KeyTab: 1}, inputmapper.ActionMenuTabNext},
			{"Shift+Tabでタブ前へ", input.MockKeyboard{ebiten.KeyTab: 1, ebiten.KeyShiftLeft: 1}, inputmapper.ActionMenuTabPrev},
			{"Enterで決定", input.MockKeyboard{ebiten.KeyEnter: 1}, inputmapper.ActionMenuSelect},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				action, ok := Convert(tc.kb, MenuCommon)

				assert.True(t, ok)
				assert.Equal(t, tc.want, action)
			})
		}
	})

	t.Run("キーが無ければ入力なし", func(t *testing.T) {
		t.Parallel()
		action, ok := Convert(input.MockKeyboard{}, MenuCommon)

		assert.False(t, ok)
		assert.Equal(t, inputmapper.ActionID(""), action)
	})

	t.Run("束縛表のShift条件", func(t *testing.T) {
		t.Parallel()
		bindings := []Binding{
			{Key: ebiten.KeyX, Shift: ShiftForbidden, Action: inputmapper.ActionOpenItemDetail},
			{Key: ebiten.KeyX, Shift: ShiftRequired, Action: inputmapper.ActionVerbExamine},
			{Key: ebiten.KeyD, Shift: ShiftAny, Action: inputmapper.ActionVerbPlace},
		}
		cases := []struct {
			name string
			kb   input.MockKeyboard
			want inputmapper.ActionID
		}{
			{"Shift無しのxは詳細", input.MockKeyboard{ebiten.KeyX: 1}, inputmapper.ActionOpenItemDetail},
			{"左Shift+xは調べる", input.MockKeyboard{ebiten.KeyX: 1, ebiten.KeyShiftLeft: 1}, inputmapper.ActionVerbExamine},
			{"右Shift+xは調べる", input.MockKeyboard{ebiten.KeyX: 1, ebiten.KeyShiftRight: 1}, inputmapper.ActionVerbExamine},
			{"前から押したままのShiftも効く", input.MockKeyboard{ebiten.KeyX: 1, ebiten.KeyShiftLeft: 100}, inputmapper.ActionVerbExamine},
			{"ShiftAnyはShift無しでも効く", input.MockKeyboard{ebiten.KeyD: 1}, inputmapper.ActionVerbPlace},
			{"ShiftAnyはShift付きでも効く", input.MockKeyboard{ebiten.KeyD: 1, ebiten.KeyShiftLeft: 1}, inputmapper.ActionVerbPlace},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				action, ok := Convert(tc.kb, bindings)

				assert.True(t, ok)
				assert.Equal(t, tc.want, action)
			})
		}
	})

	t.Run("Shift+Enterは押したフレームのShiftで数を選ぶ", func(t *testing.T) {
		t.Parallel()
		table := MustMerge(MenuCommon, MenuSelectAmount)

		action, ok := Convert(input.MockKeyboard{ebiten.KeyEnter: 1, ebiten.KeyShiftLeft: 5}, table)

		assert.True(t, ok)
		assert.Equal(t, inputmapper.ActionMenuSelectAmount, action)
	})
}

// TestReadKeyboard は入力供給源があってもキーボードから読むことを固定する
func TestReadKeyboard(t *testing.T) {
	t.Parallel()
	world := w.World{Resources: &resources.Resources{
		InputSource: func() (inputmapper.ActionID, bool) { return inputmapper.ActionMenuCancel, true },
		Keyboard:    input.MockKeyboard{ebiten.KeyEnter: 1},
	}}

	action, ok := ReadKeyboard(world, MenuCommon)

	assert.True(t, ok)
	assert.Equal(t, inputmapper.ActionMenuSelect, action)
}

// TestMustMerge は表の合成が条件の重なりを構築時に拒否することを固定する。
// 実行時に表を重ねる階層を持たない代わりに、影で食う組はここで即死させる
func TestMustMerge(t *testing.T) {
	t.Parallel()

	t.Run("同じキーの重なりは拒否する", func(t *testing.T) {
		t.Parallel()
		frag := []Binding{{Key: ebiten.KeyEscape, Action: inputmapper.ActionCloseMenu}}

		assert.Panics(t, func() { MustMerge(frag, MenuCommon) },
			"共通表の Escape と重なるので合成できない")
	})

	t.Run("ShiftAnyは条件付きの行とも重なる", func(t *testing.T) {
		t.Parallel()
		// デバッグ表の Slash が ShiftAny のままヘルプの Shift+Slash を影で食った実バグの形
		debug := []Binding{{Key: ebiten.KeySlash, Action: inputmapper.ActionOpenDebugMenu}}
		help := []Binding{{Key: ebiten.KeySlash, Shift: ShiftRequired, Action: inputmapper.ActionOpenKeyHelp}}

		assert.Panics(t, func() { MustMerge(debug, help) })
	})

	t.Run("Shift条件が互いに素なら合成できる", func(t *testing.T) {
		t.Parallel()
		debug := []Binding{{Key: ebiten.KeySlash, Shift: ShiftForbidden, Action: inputmapper.ActionOpenDebugMenu}}
		help := []Binding{{Key: ebiten.KeySlash, Shift: ShiftRequired, Action: inputmapper.ActionOpenKeyHelp}}

		table := MustMerge(debug, help)

		assert.Len(t, table, 2)
	})

}

// TestConvertKeys_押下モード は押している間のフレーム数ごとに発火するかを固定する。
// PressJust は押したフレームだけ、PressRepeat は押したフレームと、30フレーム後から3フレームごとに発火する
func TestConvertKeys_押下モード(t *testing.T) {
	t.Parallel()

	fired := func(mode PressMode, frames []int) []int {
		bindings := []Binding{{Key: ebiten.KeyH, Press: mode, Action: inputmapper.ActionMoveWest}}
		var got []int
		for _, d := range frames {
			if _, ok := Convert(input.MockKeyboard{ebiten.KeyH: d}, bindings); ok {
				got = append(got, d)
			}
		}
		return got
	}
	frames := make([]int, 41)
	for i := range frames {
		frames[i] = i
	}

	assert.Equal(t, []int{1}, fired(PressJust, frames))
	assert.Equal(t, []int{1, 31, 34, 37, 40}, fired(PressRepeat, frames))
}

// TestConvertKeys_押したままのEnter は、決定で次のメニューが開いても押したままの Enter で次のメニューが決まらないことを固定する
func TestConvertKeys_押したままのEnter(t *testing.T) {
	t.Parallel()

	var fired []int
	for d := range 41 {
		if _, ok := Convert(input.MockKeyboard{ebiten.KeyEnter: d}, MenuCommon); ok {
			fired = append(fired, d)
		}
	}

	assert.Equal(t, []int{1}, fired, "押したフレームだけ決まる")
}
