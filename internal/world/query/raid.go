package query

import (
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// spawnerEveryDays はスポナーが現れる間隔と、2回目からの襲撃の間隔の日数
const spawnerEveryDays = 5

// spawnerFirstRaidDays はスポナーが現れてから最初の襲撃までの日数
const spawnerFirstRaidDays = 2

// SpawnerRaidEvery はスポナーが2回目からの襲撃に来る間隔のターン数
const SpawnerRaidEvery = spawnerEveryDays * consts.Day

// SpawnerAppearsAt は経過ターン turn がちょうどスポナーの現れる夜明けのターンかを返す
func SpawnerAppearsAt(turn consts.Turn) bool {
	day, offset := dayAndOffset(turn)
	return offset == 0 && day%spawnerEveryDays == 0
}

// NextSpawnerAppearTurn は経過ターン turn より後で、最初にスポナーが現れる経過ターンを返す
func NextSpawnerAppearTurn(turn consts.Turn) consts.Turn {
	day, _ := dayAndOffset(turn)
	next := consts.DayNumber((int(day)/spawnerEveryDays + 1) * spawnerEveryDays)
	return gc.StartTurnAt(next, gc.TimeDawn)
}

// FirstRaidTurn は経過ターン appear に現れたスポナーが、最初の襲撃に来る経過ターンを返す。襲撃は夜の始まりに来る
func FirstRaidTurn(appear consts.Turn) consts.Turn {
	day, _ := dayAndOffset(appear)
	return gc.StartTurnAt(day+spawnerFirstRaidDays, gc.TimeNight)
}

// Nest は巣のスポナーの位置と、巣として建てる施設の id
type Nest struct {
	Tile     plane.Coord[consts.Tile]
	Facility rawschema.FacilityId
}

// Nests は帯の中の壊れていないスポナーの巣を返す
func Nests(world w.World) []Nest {
	var out []Nest
	q := ActiveFilter2[gc.EnemySpawner, gc.GridElement](world).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		s, g := q.Get()
		out = append(out, Nest{Tile: g.Coord, Facility: s.Facility})
	}
	return out
}

// AdvancePast は at が turn より前なら、turn 以後になるまで SpawnerRaidEvery ずつ進めて返す
func AdvancePast(at, turn consts.Turn) consts.Turn {
	for at < turn {
		at += SpawnerRaidEvery
	}
	return at
}

// SameDay は経過ターン a と b が同じ日かを返す
func SameDay(a, b consts.Turn) bool {
	return consts.DayOf(a) == consts.DayOf(b)
}

// NextRaidTurn は帯の中のスポナーのうち、turn 以後で一番近い襲撃の経過ターンを返す。スポナーが無ければ false を返す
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

// RaidTargets は襲撃の敵が狙う的の位置を返す。今の段では敵はプレイヤーだけを攻撃するので、プレイヤーの位置にする。
// プレイヤーがいなければ空を返す
func RaidTargets(world w.World) []plane.Coord[consts.Tile] {
	player, err := GetPlayerEntity(world)
	if err != nil || !world.Components.GridElement.Has(player) {
		return nil
	}
	return []plane.Coord[consts.Tile]{world.Components.GridElement.Get(player).Coord}
}

// dayAndOffset は経過ターンを、何日目かとその日の中のターンに分ける
func dayAndOffset(turn consts.Turn) (consts.DayNumber, consts.Turn) {
	return consts.DayOf(turn), turn % consts.Day
}
