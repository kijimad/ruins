package query

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// spawnerEveryDays はスポナーが現れる間隔と、2回目からの襲撃の間隔の日数。この倍数の日の夜明けに現れる。2つを同じ値に
// するので、どのスポナーも同じ日に襲撃に来る
const spawnerEveryDays = 5

// spawnerFirstRaidDays はスポナーが現れてから最初の襲撃までの日数
const spawnerFirstRaidDays = 2

// raidStartTurn は襲撃の日の中のターン。夜の始まり
const raidStartTurn consts.Turn = 1000

// SpawnerRaidEvery はスポナーが2回目からの襲撃に来る間隔のターン数
const SpawnerRaidEvery = consts.Turn(spawnerEveryDays) * gc.TurnsPerDay

// SpawnerAppearsAt は経過ターン turn がちょうどスポナーの現れる夜明けのターンかを返す
func SpawnerAppearsAt(turn consts.Turn) bool {
	day, offset := dayAndOffset(turn)
	return offset == 0 && day%spawnerEveryDays == 0
}

// NextSpawnerAppearTurn は経過ターン turn より後で、最初にスポナーが現れる経過ターンを返す
func NextSpawnerAppearTurn(turn consts.Turn) consts.Turn {
	day, _ := dayAndOffset(turn)
	next := (day/spawnerEveryDays + 1) * spawnerEveryDays
	return consts.Turn(next-1) * gc.TurnsPerDay
}

// FirstRaidTurn は経過ターン appear に現れたスポナーが、最初の襲撃に来る経過ターンを返す
func FirstRaidTurn(appear consts.Turn) consts.Turn {
	day, _ := dayAndOffset(appear)
	return consts.Turn(day-1+spawnerFirstRaidDays)*gc.TurnsPerDay + raidStartTurn
}

// SpawnerTiles は帯の中の壊れていないスポナーの位置を返す
func SpawnerTiles(world w.World) []consts.Coord[consts.Tile] {
	var out []consts.Coord[consts.Tile]
	q := ActiveFilter2[gc.EnemySpawner, gc.GridElement](world).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		_, g := q.Get()
		out = append(out, g.Coord)
	}
	return out
}

// AdvancePast は経過ターン at が turn より前なら、turn 以後になるまで SpawnerRaidEvery ずつ進めて返す。過ぎた襲撃の時を
// 次の周期の時にそろえる
func AdvancePast(at, turn consts.Turn) consts.Turn {
	for at < turn {
		at += SpawnerRaidEvery
	}
	return at
}

// SameDay は経過ターン a と b が同じ日かを返す
func SameDay(a, b consts.Turn) bool {
	da, _ := dayAndOffset(a)
	db, _ := dayAndOffset(b)
	return da == db
}

// NextRaidTurn は帯の中のスポナーのうち、経過ターン turn 以後で一番近い襲撃の経過ターンを返す。スポナーが持つ次の襲撃の時が
// 過ぎていれば、襲撃の間隔ずつ進めた時を返す。スポナーが無ければ false を返す
func NextRaidTurn(world w.World, turn consts.Turn) (consts.Turn, bool) {
	var next consts.Turn
	found := false
	q := ActiveFilter1[gc.EnemySpawner](world).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		at := AdvancePast(q.Get().NextRaid, turn)
		if !found || at < next {
			next, found = at, true
		}
	}
	return next, found
}

// RaidTargets は襲撃の敵が狙う的の位置を返す。現ステージのキューブで、展開しているかに関わらない。畳んだまま夜を
// 越せばキューブを守らずに済む、という抜け道を作らない。キューブが無ければプレイヤーの位置にし、どちらも無ければ空を返す
func RaidTargets(world w.World) []consts.Coord[consts.Tile] {
	var out []consts.Coord[consts.Tile]
	q := ActiveFilter2[gc.Cube, gc.GridElement](world).Query()
	for q.Next() {
		_, g := q.Get()
		out = append(out, g.Coord)
	}
	if len(out) > 0 {
		return out
	}
	player, err := GetPlayerEntity(world)
	if err != nil || !world.Components.GridElement.Has(player) {
		return nil
	}
	return []consts.Coord[consts.Tile]{world.Components.GridElement.Get(player).Coord}
}

// dayAndOffset は経過ターンを、1から数える日付とその日の中のターンに分ける
func dayAndOffset(turn consts.Turn) (int, consts.Turn) {
	return int(turn/gc.TurnsPerDay) + 1, turn % gc.TurnsPerDay
}
