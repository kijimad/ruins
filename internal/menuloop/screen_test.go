package menuloop

import (
	"errors"
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/input"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/resources"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
	"github.com/kijimaD/ruins/internal/widgets/uicore"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dirtyTestModel は View の呼び出し回数を数えるだけの最小 Model。dirty ゲートの検証に使う。
// props は int で、テストが値を差し替えて再構築の有無を観測する
type dirtyTestModel struct {
	props     int
	viewCount int
}

func (m *dirtyTestModel) ConsumeTransition() es.Transition[w.World] { return es.Transition[w.World]{} }

func (m *dirtyTestModel) DoAction(_ w.World, _ inputmapper.ActionID) (es.Transition[w.World], error) {
	return es.Transition[w.World]{}, nil
}

func (m *dirtyTestModel) Fetch(_ w.World) (int, error) { return m.props, nil }

func (m *dirtyTestModel) Menu(_ int) MenuConfig { return MenuConfig{Key: "test", TabCount: 0} }

func (m *dirtyTestModel) ViewUI(_ w.World, _ Env, _ int, _ Selection) uicore.Drawable {
	m.viewCount++
	return uicore.NewGroup()
}

// flexModel は DoAction の挙動を差し替えられる Model[int] のテストダブル。
// Update の分岐を個別に固定するのに使う。Action の注入は world の入力供給源で行う
type flexModel struct {
	props         int
	menu          MenuConfig
	doAction      func(w.World, inputmapper.ActionID) (es.Transition[w.World], error)
	doActionCalls int
}

func (m *flexModel) ConsumeTransition() es.Transition[w.World] { return es.Transition[w.World]{} }

func (m *flexModel) DoAction(world w.World, action inputmapper.ActionID) (es.Transition[w.World], error) {
	m.doActionCalls++
	if m.doAction != nil {
		return m.doAction(world, action)
	}
	return es.Transition[w.World]{}, nil
}

func (m *flexModel) Fetch(_ w.World) (int, error) { return m.props, nil }

func (m *flexModel) Menu(_ int) MenuConfig { return m.menu }

func (m *flexModel) ViewUI(_ w.World, _ Env, _ int, _ Selection) uicore.Drawable {
	return uicore.NewGroup()
}

// testOverlay は Layer のテストダブル。受け取った操作を観測する
type testOverlay struct {
	active    bool
	handleErr error
	handled   []inputmapper.ActionID
}

func (o *testOverlay) Active() bool { return o.active }

// testOverlayKeys は testOverlay の束縛表。画面の表と区別できるよう Esc の1行だけにする
var testOverlayKeys = []keybind.Binding{{Key: ebiten.KeyEscape, Press: keybind.PressJust, Action: inputmapper.ActionMenuCancel, Label: "Back"}}

func (o *testOverlay) KeyBindings() []keybind.Binding { return testOverlayKeys }

func (o *testOverlay) HandleAction(_ w.World, action inputmapper.ActionID) error {
	o.handled = append(o.handled, action)
	return o.handleErr
}

var _ Layer[w.World] = (*testOverlay)(nil)

// testFrame は Screen のテストが使う画面の大きさとメッセージ欄の高さ。ページ行数の比較にも同じ値を使う
var testFrame = menuframe.Frame{Size: image.Pt(960, 720), MessageAreaHeight: 140}

// testEnv は world の入力元を渡す Env を作る。states の envOf は import が循環するので呼べない
func testEnv(world w.World) Env {
	return Env{Frame: testFrame, Input: world.Resources.Input}
}

// TestScreen_Props_更新後の値を返す は Props が mount 経由の現在値を読めることを固定する
func TestScreen_Props_更新後の値を返す(t *testing.T) {
	t.Parallel()
	model := &flexModel{props: 5, menu: MenuConfig{Key: "props"}}
	screen := NewScreen[w.World, int](model, testEnv)
	world := w.World{Resources: &resources.Resources{Input: keybind.Input{Keyboard: input.MockKeyboard{}}}}

	_, err := screen.Update(world)
	require.NoError(t, err)

	assert.Equal(t, 5, screen.Props())
}

// TestScreen_SetTab は範囲内のタブ移動と範囲外の無視を固定する
func TestScreen_SetTab(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		tab     int
		wantTab int
	}{
		{"範囲内のタブに移動する", 1, 1},
		{"負のタブ番号は無視する", -1, 0},
		{"範囲外の大きいタブ番号は無視する", 5, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			model := &flexModel{menu: MenuConfig{Key: "settab", TabCount: 3, ItemCounts: []int{1, 1, 1}}}
			screen := NewScreen[w.World, int](model, testEnv)
			world := w.World{Resources: &resources.Resources{Input: keybind.Input{Keyboard: input.MockKeyboard{}}}}

			// UseTabMenu で初期状態を登録してから SetTab で動かし、
			// 次の Update で選択位置に反映されたことを Selection 経由で確認する
			_, err := screen.Update(world)
			require.NoError(t, err)

			screen.SetTab(tt.tab)

			_, err = screen.Update(world)
			require.NoError(t, err)

			assert.Equal(t, tt.wantTab, screen.Selection().TabIndex)
		})
	}
}

