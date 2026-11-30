package input

import (
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	// KeyRepeatInitialDelay はキーリピート開始までの遅延
	KeyRepeatInitialDelay = 500 * time.Millisecond

	// KeyRepeatInterval はキーリピートの間隔
	KeyRepeatInterval = 50 * time.Millisecond
)

// keyRepeatState はキーリピート状態を管理する
type keyRepeatState struct {
	pressStartTime time.Time // キーが押され始めた時刻
	lastRepeatTime time.Time // 最後にリピートした時刻
}

// KeyboardInput はキーボード入力を抽象化するインターフェース
type KeyboardInput interface {
	IsKeyJustPressed(key ebiten.Key) bool
	IsKeyPressed(key ebiten.Key) bool
	EnterReleased() (released, shifted bool)    // Enterキーが押下-押上のワンセットで押されたかと、その押下中にShiftが押されたか
	IsKeyPressedWithRepeat(key ebiten.Key) bool // キーリピート機能付きの押下判定
}

// sharedKeyboardInput はシングルトンのキーボード入力実装。
// キー状態をインスタンスフィールドとして保持する
type sharedKeyboardInput struct {
	enter           enterSession                   // Enterキーの押下セッション
	keyRepeatStates map[ebiten.Key]*keyRepeatState // キーリピート状態
	mu              sync.Mutex
}

// enterSession は Enter の押下押上の1セットと、その押下中に Shift が押されたかを追う。
// 本物の入力とモックが同じ遷移を通るよう、キーの状態を受け取る純粋な遷移にする
type enterSession struct {
	pressed bool // 前に見た時に Enter が押されていたか
	shift   bool // 今か直近の押下中に Shift が押されたか
}

// step は今のフレームの Enter と Shift の押下を受けて状態を進める。
// 押下から押上に移った時だけ released を返し、shifted はその押下中のどこかで Shift が押されたかを返す
func (e *enterSession) step(enterDown, shiftDown bool) (released, shifted bool) {
	if enterDown {
		e.shift = (e.pressed && e.shift) || shiftDown
	}
	released = e.pressed && !enterDown
	e.pressed = enterDown
	return released, e.shift
}

var (
	keyboardInstance KeyboardInput
	once             sync.Once
)

// GetSharedKeyboardInput は共有されるキーボード入力インスタンスを返す
func GetSharedKeyboardInput() KeyboardInput {
	once.Do(func() {
		keyboardInstance = &sharedKeyboardInput{
			keyRepeatStates: make(map[ebiten.Key]*keyRepeatState),
		}
	})
	return keyboardInstance
}

func (s *sharedKeyboardInput) IsKeyJustPressed(key ebiten.Key) bool {
	return inpututil.IsKeyJustPressed(key)
}

func (s *sharedKeyboardInput) IsKeyPressed(key ebiten.Key) bool {
	return ebiten.IsKeyPressed(key)
}

// EnterReleased はEnterキーが押下-押上のワンセットで押されたかと、その押下中のどこかでShiftが押されていたかを返す。
// Enter は離した時に発火するので、離す前にShiftを離しても押していた間の意図で判定できる。
// shifted は released が true の時だけ意味を持つ
func (s *sharedKeyboardInput) EnterReleased() (released, shifted bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.enter.step(ebiten.IsKeyPressed(ebiten.KeyEnter), ebiten.IsKeyPressed(ebiten.KeyShift))
}

// IsKeyPressedWithRepeat はキーリピート機能付きの押下判定を行う
func (s *sharedKeyboardInput) IsKeyPressedWithRepeat(key ebiten.Key) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 初回押下
	if inpututil.IsKeyJustPressed(key) {
		now := time.Now()
		s.keyRepeatStates[key] = &keyRepeatState{
			pressStartTime: now,
			lastRepeatTime: now,
		}
		return true
	}

	// キーが押され続けている場合
	if ebiten.IsKeyPressed(key) {
		state, exists := s.keyRepeatStates[key]
		if !exists {
			return false
		}

		now := time.Now()
		pressDuration := now.Sub(state.pressStartTime)

		// 初回遅延未経過
		if pressDuration < KeyRepeatInitialDelay {
			return false
		}

		// リピート間隔チェック
		timeSinceLastRepeat := now.Sub(state.lastRepeatTime)
		if timeSinceLastRepeat >= KeyRepeatInterval {
			state.lastRepeatTime = now
			return true
		}

		return false
	}

	// キーが離された場合、状態をクリア
	delete(s.keyRepeatStates, key)
	return false
}
