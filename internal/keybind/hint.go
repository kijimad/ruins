package keybind

import (
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/internal/inputmapper"
	"github.com/kijimaD/ruins/internal/widgets/theme"
)

// Translator は msgid を表示の言語に訳す。基盤の文言は差し込む値を持たないので引数を取らない
type Translator func(msgid string) string

// HintEntry はキー表記とラベル訳の組。ヒント行とキー一覧ヘルプが共有する表示単位。
// Keys は文字列文脈用の連結表記で、Tokens は粒のままの表記
type HintEntry struct {
	Keys   string
	Label  string
	Tokens []string
}

// HintEntries は束縛表から表示単位の一覧を導出する。表の順に並べ、Label が空の行は
// 隠しキーとして出さない。連続する同じ Label の行はキー表記を連結して1項目にまとめる。
// 隠しキーの行を挟んでも連続とみなすため、先に表示行だけへ絞ってからまとめる。
// tr が nil なら msgid をそのまま出す
func HintEntries(tr Translator, table []Binding) []HintEntry {
	var labeled []Binding
	for _, b := range table {
		if b.Label != "" {
			labeled = append(labeled, b)
		}
	}

	var entries []HintEntry
	for i := 0; i < len(labeled); {
		// i から同じ Label が続く範囲が1項目。j が範囲の終端に進む。
		// 同ラベルのキーは区切りなしで連結する。左右キーの Page なら Keys は "←→" になる
		var keys strings.Builder
		var tokens []string
		j := i
		for ; j < len(labeled) && labeled[j].Label == labeled[i].Label; j++ {
			keys.WriteString(KeyLabel(labeled[j]))
			tokens = append(tokens, KeyTokens(labeled[j])...)
		}
		entries = append(entries, HintEntry{Keys: keys.String(), Label: translate(tr, labeled[i].Label), Tokens: tokens})
		i = j
	}
	return entries
}

// NavHint は束縛表からキー操作ヒントの1行を組む。表を変えれば表示が追随し、
// 挙動とヒントの二重管理をなくす。戻る操作は常に最後に置くため、
// ActionMenuCancel と ActionCloseMenu の行だけ末尾へ回す
func NavHint(tr Translator, table []Binding) string {
	var rows []Binding
	var closes []Binding
	for _, b := range table {
		if b.Action == inputmapper.ActionMenuCancel || b.Action == inputmapper.ActionCloseMenu {
			closes = append(closes, b)
			continue
		}
		rows = append(rows, b)
	}
	parts := make([]string, 0, 8)
	for _, e := range HintEntries(tr, append(rows, closes...)) {
		parts = append(parts, e.Keys+" "+e.Label)
	}
	return strings.Join(parts, "   ")
}

// HelpHint はキー一覧ヘルプへの入口だけを示すフッター文字列を組む。
// 各画面の全キー列挙はヘルプ画面が担い、常設のフッターは入口の1項目に絞って画面を静かに保つ
func HelpHint(tr Translator) string {
	var rows []Binding
	for _, b := range MenuCommon {
		if b.Action == inputmapper.ActionOpenKeyHelp {
			rows = append(rows, b)
		}
	}
	return NavHint(tr, rows)
}

func translate(tr Translator, msgid string) string {
	if tr == nil {
		return msgid
	}
	return tr(msgid)
}

// KeyTokens は Binding のキー表記をトークン列で返す。Shift 併用は Shift 記号のトークンを前置する。
// 表記は全てアイコンフォントの箱なしグリフで、本文フォントの文字は混ぜない。
// フォント合成の倍率差でサイズが割れるのを防ぐ。キーキャップの箱は描画側が一律に敷く
func KeyTokens(b Binding) []string {
	if b.Key == ebiten.KeySlash && b.Shift == ShiftRequired {
		return []string{theme.IconQuestion}
	}
	keycap := keyToken(b.Key)
	if b.Shift == ShiftRequired {
		return []string{theme.IconKeyShift, keycap}
	}
	return []string{keycap}
}

// keyToken は1つのキーのキーキャップの表記を返す
func keyToken(key ebiten.Key) string {
	// 数字キーは数字グリフで表す
	if key >= ebiten.KeyDigit0 && key <= ebiten.KeyDigit9 {
		return string(theme.IconKeyDigitBase + rune(key-ebiten.KeyDigit0))
	}
	// 英字キーは英字グリフで表す
	if key >= ebiten.KeyA && key <= ebiten.KeyZ {
		return string(theme.IconKeyAlphaBase + rune(key-ebiten.KeyA))
	}
	switch key {
	case ebiten.KeyArrowLeft:
		return theme.IconArrowLeft
	case ebiten.KeyArrowRight:
		return theme.IconArrowRight
	case ebiten.KeyArrowUp:
		return theme.IconArrowUp
	case ebiten.KeyArrowDown:
		return theme.IconArrowDown
	case ebiten.KeyEnter:
		return theme.IconKeyEnter
	case ebiten.KeyEscape:
		return theme.IconKeyEsc
	case ebiten.KeySpace:
		return theme.IconKeySpace
	case ebiten.KeyTab:
		return theme.IconKeyTab
	case ebiten.KeyPeriod:
		return theme.IconKeyDot
	default:
		// 専用表記の無いキーは内部名をそのまま出す
		return key.String()
	}
}

// KeyLabel は Binding のキー表記を文字列文脈用に連結して返す。フッターなど
// 装飾を敷けない場所で使う。表記の規約は KeyTokens が持つが、? だけは ASCII で出す。
// 文字列文脈は本文フォントと混ざるため、倍率の違うアイコングリフではサイズが割れる
func KeyLabel(b Binding) string {
	if b.Key == ebiten.KeySlash && b.Shift == ShiftRequired {
		return "?"
	}
	return strings.Join(KeyTokens(b), "")
}
