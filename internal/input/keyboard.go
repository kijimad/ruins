package input

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// Keyboard はキーボードを読む装置
type Keyboard interface {
	// PressDuration はキーを押している間のフレーム数を返す。押していなければ0、押したフレームが1
	PressDuration(key ebiten.Key) int
}

// EbitenKeyboard は Ebiten が毎フレーム数える押している間のフレーム数を返す
type EbitenKeyboard struct{}

var _ Keyboard = EbitenKeyboard{}

// PressDuration は左右どちらにも当たる ebiten.KeyShift のようなキーには常に0を返すので、左右のキーで問う
func (EbitenKeyboard) PressDuration(key ebiten.Key) int {
	return inpututil.KeyPressDuration(key)
}
