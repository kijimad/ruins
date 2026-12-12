package consts

import (
	"fmt"
)

// Turn はターンで数える量。1 ＝ 1ターン。
//
// タイルの Tile やチャンクの Chunk と同じく単位を型で区別するスカラー。総経過ターン数・ターン番号・
// 経過ターン数など「ターンで数える量」を裸の int と取り違えないようにする。
// タイルやチャンクとの誤った演算を型が弾く。軸のような向きは持たない。
type Turn int

// Minute はゲーム内の1分のターン数。1日の長さはこれで決まる。時計に結び付く量は 3 * Minute のように分で書く
const Minute Turn = 2

// Hour はゲーム内の1時間のターン数
const Hour = 60 * Minute

// Day はゲーム内の1日のターン数
const Day = 24 * Hour

// Minutes は分の数。raw が時間を分で書く欄に使う
type Minutes int

// Turns は分をターン数に換算する
func (m Minutes) Turns() Turn {
	return Turn(m) * Minute
}

// String は時計アイコンを先頭に付けて「N ターン」を表す。燃焼の残ターンや給油で増えるターンなど、
// 時間量の表示に使う。通貨や熱量と同じく記号を先頭にし半角スペースで区切る
func (t Turn) String() string {
	return fmt.Sprintf("%s %d", IconClock, int(t))
}
