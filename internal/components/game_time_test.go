package components

import (
	"testing"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGameTime_startsAtDawn は新規ゲームの GameTime が経過0・夜明け・1日目から始まることを確認する。
func TestGameTime_startsAtDawn(t *testing.T) {
	t.Parallel()

	gt := &GameTime{} // 新規ゲームの初期値
	assert.Equal(t, consts.Turn(0), gt.TotalTurns, "経過ターンは0始まり")
	assert.Equal(t, TimeDawn, gt.GetTimeOfDay(), "夜明けから始まる")
	assert.Equal(t, 1, gt.GetDayNumber(), "1日目から始まる")
}

// TestGameTime_GetTimeOfDay は経過ターンから時間帯を導けることを確認する。
// 経過0は夜明けで、そこから朝・昼・夕・夜・深夜と進む
func TestGameTime_GetTimeOfDay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		totalTurns consts.Turn
		expected   TimeOfDay
	}{
		{"経過0は夜明け", 0, TimeDawn},
		{"夜明けの終わり", TurnsPerTimeOfDay - 1, TimeDawn},
		{"朝の始まり", TurnsPerTimeOfDay, TimeMorning},
		{"朝の終わり", 2*TurnsPerTimeOfDay - 1, TimeMorning},
		{"昼の始まり", 2 * TurnsPerTimeOfDay, TimeDay},
		{"昼の終わり", 3*TurnsPerTimeOfDay - 1, TimeDay},
		{"夕の始まり", 3 * TurnsPerTimeOfDay, TimeEvening},
		{"夕の終わり", 4*TurnsPerTimeOfDay - 1, TimeEvening},
		{"夜の始まり", 4 * TurnsPerTimeOfDay, TimeNight},
		{"夜の終わり", 5*TurnsPerTimeOfDay - 1, TimeNight},
		{"深夜の始まり", 5 * TurnsPerTimeOfDay, TimeMidnight},
		{"深夜の終わり", turnsPerDay - 1, TimeMidnight},
		{"2日目の夜明け", turnsPerDay, TimeDawn},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gt := &GameTime{TotalTurns: tt.totalTurns}
			assert.Equal(t, tt.expected, gt.GetTimeOfDay())
		})
	}
}

// TestGameTime_GetDayNumber は経過ターンから経過日数を導けることを確認する。
// turn 0 が1日目の夜明けなので、日付は turnsPerDay ごとに繰り上がる
func TestGameTime_GetDayNumber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		totalTurns consts.Turn
		expected   int
	}{
		{"経過0は1日目", 0, 1},
		{"1日目の終わり", turnsPerDay - 1, 1},
		{"2日目の始まり", turnsPerDay, 2},
		{"3日目の始まり", 2 * turnsPerDay, 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gt := &GameTime{TotalTurns: tt.totalTurns}
			assert.Equal(t, tt.expected, gt.GetDayNumber())
		})
	}
}

// TestGameTime_GetSeason は経過日数に対応する季節を確認する。
func TestGameTime_GetSeason(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		day      int
		expected Season
	}{
		{"1日目は春", 1, SeasonSpring},
		{"8日目も春", 8, SeasonSpring},
		{"9日目は夏", 9, SeasonSummer},
		{"17日目は秋", 17, SeasonAutumn},
		{"25日目は冬", 25, SeasonWinter},
		{"33日目は翌年の春", 33, SeasonSpring},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gt := &GameTime{TotalTurns: consts.Turn(tt.day-1) * turnsPerDay}
			assert.Equal(t, tt.day, gt.GetDayNumber(), "前提: 当該日を指す")
			assert.Equal(t, tt.expected, gt.GetSeason())
		})
	}
}

// TestGameTime_GetDaylightLerp は前後の時間帯アンカーとその間の位置 0..1 を確認する。
// 各時間帯の中心を境目のアンカーとする。turn 0 は Dawn の中心から半区間手前なので、
// 前日 Midnight の中心と当日 Dawn の中心のちょうど中間になる。
func TestGameTime_GetDaylightLerp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		totalTurns consts.Turn
		wantFrom   TimeOfDay
		wantTo     TimeOfDay
		wantT      float64
	}{
		{"経過0はMidnightとDawnの中間", 0, TimeMidnight, TimeDawn, 0.5},
		{"Dawnの中心はDawnからMorningへの起点", TurnsPerTimeOfDay / 2, TimeDawn, TimeMorning, 0},
		{"DawnとMorningの区切りはその中間", TurnsPerTimeOfDay, TimeDawn, TimeMorning, 0.5},
		{"Morningの中心はMorningからDayへの起点", TurnsPerTimeOfDay * 3 / 2, TimeMorning, TimeDay, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gt := &GameTime{TotalTurns: tt.totalTurns}
			from, to, lerpT := gt.GetDaylightLerp()
			assert.Equal(t, tt.wantFrom, from)
			assert.Equal(t, tt.wantTo, to)
			assert.InDelta(t, tt.wantT, lerpT, 0.001)
		})
	}
}

