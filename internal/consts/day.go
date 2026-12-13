package consts

// DayNumber は何日目かを表す。1日目が1。
//
// 1日のターン数 Day と紛れないよう、日付は DayNumber と呼ぶ。経過ターンとの行き来は DayOf と StartTurn だけで行う。
type DayNumber int

// DayOf は経過ターン turn が何日目かを返す。turn は0以上で、turn 0 が1日目の始まり
func DayOf(turn Turn) DayNumber {
	return DayNumber(turn/Day) + 1
}

// StartTurn は d 日目が始まる経過ターンを返す。d は1以上
func (d DayNumber) StartTurn() Turn {
	return Turn(d-1) * Day
}
