package systems

import (
	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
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
	q := query.ActiveFilter2[gc.EnemySpawner, gc.GridElement](world).Query()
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

// sendRaid はスポナー spawner の範囲の中にいる巣の敵を全て襲撃に出し、次の襲撃の時を進める。巣の敵は、縄張りの中心が
// スポナーのマスの縄張りの敵で、範囲の近くにいる動かない敵や見回りの敵は出さない。累計は、範囲の外にいて襲撃に出なかった
// 巣の敵の数にする。0に戻すと、残った巣の敵の分だけ次の襲撃で上限を超える。出した数を返す
func sendRaid(world w.World, spawner ecs.Entity) int {
	sp := world.Components.EnemySpawner.Get(spawner)
	center := world.Components.GridElement.Get(spawner).Coord
	sp.NextRaid += query.SpawnerRaidEvery
	sent, kept := 0, 0
	q := query.ActiveFilter2[gc.SoloAI, gc.GridElement](world).Query()
	for q.Next() {
		solo, g := q.Get()
		if solo.Movement != rawschema.Territorial || solo.Origin != center || !query.IsEnemy(world, q.Entity()) {
			continue
		}
		if geometry.ChebyshevDistance(center, g.Coord) > int(sp.Radius) {
			kept++
			continue
		}
		solo.Movement = rawschema.Converge
		sent++
	}
	sp.Spawned = kept
	return sent
}

// raidDanger は位置 at の北の深さから危険度を返す
func raidDanger(world w.World, at consts.Coord[consts.Tile]) consts.Danger {
	sb := query.GetSeamlessBand(world)
	if sb == nil || sb.ChunkH <= 0 {
		return consts.MinDanger
	}
	return query.DangerLevelForDepth(consts.NorthDepth(sb.SpawnChunkY(), sb.AbsChunkRow(at.Y)))
}
