package input

import (
	"github.com/hajimehoshi/ebiten/v2"
)

// MockKeyboard はキーごとの押している間のフレーム数を返すテスト用のキーボード
type MockKeyboard map[ebiten.Key]int

// PressDuration は表に書いたフレーム数を返す。表に無いキーは押していない
func (m MockKeyboard) PressDuration(key ebiten.Key) int {
	return m[key]
}