func TestGameTime_Advance(t *testing.T) {
	t.Parallel()

	gt := &GameTime{TotalTurns: 0}
	gt.Advance()
	assert.Equal(t, 1, int(gt.TotalTurns))

	gt.Advance()
	assert.Equal(t, 2, int(gt.TotalTurns))
}

// TestGameTime_AdvanceToNextTimeOfDay は次の時間帯の開始ターンまで進むことを確認する。
// start は経過ターン。区切りは TurnsPerTimeOfDay ごとなので、次の区切りへ丸める
func TestGameTime_AdvanceToNextTimeOfDay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		start     consts.Turn
		wantTurns consts.Turn
	}{
		{"区切りの途中から次の区切りへ", TurnsPerTimeOfDay / 2, TurnsPerTimeOfDay},
		{"区切りちょうどから次の区切りへ", TurnsPerTimeOfDay, 2 * TurnsPerTimeOfDay},
		{"区切りの途中から次の区切りへ2", 3*TurnsPerTimeOfDay + 1, 4 * TurnsPerTimeOfDay},
		{"日をまたぐ区切りへ", turnsPerDay - 1, turnsPerDay},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gt := &GameTime{TotalTurns: tt.start}
			gt.AdvanceToNextTimeOfDay()
			assert.Equal(t, int(tt.wantTurns), int(gt.TotalTurns))
		})
	}
}

// TestGameTime_AdvanceToNextTimeOfDay_常に1つ進む はどの経過ターンから呼んでも
// 時間帯がちょうど1つ進むことを保証する。どの時間帯からでも差は変わらない
func TestGameTime_AdvanceToNextTimeOfDay_常に1つ進む(t *testing.T) {
	t.Parallel()

	for start := consts.Turn(0); start < turnsPerDay*2; start += 37 {
		gt := &GameTime{TotalTurns: start}
		before := gt.GetTimeOfDay()
		gt.AdvanceToNextTimeOfDay()
		after := gt.GetTimeOfDay()
		// 時間帯の総数は1日のターン数を時間帯あたりのターン数で割った値
		timeOfDayCount := int(turnsPerDay / TurnsPerTimeOfDay)
		want := TimeOfDay((int(before) + 1) % timeOfDayCount)
		assert.Equal(t, want, after, "start=%d では1つ次の時間帯になるべき", start)
	}
}

func TestGameTime_AdvanceToNextSeason_季節を1つ進める(t *testing.T) {
	t.Parallel()

	gt := &GameTime{}
	assert.Equal(t, SeasonSpring, gt.GetSeason(), "初期は春")

	gt.AdvanceToNextSeason()
	assert.Equal(t, SeasonSummer, gt.GetSeason())
	gt.AdvanceToNextSeason()
	assert.Equal(t, SeasonAutumn, gt.GetSeason())
	gt.AdvanceToNextSeason()
	assert.Equal(t, SeasonWinter, gt.GetSeason())
	gt.AdvanceToNextSeason()
	assert.Equal(t, SeasonSpring, gt.GetSeason(), "冬の次は翌年の春へ折り返す")
}

// TestGameTime_AdvanceToNextSeason_周期途中から呼んでも1つ進む は、季節周期の境界ちょうどでない
// 経過ターンから呼んでも、ちょうど次の季節の開始へ進むことを固定する。
func TestGameTime_AdvanceToNextSeason_周期途中から呼んでも1つ進む(t *testing.T) {
	t.Parallel()

	// 春の周期の途中
	gt := &GameTime{TotalTurns: turnsPerSeason / 2}
	require.Equal(t, SeasonSpring, gt.GetSeason(), "前提: 春")

	gt.AdvanceToNextSeason()
	assert.Equal(t, SeasonSummer, gt.GetSeason(), "1度で次の季節へ進む")
}

func TestGameTime_SeasonJustChanged(t *testing.T) {
	t.Parallel()

	// 春から夏へ切り替わるのは turnsPerSeason。ここで GetDayNumber が8日目から9日目へ繰り上がる
	tests := []struct {
		name  string
		turns consts.Turn
		want  bool
	}{
		{"開始ターンは変化なし", 0, false},
		{"季節が切り替わるターン", turnsPerSeason, true},
		{"切り替わりの直前は変化なし", turnsPerSeason - 1, false},
		{"切り替わりの次は変化なし", turnsPerSeason + 1, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gt := &GameTime{TotalTurns: tt.turns}
			assert.Equal(t, tt.want, gt.SeasonJustChanged())
		})
	}
}

func TestGameTime_TimeOfDayJustChanged(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		turns       consts.Turn
		wantTOD     TimeOfDay
		wantChanged bool
	}{
		{"開始ターンは変化なし", 0, TimeDawn, false},
		{"朝へ入るターン", TurnsPerTimeOfDay, TimeMorning, true},
		{"昼へ入るターン", 2 * TurnsPerTimeOfDay, TimeDay, true},
		{"時間帯の途中は変化なし", 2*TurnsPerTimeOfDay + 1, TimeDay, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gt := &GameTime{TotalTurns: tt.turns}
			tod, changed := gt.TimeOfDayJustChanged()
			assert.Equal(t, tt.wantTOD, tod)
			assert.Equal(t, tt.wantChanged, changed)
		})
	}
}
