package inputmapper

// ActionID はアクションの一意な識別子
type ActionID string

// Source は1フレームぶんの入力を Action として返す供給源。第2返り値が偽なら入力なし。
// 本番はキーボードから変換した Action を返し、再生ドライバは Action 列をそのまま返す。
// キー入力を経由せずに Action を供給するための、入力層の唯一の差し替え点になる
type Source func() (ActionID, bool)

// 画面を開閉するアクション
const (
	// ActionOpenKeyHelp は現在の文脈のキー一覧ヘルプを開く
	ActionOpenKeyHelp ActionID = "open_key_help"
	ActionCloseMenu   ActionID = "close_menu"
)

// メニュー操作アクション
const (
	ActionMenuUp     ActionID = "menu_up"
	ActionMenuDown   ActionID = "menu_down"
	ActionMenuLeft   ActionID = "menu_left"
	ActionMenuRight  ActionID = "menu_right"
	ActionMenuSelect ActionID = "menu_select"
	// ActionMenuSelectAmount は束から動かす個数を選んで決める
	ActionMenuSelectAmount ActionID = "menu_select_amount"
	ActionMenuCancel       ActionID = "menu_cancel"
	ActionMenuTabNext      ActionID = "menu_tab_next"
	ActionMenuTabPrev      ActionID = "menu_tab_prev"
)

// メッセージウィンドウ系アクション
const (
	ActionConfirm ActionID = "confirm" // メッセージ確認
	ActionSkip    ActionID = "skip"    // メッセージスキップ
)
