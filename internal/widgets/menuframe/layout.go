package menuframe

import (
	"image"

	"github.com/kijimaD/ruins/internal/widgets/theme"
)

// logTopY はゲームログ領域の上端Yを返す。モーダルやパネルをログに被らせないための基準にする
func logTopY(f Frame) int {
	return f.Size.Y - f.MessageAreaHeight - theme.Space3
}

// ModalRect は大きめモーダル、タブ画面など、の矩形を返す。画面をひと回り小さくし、ログ領域の
// 手前で止める。上端は他のウィンドウと同じ MenuWindowTop で揃え、下はログ予約ぶんを空ける。
// 配置だけを決めるので f.UI は読まない
func ModalRect(f Frame) image.Rectangle {
	sw := f.Size.X
	sh := f.Size.Y
	logReserve := sh - logTopY(f) + theme.Space3
	return image.Rect(theme.MenuModalMarginX, theme.MenuWindowTop, sw-theme.MenuModalMarginX, sh-logReserve)
}

// WindowRect は小さめウィンドウの標準矩形を返す。詳細モーダルやパネルを置く共通の位置で、
// 画面ごとに位置合わせをしなくてよいようにする。横は画面中央、上端は他のウィンドウと同じ
// MenuWindowTop で揃える。配置だけを決めるので f.UI は読まない
func WindowRect(f Frame) image.Rectangle {
	windowWidth, windowHeight := 400, 400
	screenWidth := f.Size.X
	x := screenWidth/2 - windowWidth/2
	y := theme.MenuWindowTop
	return image.Rect(x, y, x+windowWidth, y+windowHeight)
}