// TestScreen_SetTab_TabCountが0なら何もしない は一覧を持たない画面で panic しないことを固定する
func TestScreen_SetTab_TabCountが0なら何もしない(t *testing.T) {
	t.Parallel()
	model := &flexModel{menu: MenuConfig{Key: "settabzero", TabCount: 0}}
	screen := NewScreen[w.World, int](model, testEnv)

	assert.NotPanics(t, func() {
		screen.SetTab(1)
	})
}

// TestScreen_Selection_初回はゼロ値を返す は Update 前の Selection がゼロ値であることを固定する
func TestScreen_Selection_初回はゼロ値を返す(t *testing.T) {
	t.Parallel()
	model := &flexModel{menu: MenuConfig{Key: "sel", TabCount: 2, ItemCounts: []int{1, 1}}}
	screen := NewScreen[w.World, int](model, testEnv)

	assert.Equal(t, Selection{}, screen.Selection())
}

// TestScreen_Draw は widget 未生成時と生成後の両方で panic しないことを固定する
func TestScreen_Draw(t *testing.T) {
	t.Parallel()
	t.Run("widget未生成ならpanicしない", func(t *testing.T) {
		t.Parallel()
		model := &flexModel{menu: MenuConfig{Key: "draw1"}}
		screen := NewScreen[w.World, int](model, testEnv)

		assert.NotPanics(t, func() {
			screen.Draw(ebiten.NewImage(1, 1))
		})
	})

	t.Run("Update後は保持しているUIを描画する", func(t *testing.T) {
		t.Parallel()
		model := &flexModel{menu: MenuConfig{Key: "draw2"}}
		screen := NewScreen[w.World, int](model, testEnv)
		world := w.World{Resources: &resources.Resources{Input: keybind.Input{Keyboard: input.MockKeyboard{}}}}

		_, err := screen.Update(world)
		require.NoError(t, err)

		assert.NotPanics(t, func() {
			screen.Draw(ebiten.NewImage(10, 10))
		})
	})
}

// TestScreen_activeOverlay は登録順で最初の Active な overlay を返すことを固定する
func TestScreen_activeOverlay(t *testing.T) {
	t.Parallel()

	t.Run("Activeなoverlayが無ければnilを返す", func(t *testing.T) {
		t.Parallel()
		model := &flexModel{menu: MenuConfig{Key: "ov1"}}
		ov := &testOverlay{active: false}
		screen := NewScreen[w.World, int](model, testEnv, ov)

		assert.Nil(t, screen.activeOverlay())
	})

	t.Run("登録順で最初のActiveなoverlayを返す", func(t *testing.T) {
		t.Parallel()
		model := &flexModel{menu: MenuConfig{Key: "ov2"}}
		ov1 := &testOverlay{active: false}
		ov2 := &testOverlay{active: true}
		screen := NewScreen[w.World, int](model, testEnv, ov1, ov2)

		assert.Same(t, ov2, screen.activeOverlay())
	})
}

