package systems

import (
	"fmt"

	"github.com/kijimaD/ruins/internal/activity"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/geometry"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/raw"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

const (
	// nestEnemyTable は巣の敵の種類を引く raw の敵の表。1マスに1体ずつ湧かせるので、表の pack は見ない
	nestEnemyTable = "nest"
	// nestFacility は巣の建物の絵の施設の id
	nestFacility = "nest"
	// nestSpawnerProp は巣の建物の絵の中で、スポナーにする置物の id
	nestSpawnerProp = "enemy_spawner"
	// nestSpacing は巣どうしを離すチェビシェフ距離。巣の建物の区画と縄張りが重ならない
	nestSpacing consts.Tile = 30
	// spawnerMinChunks と spawnerMaxChunks は、的から北へスポナーを置く距離のチャンク数。最小は、襲撃の群れが拠点へ
	// 着くまでに支度する手数を残す。北に置くのは、北へ発って逃げる時にスポナーを帯の外へ流すまでの距離を長くするため
	spawnerMinChunks = 5
	spawnerMaxChunks = 7
	// spawnerSideChunks は、的から東西へずらしてよいチャンク数。北へは5チャンク以上離すので、知らせる方角はいつも北になる
	spawnerSideChunks = 2
	// spawnerFallbackGap は、帯が小さく北の端の1チャンクから探す時に、的から離すタイル数。スポナーと最初の敵を目の前に置かない
	spawnerFallbackGap consts.Tile = 20
	// spawnerTries はスポナーを置くマスを探す回数
	spawnerTries = 200
	// spawnerBase と spawnerPerDanger は、襲撃1回ぶんの累計の上限を危険度から決める
	spawnerBase      = 12
	spawnerPerDanger = 3
	// spawnerMaxCap は累計の上限の上限
	spawnerMaxCap = 60
	// spawnerInitialShare は、現れる時に置く最初の敵を上限の何分の1にするか
	spawnerInitialShare = 3
	// spawnerGuardShare は、襲撃の時にスポナーの守りとして残す巣の敵を上限の何分の1にするか
	spawnerGuardShare = 4
)

// EnemySpawnerSystem はスポナーを出し、スポナーが敵を足す。スポナーの現れる夜明けに、的から北へ離れた開けた地面に
// スポナーと最初の敵を置き、北に現れたと知らせる。帯の中のスポナーは、次に足す時を迎えるたびに上限まで敵を1体ずつ足す。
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
	q := query.ActiveFilter2[gc.EnemySpawner, gc.GridElement](world).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		sp, _ := q.Get()
		if sp.NextSpawn > turn {
			continue
		}
		// 過ぎた分をまとめて足すと上限まで一度に埋まるので、1回だけ足して次に足す時を今より後へ進める
		for sp.NextSpawn <= turn {
			sp.NextSpawn += lifecycle.SpawnerAddEvery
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

// appearSpawner は的から北へ離れた開けた地面にスポナーと最初の敵を置き、北に現れたと知らせる。置けるマスが無ければ何もしない
func appearSpawner(world w.World, turn consts.Turn) error {
	targets := query.RaidTargets(world)
	if len(targets) == 0 {
		return nil
	}
	center := targets[0]
	spawner, ok, err := placeNest(world, center, turn)
	if err != nil {
		return err
	}
	if !ok {
		pos, ok := findSpawnerTile(world, center)
		if !ok {
			return nil
		}
		spawner, err = lifecycle.SpawnEnemySpawner(world, pos, turn)
		if err != nil {
			return err
		}
	}
	initial := max(1, spawnerCap(world, spawner)/spawnerInitialShare)
	if err := addNestEnemies(world, spawner, initial); err != nil {
		return err
	}
	gamelog.New(query.GetGameLog(world)).
		Markup(gamelog.Tag("system", query.T(world, "Something has taken root to the north. It will send them in two nights."))).
		Log()
	return nil
}

// placeNest は中心 center から北の区域に、巣の建物の絵を1枚置き、絵の中のスポナーの置物をスポナーにする。建物の壁や扉、
// キャラクター、ほかのスポナーの巣に重ならない区画が見つからなければ、置かずに false を返す
func placeNest(world w.World, center consts.Coord[consts.Tile], turn consts.Turn) (ecs.Entity, bool, error) {
	rng := world.Resources.Config.RNG
	seed := rng.Uint64()
	size, anchor, err := overworld.FacilityAnchor(nestFacility, seed, nestSpawnerProp)
	if err != nil {
		return ecs.Entity{}, false, err
	}
	width, height := size.X, size.Y
	filled := filledContainers(world)
	at := entitiesByTile(world)
	for range spawnerTries {
		c, ok := northTile(world, center)
		if !ok {
			return ecs.Entity{}, false, nil
		}
		// スポナーが引いたマスに来るように絵の左上を決める
		ox, oy := c.X-anchor.X, c.Y-anchor.Y
		if !isNestSite(world, at, ox, oy, width, height, filled) {
			continue
		}
		if err := overworld.PlaceFacilityAt(world, nestFacility, ox, oy, nestDanger(world, c), seed); err != nil {
			return ecs.Entity{}, false, err
		}
		spawner, ok := findPlacedSpawner(world, ox, oy, width, height)
		if !ok {
			return ecs.Entity{}, false, fmt.Errorf("nest facility has no %s prop", nestSpawnerProp)
		}
		lifecycle.AttachEnemySpawner(world, spawner, turn)
		return spawner, true, nil
	}
	return ecs.Entity{}, false, nil
}

// isNestSite は (ox, oy) を左上とする幅 width、高さ height の区画に、巣の建物を置けるかを返す。帯の中に収まり、通れない
// 地形のタイルも扉もキャラクターも、床のアイテムも、中身の入った収納 filled も無く、ほかのスポナーから nestSpacing 以上
// 離れている区画だけを選ぶ。既にある建物を壊さず、湧いた敵を消さず、プレイヤーが置いていった物を黙って消さないため。
// マスごとの実体は at から引く。安い検査を先に回し、マスを調べるのは最後にする
func isNestSite(world w.World, at map[consts.Coord[consts.Tile]][]ecs.Entity, ox, oy, width, height consts.Tile, filled map[ecs.Entity]bool) bool {
	si := query.GetSpatialIndex(world)
	if si == nil || ox < 1 || oy < 1 || ox+width > si.MapWidth-1 || oy+height > si.MapHeight-1 {
		return false
	}
	if !farFromSpawners(world, consts.Coord[consts.Tile]{X: ox + width/2, Y: oy + height/2}) {
		return false
	}
	for y := oy; y < oy+height; y++ {
		for x := ox; x < ox+width; x++ {
			c := consts.Coord[consts.Tile]{X: x, Y: y}
			if _, ok := si.CharacterAt(c); ok {
				return false
			}
			for _, e := range at[c] {
				if world.Components.Door.Has(e) || world.Components.Item.Has(e) || filled[e] {
					return false
				}
				if world.Components.Tile.Has(e) && world.Components.Passage.Has(e) && !world.Components.Passage.Get(e).Passable {
					return false
				}
			}
		}
	}
	return true
}

// entitiesByTile は現ステージの位置を持つ実体を、マスごとにまとめて返す。区画を何度も試す時に、マスごとの全件走査を
// 繰り返さないよう、1回だけ集める
func entitiesByTile(world w.World) map[consts.Coord[consts.Tile]][]ecs.Entity {
	out := map[consts.Coord[consts.Tile]][]ecs.Entity{}
	q := query.ActiveFilter1[gc.GridElement](world).Query()
	for q.Next() {
		c := q.Get().Coord
		out[c] = append(out[c], q.Entity())
	}
	return out
}

// filledContainers は中身の入った収納の実体の集合を返す
func filledContainers(world w.World) map[ecs.Entity]bool {
	out := map[ecs.Entity]bool{}
	q := ecs.NewFilter1[gc.LocationInStorage](world.ECS).Query()
	for q.Next() {
		out[q.Get().Owner] = true
	}
	return out
}

// farFromSpawners は c が帯の中のどのスポナーからも nestSpacing 以上離れているかを返す。巣が重なると、湧かせるマスを
// 取り合い、1つの大きな巣に見える
func farFromSpawners(world w.World, c consts.Coord[consts.Tile]) bool {
	q := query.ActiveFilter2[gc.EnemySpawner, gc.GridElement](world).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		_, g := q.Get()
		if geometry.ChebyshevDistance(c, g.Coord) < int(nestSpacing) {
			q.Close()
			return false
		}
	}
	return true
}

// findPlacedSpawner は区画の中で、まだスポナーになっていないスポナーの置物を返す
func findPlacedSpawner(world w.World, ox, oy, width, height consts.Tile) (ecs.Entity, bool) {
	q := query.ActiveFilter3[gc.Prop, gc.RawID, gc.GridElement](world).Without(ecs.C[gc.EnemySpawner]()).Query()
	for q.Next() {
		_, id, g := q.Get()
		if id.ID == nestSpawnerProp && g.X >= ox && g.X < ox+width && g.Y >= oy && g.Y < oy+height {
			e := q.Entity()
			q.Close()
			return e, true
		}
	}
	return ecs.Entity{}, false
}

// findSpawnerTile は中心 center から北で、スポナーを1つだけ置ける開けた地面を探す。巣の建物を置ける区画が無い時に使う。
// スポナーは通れないので、周りの8マスも空いている所にだけ置き、通路を塞がない
func findSpawnerTile(world w.World, center consts.Coord[consts.Tile]) (consts.Coord[consts.Tile], bool) {
	for range spawnerTries {
		c, ok := northTile(world, center)
		if !ok {
			return consts.Coord[consts.Tile]{}, false
		}
		if isOpenGround(world, c) && farFromSpawners(world, c) {
			return c, true
		}
	}
	return consts.Coord[consts.Tile]{}, false
}

// northTile は中心 center から北へ spawnerMinChunks から spawnerMaxChunks チャンクの間のマスを1つ引く。帯が小さく北に
// その余地が無い時は、帯の北の端の1チャンクのうち、中心から spawnerFallbackGap 以上北から引く
func northTile(world w.World, center consts.Coord[consts.Tile]) (consts.Coord[consts.Tile], bool) {
	si := query.GetSpatialIndex(world)
	sb := query.GetSeamlessBand(world)
	if si == nil || sb == nil || sb.ChunkH <= 0 {
		return consts.Coord[consts.Tile]{}, false
	}
	lo := max(center.Y-spawnerMaxChunks*sb.ChunkH, 1)
	hi := center.Y - spawnerMinChunks*sb.ChunkH
	if hi < lo {
		lo, hi = 1, min(sb.ChunkH-1, center.Y-spawnerFallbackGap)
	}
	left := max(center.X-spawnerSideChunks*sb.ChunkW, 1)
	right := min(center.X+spawnerSideChunks*sb.ChunkW, si.MapWidth-2)
	if hi < lo || right < left {
		return consts.Coord[consts.Tile]{}, false
	}
	rng := world.Resources.Config.RNG
	return consts.Coord[consts.Tile]{
		X: left + consts.Tile(rng.IntN(int(right-left)+1)),
		Y: lo + consts.Tile(rng.IntN(int(hi-lo)+1)),
	}, true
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
	danger := nestDanger(world, center)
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
	danger := nestDanger(world, world.Components.GridElement.Get(spawner).Coord)
	return min(spawnerBase+spawnerPerDanger*int(danger), spawnerMaxCap)
}

// nestDanger は位置 at の北の深さから危険度を返す
func nestDanger(world w.World, at consts.Coord[consts.Tile]) consts.Danger {
	sb := query.GetSeamlessBand(world)
	if sb == nil || sb.ChunkH <= 0 {
		return consts.MinDanger
	}
	return query.DangerLevelForDepth(consts.NorthDepth(sb.SpawnChunkY(), sb.AbsChunkRow(at.Y)))
}
