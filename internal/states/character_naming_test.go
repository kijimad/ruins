package states

import (
	"testing"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	es "github.com/kijimaD/ruins/internal/engine/states"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/hooks"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/input"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/testutil"

	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNameValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		{
			name:     "1文字の名前は有効",
			input:    "A",
			expected: true,
		},
		{
			name:     "10文字の名前は有効",
			input:    "ABCDEFGHIJ",
			expected: true,
		},
		{
			name:     "空文字は無効",
			input:    "",
			expected: false,
		},
		{
			name:     "11文字の名前は無効",
			input:    "ABCDEFGHIJK",
			expected: false,
		},
		{
			name:     "日本語1文字は有効",
			input:    "あ",
			expected: true,
		},
		{
			name:     "日本語10文字は有効",
			input:    "あいうえおかきくけこ",
			expected: true,
		},
		{
			name:     "日本語11文字は無効",
			input:    "あいうえおかきくけこさ",
			expected: false,
		},
		{
			name:     "混合文字で10文字は有効",
			input:    "Ash太郎1234",
			expected: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			nameLen := utf8.RuneCountInString(tt.input)
			isValid := nameLen >= nameMinLength && nameLen <= nameMaxLength
			assert.Equal(t, tt.expected, isValid)
		})
	}
}

func TestCharacterNamingState_OnStart(t *testing.T) {
	t.Parallel()

	state := &CharacterNamingState{}
	world := testutil.InitTestWorld(t)

	err := state.OnStart(world)
	require.NoError(t, err)
	assert.NotNil(t, state.mount, "mountが初期化されている")
}

func TestCharacterNamingState_OnStart_WithExistingPlayer(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	state := &CharacterNamingState{}
	require.NoError(t, state.OnStart(world))

	props := state.mount.GetProps()
	assert.Equal(t, "Ash", props.CurrentName, "既存プレイヤー名が初期値に設定される")
}

func TestCharacterNamingState_OnStart_既存プレイヤー名を訳して初期値にする(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	query.GetUserSettings(world).Language = i18n.PseudoLang
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	state := &CharacterNamingState{}
	require.NoError(t, state.OnStart(world))

	assert.Equal(t, "Ａｓｈ", state.mount.GetProps().CurrentName)
}

func TestConfirmName_ChangesPlayerName(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	st := &CharacterNamingState{}
	st.mount = hooks.NewMount[namingProps]()
	st.mount.SetProps(namingProps{CurrentName: "NewName"})

	transition := st.confirmName(world)
	assert.Equal(t, es.TransPop, transition.Type, "名前変更成功でTransPop")

	playerEntity, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	nameComp := world.Components.Name.Get(playerEntity)
	assert.Equal(t, gc.Name{Name: "Ash", Custom: "NewName"}, *nameComp)
}

func TestConfirmName_Japanese(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	st := &CharacterNamingState{}
	st.mount = hooks.NewMount[namingProps]()
	st.mount.SetProps(namingProps{CurrentName: "太郎"})

	transition := st.confirmName(world)
	assert.Equal(t, es.TransPop, transition.Type, "日本語名で成功")

	playerEntity, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	nameComp := world.Components.Name.Get(playerEntity)
	assert.Equal(t, gc.Name{Name: "Ash", Custom: "太郎"}, *nameComp)
}

func TestConfirmName_InvalidLength(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	st := &CharacterNamingState{}
	st.mount = hooks.NewMount[namingProps]()

	// 空文字は無効
	st.mount.SetProps(namingProps{CurrentName: ""})
	transition := st.confirmName(world)
	assert.Equal(t, es.TransNone, transition.Type, "空文字でTransNone")

	props := st.mount.GetProps()
	assert.NotEmpty(t, props.ErrorMessage, "エラーメッセージが設定される")

	// 名前は変更されていない
	playerEntity, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	nameComp := world.Components.Name.Get(playerEntity)
	assert.Equal(t, gc.Name{Name: "Ash"}, *nameComp)
}