// TestScreen_Update_overlay は Active な overlay が入力を専有し、DoAction を呼ばないことを固定する
func TestScreen_Update_overlay(t *testing.T) {
	t.Parallel()

	t.Run("Activeなら読んだ操作をoverlayに渡しDoActionを呼ばない", func(t *testing.T) {
		t.Parallel()
		model := &flexModel{menu: MenuConfig{Key: "ovupdate"}}
		ov := &testOverlay{active: true}
		screen := NewScreen[w.World, int](model, testEnv, ov)
		world := w.World{Resources: &resources.Resources{
			Input: keybind.Input{Source: func() (inputmapper.ActionID, bool) { return inputmapper.ActionMenuLeft, true }},
		}}

		_, err := screen.Update(world)
		require.NoError(t, err)

		assert.Equal(t, []inputmapper.ActionID{inputmapper.ActionMenuLeft}, ov.handled)
		assert.Equal(t, 0, model.doActionCalls)
	})

	t.Run("入力が無ければoverlayに何も渡さない", func(t *testing.T) {
		t.Parallel()
		model := &flexModel{menu: MenuConfig{Key: "ovnoinput"}}
		ov := &testOverlay{active: true}
		screen := NewScreen[w.World, int](model, testEnv, ov)
		world := w.World{Resources: &resources.Resources{
			Input: keybind.Input{Source: func() (inputmapper.ActionID, bool) { return "", false }},
		}}

		_, err := screen.Update(world)
		require.NoError(t, err)

		assert.Empty(t, ov.handled)
	})

	t.Run("ヘルプはoverlayに渡さずoverlayの表でキー一覧を重ねる", func(t *testing.T) {
		t.Parallel()
		model := &flexModel{menu: MenuConfig{Key: "ovhelp"}}
		ov := &testOverlay{active: true}
		screen := NewScreen[w.World, int](model, testEnv, ov)
		world := w.World{Resources: &resources.Resources{
			Input: keybind.Input{Source: func() (inputmapper.ActionID, bool) { return inputmapper.ActionOpenKeyHelp, true }},
		}}

		tr, err := screen.Update(world)
		require.NoError(t, err)

		assert.Equal(t, es.TransPush, tr.Type)
		require.Len(t, tr.NewStateFuncs, 1)
		st, err := tr.NewStateFuncs[0]()
		require.NoError(t, err)
		help, ok := st.(*KeyHelpState[w.World])
		require.True(t, ok)
		assert.Equal(t, testOverlayKeys, help.table, "画面の表でなく overlay の表で組む")
		assert.Empty(t, ov.handled)
	})

	t.Run("overlayがエラーを返せばUpdateもエラーを返す", func(t *testing.T) {
		t.Parallel()
		wantErr := errors.New("overlay input failed")
		model := &flexModel{menu: MenuConfig{Key: "ovupdateerr"}}
		ov := &testOverlay{active: true, handleErr: wantErr}
		screen := NewScreen[w.World, int](model, testEnv, ov)
		world := w.World{Resources: &resources.Resources{
			Input: keybind.Input{Source: func() (inputmapper.ActionID, bool) { return inputmapper.ActionMenuSelect, true }},
		}}

		_, err := screen.Update(world)

		require.ErrorIs(t, err, wantErr)
		assert.Equal(t, []inputmapper.ActionID{inputmapper.ActionMenuSelect}, ov.handled)
	})
}

