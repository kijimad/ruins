package input

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetSharedKeyboardInput_同一インスタンスを返す(t *testing.T) {
	t.Parallel()

	// シングルトンの同一性は具体型 *sharedKeyboardInput のポインタで比較する。
	// KeyboardInput インターフェース値を assert.Same に渡すと内部ポインタの
	// 取り出しが testify の実装に依存するため、意図が曖昧になる
	keyboard1, ok1 := GetSharedKeyboardInput().(*sharedKeyboardInput)
	keyboard2, ok2 := GetSharedKeyboardInput().(*sharedKeyboardInput)

	require.True(t, ok1)
	require.True(t, ok2)
	assert.Same(t, keyboard1, keyboard2, "GetSharedKeyboardInput()は同一インスタンスを返す")
}

func TestMockKeyboardInput_Enterキー押下押上のワンセットとResetで状態が変化する(t *testing.T) {
	t.Parallel()

	mock := NewMockKeyboardInput()

	mock.SetKeyPressed(ebiten.KeyEnter, true)
	released, _ := mock.EnterReleased()
	assert.False(t, released, "押下状態のみでは検出されない")

	mock.SetKeyPressed(ebiten.KeyEnter, false)
	released, _ = mock.EnterReleased()
	assert.True(t, released, "押下-押上のワンセットで検出される")

	released, _ = mock.EnterReleased()
	assert.False(t, released, "押上状態での連続検出は発生しない")

	mock.Reset()
	assert.False(t, mock.IsKeyPressed(ebiten.KeyEnter), "Reset()後にキー状態がクリアされる")
}

func TestMockKeyboardInput_押下押上シミュレートを繰り返すたびに検出される(t *testing.T) {
	t.Parallel()

	mock := NewMockKeyboardInput()

	mock.SimulateEnterPressRelease()
	released, _ := mock.EnterReleased()
	assert.True(t, released, "初回の押下-押上セットが検出される")

	mock.SimulateEnterPressRelease()
	released, _ = mock.EnterReleased()
	assert.True(t, released, "2回目の押下-押上セットが検出される")

	mock.SetKeyPressed(ebiten.KeyEnter, true)
	released, _ = mock.EnterReleased()
	assert.False(t, released, "押下のみでは検出されない")
	released, _ = mock.EnterReleased()
	assert.False(t, released, "押下継続中は検出されない")

	mock.SetKeyPressed(ebiten.KeyEnter, false)
	released, _ = mock.EnterReleased()
	assert.True(t, released, "押上時に検出される")
}

func TestMockKeyboardInput_各キー状態をセットしResetでクリアされる(t *testing.T) {
	t.Parallel()

	mock := NewMockKeyboardInput()

	assert.False(t, mock.IsKeyPressed(ebiten.KeyA))
	mock.SetKeyPressed(ebiten.KeyA, true)
	assert.True(t, mock.IsKeyPressed(ebiten.KeyA))

	assert.False(t, mock.IsKeyJustPressed(ebiten.KeyB))
	mock.SetKeyJustPressed(ebiten.KeyB, true)
	assert.True(t, mock.IsKeyJustPressed(ebiten.KeyB))

	assert.False(t, mock.IsKeyPressedWithRepeat(ebiten.KeyC))
	mock.SetKeyPressedWithRepeat(ebiten.KeyC, true)
	assert.True(t, mock.IsKeyPressedWithRepeat(ebiten.KeyC))

	mock.Reset()
	assert.False(t, mock.IsKeyPressed(ebiten.KeyA))
	assert.False(t, mock.IsKeyJustPressed(ebiten.KeyB))
	assert.False(t, mock.IsKeyPressedWithRepeat(ebiten.KeyC))
}

func TestMockKeyboardInput_KeyboardInputインターフェースを満たす(t *testing.T) {
	t.Parallel()

	var _ KeyboardInput = NewMockKeyboardInput()
}

func TestSharedKeyboardInput_IsKeyPressed_未押下ならfalseを返す(t *testing.T) {
	t.Parallel()

	keyboard := GetSharedKeyboardInput()

	assert.False(t, keyboard.IsKeyPressed(ebiten.KeyA), "テスト環境では実際のキー入力が発生しないため常にfalse")
}

func TestSharedKeyboardInput_IsKeyJustPressed_未押下ならfalseを返す(t *testing.T) {
	t.Parallel()

	keyboard := GetSharedKeyboardInput()

	assert.False(t, keyboard.IsKeyJustPressed(ebiten.KeyB), "テスト環境では実際のキー入力が発生しないため常にfalse")
}

func TestSharedKeyboardInput_EnterReleased_未押下が続く間はfalseを返す(t *testing.T) {
	t.Parallel()

	// GetSharedKeyboardInput()のシングルトンは他のテストとEnterの押下セッションを共有するため、
	// 独立したインスタンスを直接生成して他テストの実行順序に依存しないようにする
	keyboard := &sharedKeyboardInput{keyRepeatStates: make(map[ebiten.Key]*keyRepeatState)}

	// 実際のキー入力が発生しない環境では押下-押上のセットが成立しないため、
	// 何度呼んでもfalseのままであることを確認する
	released, _ := keyboard.EnterReleased()
	assert.False(t, released)
	released, _ = keyboard.EnterReleased()
	assert.False(t, released)
}

func TestSharedKeyboardInput_IsKeyPressedWithRepeat_未押下ならfalseを返す(t *testing.T) {
	t.Parallel()

	keyboard := GetSharedKeyboardInput()

	assert.False(t, keyboard.IsKeyPressedWithRepeat(ebiten.KeyC), "テスト環境では実際のキー入力が発生しないため常にfalse")
}

func TestEnterSession_step_押上で発火し押していた間のShiftを返す(t *testing.T) {
	t.Parallel()

	type frame struct{ enter, shift bool }
	tests := []struct {
		name        string
		frames      []frame
		wantRelease bool
		wantShift   bool
	}{
		{name: "Shiftを先に離しても押していた間のShiftを返す", frames: []frame{{true, true}, {true, false}, {false, false}}, wantRelease: true, wantShift: true},
		{name: "押下の途中で足したShiftも返す", frames: []frame{{true, false}, {true, true}, {false, true}}, wantRelease: true, wantShift: true},
		{name: "Shiftを押さなければShiftを返さない", frames: []frame{{true, false}, {false, false}}, wantRelease: true, wantShift: false},
		{name: "前の押下のShiftを次の押下に持ち越さない", frames: []frame{{true, true}, {false, false}, {true, false}, {false, false}}, wantRelease: true, wantShift: false},
		{name: "押下中は発火しない", frames: []frame{{true, true}, {true, true}}, wantRelease: false, wantShift: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var e enterSession
			var released, shifted bool
			for _, f := range tt.frames {
				released, shifted = e.step(f.enter, f.shift)
			}
			assert.Equal(t, tt.wantRelease, released)
			assert.Equal(t, tt.wantShift, shifted)
		})
	}
}
