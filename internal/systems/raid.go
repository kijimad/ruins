package systems

import (
	"cmp"
	"slices"

	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/geometry"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// RaidSystem はスポナーの襲撃を進める。襲撃の日の夜明けに予告し、スポナーが持つ次の襲撃のターンちょうどに、巣の範囲の敵の
// 動き方を rawschema.Converge にして拠点へ向かわせる。湧かせ直さず、巣にいる敵をそのまま出す。襲撃に出た敵は夜が明けても
// 倒されるまで拠点を狙い続ける。どれも地上が現ステージのときだけ働かせる
type RaidSystem struct{}

// String はシステム名を返す
func (sys *RaidSystem) String() string {
	return "RaidSystem"
}

// Update は終わろうとしているターンの経過ターンで、予告と襲撃のどちらに当たるかを見る
func (sys *RaidSystem) Update(world w.World) error {
	if !query.IsOnOverworld(world) {
		return nil
	}
	turn := query.GetGameTime(world).TotalTurns
	var raiding []ecs.Entity
	warn := false
	q := query.ActiveFilter2[gc.EnemySpawner, gc.GridElement](world).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		sp, _ := q.Get()
		// 判断を止めている間に過ぎた襲撃は起こさない。予告していない襲撃を、地上へ戻った直後に起こさないように
		sp.NextRaid = query.AdvancePast(sp.NextRaid, turn)
		if sp.NextRaid == turn {
			raiding = append(raiding, q.Entity())
		}
		if turn%gc.TurnsPerDay == 0 && query.SameDay(turn, sp.NextRaid) {
			warn = true
		}
	}
	if warn {
		gamelog.New(query.GetGameLog(world)).
			Markup(gamelog.Tag("system", query.T(world, "Something is gathering in the snow. They will come tonight."))).
			Log()
	}
	if len(raiding) == 0 {
		return nil
	}
	sent := 0
	for _, spawner := range raiding {
		sent += sendRaid(world, spawner)
	}
	if sent == 0 {
		return nil
	}
	gamelog.New(query.GetGameLog(world)).
		Markup(gamelog.Tag("system", query.T(world, "They are coming out of the dark."))).
		Log()
	// 眠りは近くに敵が見えると覚めるが、巣は遠いので、寄ってからでは支度の時間が無い。眠り以外の作業は止めない
	if player, err := query.GetPlayerEntity(world); err == nil && world.Components.Sleeping.Has(player) {
		activity.CancelActivity(player, "woke up to the raid", world)
	}
	return nil
}

// sendRaid はスポナー spawner の範囲の中にいる巣の敵を襲撃に出し、次の襲撃の時を進める。巣の敵は、縄張りの中心が
// スポナーのマスの、まだ襲撃に出ていない敵である。普通の敵は湧いた位置を縄張りの中心にし、スポナーのマスには湧かないので、
// 範囲の近くにいる動かない敵や見回りの敵は巣の敵に入らない。スポナーに近い縄張りの巣の敵を、上限の
// spawnerGuardShare 分の1まで守りとして残す。道を失ってうろつく巣の敵はスポナーに留まらないので、守りにせず襲撃に出す。襲撃の時に巣の外で待ち、群れが出払った後のスポナーを壊す手を塞ぐ。
// 累計は、残した守りと、範囲の外にいて襲撃に出なかった巣の敵の数にする。0に戻すと、残った巣の敵の分だけ次の襲撃で
// 上限を超える。出した数を返す
func sendRaid(world w.World, spawner ecs.Entity) int {
	sp := world.Components.EnemySpawner.Get(spawner)
	center := world.Components.GridElement.Get(spawner).Coord
	sp.NextRaid += query.SpawnerRaidEvery
	type member struct {
		solo *gc.SoloAI
		dist int
	}
	var inside []member
	kept := 0
	q := query.ActiveFilter2[gc.SoloAI, gc.GridElement](world).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		solo, g := q.Get()
		// 縄張りへ戻る道を失ってうろつく敵になった巣の敵も数える。数えないと、生きているのに累計から抜けて上限を超えて足される
		if solo.Movement == rawschema.Converge || solo.Origin != center || !query.IsEnemy(world, q.Entity()) {
			continue
		}
		d := geometry.ChebyshevDistance(center, g.Coord)
		if d > int(sp.Radius) {
			kept++
			continue
		}
		inside = append(inside, member{solo, d})
	}
	slices.SortStableFunc(inside, func(a, b member) int { return cmp.Compare(a.dist, b.dist) })
	guards := spawnerCap(world, spawner) / spawnerGuardShare
	sent := 0
	for _, m := range inside {
		if guards > 0 && m.solo.Movement == rawschema.Territorial {
			guards--
			kept++
			continue
		}
		m.solo.Movement = rawschema.Converge
		sent++
	}
	sp.Spawned = kept
	return sent
}