// TestScreen_Update_DoAction は DoAction の遷移・エラーがそのまま返ることを固定する
func TestScreen_Update_DoAction(t *testing.T) {
	t.Parallel()

	t.Run("遷移を返したらそのまま返す", func(t *testing.T) {
		t.Parallel()
		wantTrans := es.Transition[w.World]{Type: es.TransPop}
		model := &flexModel{
			menu: MenuConfig{Key: "trans"},
			doAction: func(_ w.World, _ inputmapper.ActionID) (es.Transition[w.World], error) {
				return wantTrans, nil
			},
		}
		screen := NewScreen[w.World, int](model, testEnv)
		world := w.World{Resources: &resources.Resources{
			Input: keybind.Input{Source: func() (inputmapper.ActionID, bool) { return inputmapper.ActionMenuSelect, true }},
		}}

		var got es.Transition[w.World]
		var err error
		got, err = screen.Update(world)

		require.NoError(t, err)
		assert.Equal(t, wantTrans, got)
		assert.Equal(t, 1, model.doActionCalls)
	})

	t.Run("エラーを返せばUpdateもエラーを返す", func(t *testing.T) {
		t.Parallel()
		wantErr := errors.New("do action failed")
		model := &flexModel{
			menu: MenuConfig{Key: "transerr"},
			doAction: func(_ w.World, _ inputmapper.ActionID) (es.Transition[w.World], error) {
				return es.Transition[w.World]{}, wantErr
			},
		}
		screen := NewScreen[w.World, int](model, testEnv)
		world := w.World{Resources: &resources.Resources{
			Input: keybind.Input{Source: func() (inputmapper.ActionID, bool) { return inputmapper.ActionMenuSelect, true }},
		}}

		var err error
		_, err = screen.Update(world)

		require.ErrorIs(t, err, wantErr)
		assert.Equal(t, 1, model.doActionCalls)
	})
}

// TestScreen_dirtyGateは変化時だけViewを組み直す は retained 化の核を固定する。
// props もカーソルも overlay も動かないフレームでは View を再構築せず、変化したフレームだけ組み直す
func TestScreen_dirtyGateは変化時だけViewを組み直す(t *testing.T) {
	t.Parallel()
	model := &dirtyTestModel{props: 1}
	screen := NewScreen[w.World, int](model, testEnv)
	world := w.World{Resources: &resources.Resources{Input: keybind.Input{Keyboard: input.MockKeyboard{}}}}

	_, err := screen.Update(world)
	require.NoError(t, err)
	assert.Equal(t, 1, model.viewCount, "初回は必ず組む")

	_, err = screen.Update(world)
	require.NoError(t, err)
	assert.Equal(t, 1, model.viewCount, "props もカーソルも不変なら再構築しない")

	model.props = 2
	_, err = screen.Update(world)
	require.NoError(t, err)
	assert.Equal(t, 2, model.viewCount, "props が変われば再構築する")

	_, err = screen.Update(world)
	require.NoError(t, err)
	assert.Equal(t, 2, model.viewCount, "再び不変なら据え置く")
}

// TestScreen_Update_移動系はDispatchだけでDoActionを呼ばない は入力ゲートの振り分けを固定する。
// カーソル移動系は Screen が吸い、DoAction には画面の意味を持つ Action だけが届く
func TestScreen_Update_移動系はDispatchだけでDoActionを呼ばない(t *testing.T) {
	t.Parallel()
	model := &flexModel{menu: MenuConfig{Key: "nav", TabCount: 1, ItemCounts: []int{3}}}
	screen := NewScreen[w.World, int](model, testEnv)
	world := w.World{Resources: &resources.Resources{
		Input: keybind.Input{Source: func() (inputmapper.ActionID, bool) { return inputmapper.ActionMenuDown, true }},
	}}

	var err error
	_, err = screen.Update(world)
	require.NoError(t, err)
	_, err = screen.Update(world)

	require.NoError(t, err)
	assert.Equal(t, 0, model.doActionCalls, "移動系は DoAction に届かない")
	assert.Equal(t, 1, screen.Selection().ItemIndex, "Dispatch でカーソルが1つ下がる")
}

func TestScreen_Update_見出しつきの自動のページ行数で右キーが1ページ繰る(t *testing.T) {
	t.Parallel()
	world := testutil.InitTestWorld(t, testutil.WithUI())
	perPage := menuframe.ListCapacity(testFrame, true, true)
	model := &flexModel{menu: MenuConfig{Key: "nav", TabCount: 2, ItemCounts: []int{perPage * 2, 1}, ItemsPerPage: ItemsPerPageAutoHeader}}
	screen := NewScreen[w.World, int](model, testEnv)
	world.Resources.Input.Source = func() (inputmapper.ActionID, bool) { return inputmapper.ActionMenuRight, true }

	var err error
	_, err = screen.Update(world)
	require.NoError(t, err)
	_, err = screen.Update(world)

	require.NoError(t, err)
	assert.Equal(t, Selection{ItemIndex: perPage, PageSize: perPage}, screen.Selection())
}
