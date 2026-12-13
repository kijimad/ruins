package systems

import (
	"cmp"
	"slices"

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

// RaidSystem はスポナーの襲撃を進める。襲撃の日の夜明けに予告し、次の襲撃のターンちょうどに巣の敵を襲撃に出す。地上が
// 現ステージのときだけ働く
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
		// 過ぎた襲撃は予告していないので起こさない
		sp.NextRaid = query.AdvancePast(sp.NextRaid, turn)
		if sp.NextRaid == turn {
			raiding = append(raiding, q.Entity())
		}
		if turn%consts.Day == 0 && query.SameDay(turn, sp.NextRaid) {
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
	// 眠りは敵が見えてから覚めるので、遠い巣から来る群れには間に合わない。眠り以外の作業は止めない
	if player, err := query.GetPlayerEntity(world); err == nil && world.Components.Sleeping.Has(player) {
		activity.CancelActivity(player, "woke up to the raid", world)
	}
	return nil
}

// sendRaid はスポナーの範囲の中の巣の敵を襲撃に出し、次の襲撃の時を進める。スポナーに近い縄張りの巣の敵を、上限の
// spawnerGuardShare 分の1まで守りとして残す。出した数を返す。巣の敵は縄張りの中心がスポナーのマスの敵で、普通の敵は
// 湧いた位置を縄張りの中心にし、スポナーのマスには湧かないので混ざらない
func sendRaid(world w.World, spawner ecs.Entity) int {
	sp := world.Components.EnemySpawner.Get(spawner)
	center := world.Components.GridElement.Get(spawner).Coord
	sp.NextRaid += query.SpawnerRaidEvery
	type member struct {
		solo *gc.SoloAI
		dist int
	}
	var inside []member
	q := query.ActiveFilter2[gc.SoloAI, gc.GridElement](world).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		solo, g := q.Get()
		if solo.Movement == rawschema.Converge || solo.Origin != center || !query.IsEnemy(world, q.Entity()) {
			continue
		}
		if d := geometry.ChebyshevDistance(center, g.Coord); d <= int(sp.Radius) {
			inside = append(inside, member{solo, d})
		}
	}
	slices.SortStableFunc(inside, func(a, b member) int { return cmp.Compare(a.dist, b.dist) })
	guards := spawnerCap(world, spawner) / spawnerGuardShare
	sent := 0
	for _, m := range inside {
		if guards > 0 && m.solo.Movement == rawschema.Territorial {
			guards--
			continue
		}
		m.solo.Movement = rawschema.Converge
		sent++
	}
	return sent
}
