package menuloop

import (
	"github.com/kijimaD/ruins/internal/keybind"
	"github.com/kijimaD/ruins/internal/widgets/menuframe"
)

// Env は画面の組み立てに要る、ゲームを知らない値をまとめる。
// Screen と KeyHelpState はワールドからこれを作る関数を受け取り、ワールドの中身を読まない
type Env struct {
	Frame     menuframe.Frame
	Translate keybind.Translator
	Input     keybind.Input
	// KeyHelpTitle はキーの一覧の見出し。訳した後の文字列。
	// ゲームの側が query.T のリテラルで訳して入れる。Translate で訳すと msgid の検査が拾わない
	KeyHelpTitle string
}