func TestConfirmName_TooLong(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	st := &CharacterNamingState{}
	st.mount = hooks.NewMount[namingProps]()

	// 11文字は無効
	st.mount.SetProps(namingProps{CurrentName: "ABCDEFGHIJK"})
	transition := st.confirmName(world)
	assert.Equal(t, es.TransNone, transition.Type, "長すぎる名前でTransNone")

	props := st.mount.GetProps()
	assert.NotEmpty(t, props.ErrorMessage, "エラーメッセージが設定される")

	// 名前は変更されていない
	playerEntity, err := query.GetPlayerEntity(world)
	require.NoError(t, err)
	nameComp := world.Components.Name.Get(playerEntity)
	assert.Equal(t, gc.Name{Name: "Ash"}, *nameComp)
}

func TestConfirmName_NewPlayer(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	// プレイヤーがいない状態

	st := &CharacterNamingState{}
	st.mount = hooks.NewMount[namingProps]()
	st.mount.SetProps(namingProps{CurrentName: "NewPlayer"})

	transition := st.confirmName(world)
	assert.Equal(t, es.TransPush, transition.Type, "新規プレイヤーでTransPush")
}

func TestCharacterNamingState_DoAction_Cancel(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	_, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 5, Y: 5}, "ash")
	require.NoError(t, err)

	state := &CharacterNamingState{}
	require.NoError(t, state.OnStart(world))

	transition, err := state.DoAction(world, inputmapper.ActionMenuCancel)
	require.NoError(t, err)
	assert.Equal(t, es.TransPop, transition.Type, "既存プレイヤーでキャンセルはTransPop")
}

func TestCharacterNamingState_DoAction_Cancel_NewPlayer(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t)
	// プレイヤーがいない状態

	state := &CharacterNamingState{}
	require.NoError(t, state.OnStart(world))

	transition, err := state.DoAction(world, inputmapper.ActionMenuCancel)
	require.NoError(t, err)
	assert.Equal(t, es.TransReplace, transition.Type, "新規プレイヤーでキャンセルはTransReplace")
}

func TestNewCharacterNamingState(t *testing.T) {
	t.Parallel()

	factory := NewCharacterNamingState
	state, err := factory()
	require.NoError(t, err)
	assert.NotNil(t, state, "Stateが作成される")
	_, ok := state.(*CharacterNamingState)
	assert.True(t, ok, "CharacterNamingState型である")
}

func TestAppendText(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		current     string
		typed       string
		maxLen      int
		reserved    string
		want        string
		wantChanged bool
	}{
		{"打った文字を後ろに足す", "sp", "awn", 40, "", "spawn", true},
		{"予約した文字と改行は足さない", "", "dog?\n", 40, searchReservedChars, "dog", true},
		{"予約した文字だけなら変わらない", "dog", "?", 40, searchReservedChars, "dog", false},
		{"最大の文字数で止める", "abc", "def", 4, "", "abcd", true},
		{"名前はマークアップの区切りを足さない", "", "a<b>c", 10, gamelog.MarkupReservedChars, "abc", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, changed := appendText(tt.current, []rune(tt.typed), tt.maxLen, tt.reserved)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantChanged, changed)
		})
	}
}

func TestTrimLastRune(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		text string
		want string
	}{
		{"末尾の1文字を消す", "dog", "do"},
		{"マルチバイトの文字も1文字として消す", "野良犬", "野良"},
		{"空なら空のまま", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, trimLastRune(tt.text))
		})
	}
}

func TestNamingKeys_Enterで決めEscで戻る(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		kb   input.MockKeyboard
		want inputmapper.ActionID
	}{
		{"Enterで決める", input.MockKeyboard{ebiten.KeyEnter: 1}, inputmapper.ActionMenuSelect},
		{"Escで戻る", input.MockKeyboard{ebiten.KeyEscape: 1}, inputmapper.ActionMenuCancel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, ok := keybind.Convert(tt.kb, namingKeys)

			require.True(t, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestReadTextInput_Backspaceは繰り返しの決まりで末尾を消す(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		frames      int
		wantText    string
		wantChanged bool
	}{
		{"押したフレームで消す", 1, "ab", true},
		{"押したままの次のフレームでは消さない", 2, "abc", false},
		{"押して30フレーム後から繰り返し消す", 31, "ab", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			world := testutil.InitTestWorld(t)
			world.Resources.Input.Keyboard = input.MockKeyboard{ebiten.KeyBackspace: tt.frames}

			text, changed := readTextInput(world, "abc", nameMaxLength, "")

			assert.Equal(t, tt.wantText, text)
			assert.Equal(t, tt.wantChanged, changed)
		})
	}
}
