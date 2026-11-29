package systems

import (
	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/geometry"
	"github.com/kijimaD/ruins/internal/raw"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

const (
	// nestEnemyTable は巣の敵の種類を引く raw の敵の表。1マスに1体ずつ湧かせるので、表の pack は見ない
	nestEnemyTable = "nest"
	// spawnerMinChunks と spawnerMaxChunks は、的から北へスポナーを置く距離のチャンク数。最小は、襲撃の群れが拠点へ
	// 着くまでに支度する手数を残す。北に置くのは、北へ発って逃げる時にスポナーを帯の外へ流すまでの距離を長くするため
	spawnerMinChunks = 5
	spawnerMaxChunks = 7
	// spawnerSideChunks は、的から東西へずらしてよいチャンク数
	spawnerSideChunks = 2
	// spawnerTries はスポナーを置くマスを探す回数
	spawnerTries = 200
	// spawnerAddEvery はスポナーが敵を1体足す間合いのターン数。1時間帯にあたる
	spawnerAddEvery consts.Turn = 250
	// spawnerBase と spawnerPerDanger は、襲撃1回ぶんの累計の上限を危険度から決める
	spawnerBase      = 12
	spawnerPerDanger = 3
	// spawnerMaxCap は累計の上限の上限
	spawnerMaxCap = 60
	// spawnerInitialShare は、現れる時に置く最初の敵を上限の何分の1にするか
	spawnerInitialShare = 3
)

// EnemySpawnerSystem はスポナーを出し、スポナーが敵を足す。スポナーの現れる夜明けに、的から北へ離れた開けた地面に
// スポナーと最初の敵を置き、方角を知らせる。帯の中のスポナーは、次に足す時を迎えるたびに上限まで敵を1体ずつ足す。
// どれも地上が現ステージのときだけ働かせる
type EnemySpawnerSystem struct{}

// String はシステム名を返す
func (sys *EnemySpawnerSystem) String() string {
	return "EnemySpawnerSystem"
}

// Update は終わろうとしているターンに、スポナーを出すか、敵を足すかを見る
func (sys *EnemySpawnerSystem) Update(world w.World) error {
	if !query.IsOnOverworld(world) {
		return nil
	}
	turn := query.GetGameTime(world).TotalTurns
	if query.SpawnerAppearsAt(turn) {
		if err := appearSpawner(world, turn); err != nil {
			return err
		}
	}
	var due []ecs.Entity
	q := query.ActiveFilter2[gc.EnemySpawner, gc.GridElement](world).Query()
	for q.Next() {
		sp, _ := q.Get()
		if sp.NextSpawn > turn {
			continue
		}
		// 過ぎた分をまとめて足すと上限まで一度に埋まるので、1回だけ足して次に足す時を今より後へ進める
		for sp.NextSpawn <= turn {
			sp.NextSpawn += spawnerAddEvery
		}
		due = append(due, q.Entity())
	}
	for _, spawner := range due {
		if world.Components.EnemySpawner.Get(spawner).Spawned >= spawnerCap(world, spawner) {
			continue
		}
		if err := addNestEnemies(world, spawner, 1); err != nil {
			return err
		}
	}
	return nil
}

// appearSpawner は的から北へ離れた開けた地面にスポナーと最初の敵を置き、方角を知らせる。置けるマスが無ければ何もしない
func appearSpawner(world w.World, turn consts.Turn) error {
	targets := query.RaidTargets(world)
	if len(targets) == 0 {
		return nil
	}
	center := targets[0]
	pos, ok := findSpawnerTile(world, center)
	if !ok {
		return nil
	}
	spawner, err := lifecycle.SpawnEnemySpawner(world, pos, turn)
	if err != nil {
		return err
	}
	initial := max(1, spawnerCap(world, spawner)/spawnerInitialShare)
	if err := addNestEnemies(world, spawner, initial); err != nil {
		return err
	}
	world.Components.EnemySpawner.Get(spawner).NextSpawn = turn + spawnerAddEvery
	gamelog.New(query.GetGameLog(world)).
		Markup(gamelog.Tag("system", spawnerDirectionMessage(world, center, pos))).
		Log()
	return nil
}

// findSpawnerTile は中心 center から北へ spawnerMinChunks から spawnerMaxChunks チャンクの間で、スポナーを置ける開けた
// 地面を探す。帯が小さく北にその余地が無い時は、帯の北の端の1チャンクから探す。スポナーは通れないので、周りの8マスも
// 空いている所にだけ置き、通路を塞がない
func findSpawnerTile(world w.World, center consts.Coord[consts.Tile]) (consts.Coord[consts.Tile], bool) {
	si := query.GetSpatialIndex(world)
	sb := query.GetSeamlessBand(world)
	if si == nil || sb == nil || sb.ChunkH <= 0 {
		return consts.Coord[consts.Tile]{}, false
	}
	lo := max(center.Y-spawnerMaxChunks*sb.ChunkH, 1)
	hi := center.Y - spawnerMinChunks*sb.ChunkH
	if hi < lo {
		lo, hi = 1, min(sb.ChunkH, center.Y-1)
	}
	left := max(center.X-spawnerSideChunks*sb.ChunkW, 1)
	right := min(center.X+spawnerSideChunks*sb.ChunkW, si.MapWidth-2)
	if hi < lo || right < left {
		return consts.Coord[consts.Tile]{}, false
	}
	rng := world.Resources.Config.RNG
	for range spawnerTries {
		c := consts.Coord[consts.Tile]{
			X: left + consts.Tile(rng.IntN(int(right-left)+1)),
			Y: lo + consts.Tile(rng.IntN(int(hi-lo)+1)),
		}
		if isOpenGround(world, c) {
			return c, true
		}
	}
	return consts.Coord[consts.Tile]{}, false
}

// isOpenGround は c とその周りの8マスが全て、通れて誰もいないかを返す
func isOpenGround(world w.World, c consts.Coord[consts.Tile]) bool {
	for dy := consts.Tile(-1); dy <= 1; dy++ {
		for dx := consts.Tile(-1); dx <= 1; dx++ {
			at := c.Add(consts.Coord[consts.Tile]{X: dx, Y: dy})
			if !activity.CanMoveTo(world, at, at, ecs.Entity{}) {
				return false
			}
		}
	}
	return true
}

// addNestEnemies はスポナー spawner の縄張りの中の空いたマスに、巣の敵を count 体まで湧かせる。空いたマスが足りなければ
// 湧かせられた分だけにする
func addNestEnemies(world w.World, spawner ecs.Entity, count int) error {
	center := world.Components.GridElement.Get(spawner).Coord
	table, err := raw.GetEnemyTable(world.Resources.RawMaster, nestEnemyTable)
	if err != nil {
		return err
	}
	danger := raidDanger(world, center)
	rng := world.Resources.Config.RNG
	r := int(consts.TerritorialRadius)
	for range count {
		var at consts.Coord[consts.Tile]
		found := false
		for range spawnerTries {
			c := center.Add(consts.Coord[consts.Tile]{X: consts.Tile(rng.IntN(2*r+1) - r), Y: consts.Tile(rng.IntN(2*r+1) - r)})
			if c != center && activity.CanMoveTo(world, c, c, ecs.Entity{}) {
				at, found = c, true
				break
			}
		}
		if !found {
			return nil
		}
		name, err := raw.SelectEnemyByWeight(table, rng, int(danger))
		if err != nil {
			return err
		}
		if name == "" {
			continue
		}
		if _, err := lifecycle.SpawnNestEnemy(world, spawner, at, name); err != nil {
			return err
		}
	}
	return nil
}

// spawnerCap はスポナー spawner が襲撃1回ぶんに足せる累計の上限を、スポナーの位置の危険度から返す
func spawnerCap(world w.World, spawner ecs.Entity) int {
	danger := raidDanger(world, world.Components.GridElement.Get(spawner).Coord)
	return min(spawnerBase+spawnerPerDanger*int(danger), spawnerMaxCap)
}

// spawnerDirectionMessage は中心 center から見たスポナーの位置 at の方角を知らせる文を返す。スポナーは北に置くので、北、
// 北東、北西のどれかになる
func spawnerDirectionMessage(world w.World, center, at consts.Coord[consts.Tile]) string {
	dx := int(at.X - center.X)
	dy := int(center.Y - at.Y)
	switch {
	case geometry.Abs(dx)*2 < dy:
		return query.T(world, "Something has taken root to the north. It will send them in two nights.")
	case dx > 0:
		return query.T(world, "Something has taken root to the northeast. It will send them in two nights.")
	default:
		return query.T(world, "Something has taken root to the northwest. It will send them in two nights.")
	}
}
