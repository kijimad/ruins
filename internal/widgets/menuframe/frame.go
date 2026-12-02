package menuframe

import (
	"image"

	"github.com/kijimaD/ruins/internal/widgets/uiresource"
)

// Frame はメニューの画面を組むのに要る値をまとめる
type Frame struct {
	UI uiresource.UIResources
	// Size は画面の大きさ
	Size image.Point
	// MessageAreaHeight は画面の下のメッセージ欄の高さ。メニューはこの手前で止まる
	MessageAreaHeight int
}
