package systems

import (
	"errors"
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/gamelog"
	"github.com/kijimaD/ruins/internal/overworld"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

const (
	// nestSpacing は巣どうしを離すチェビシェフ距離
	nestSpacing consts.Tile = 30
	// spawnerMinChunks と spawnerMaxChunks は、的から北へスポナーを置く距離のチャンク数
	spawnerMinChunks = 5
	spawnerMaxChunks = 7
	// spawnerSideChunks は、的から東西へずらしてよいチャンク数
	spawnerSideChunks = 2
	// spawnerFallbackGap は、帯が小さく北に余地が無い時に的から離すタイル数
	spawnerFallbackGap consts.Tile = 20
	// spawnerTries はスポナーを置くマスを探す回数
	spawnerTries = 200
	// spawnerBase と spawnerPerDanger は、巣にいられる敵の数の上限を危険度から決める
	spawnerBase      = 12
	spawnerPerDanger = 3
	// spawnerMaxCap は巣にいられる敵の数の上限の最大
	spawnerMaxCap = 60
	// spawnerInitialShare は、現れる時に置く最初の敵を上限の何分の1にするか
	spawnerInitialShare = 3
	// spawnerGuardShare は、襲撃の時にスポナーの守りとして残す巣の敵を上限の何分の1にするか
	spawnerGuardShare = 4
)

// errNestWithoutSpawner は施設の絵にスポナーが無いことを表す
var errNestWithoutSpawner = errors.New("facility has no enemy spawner")

// errSpawnerPropNotSpawner は災厄のスポナーの置物の行が enemySpawner の欄を持たないことを表す
var errSpawnerPropNotSpawner = errors.New("spawner prop has no enemy spawner")

// EnemySpawnerSystem はスポナーを出し、スポナーが敵を足す。地上が現ステージのときだけ働く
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
		if err := appearSpawner(world); err != nil {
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
		// まとめて足すと上限まで一度に埋まるので、過ぎた分は1回だけ足す
		for sp.NextSpawn <= turn {
			sp.NextSpawn += lifecycle.SpawnerAddEvery
		}
		due = append(due, q.Entity())
	}
	for _, spawner := range due {
		if nestCount(world, spawner) >= spawnerCap(world, spawner) {
			continue
		}
		if err := addNestEnemies(world, spawner, 1); err != nil {
			return err
		}
	}
	return nil
}

// appearSpawner は的から北に、calamity の行が指すスポナーと最初の敵を置いて知らせる。巣の建物を置けなければ開けた地面にスポナーだけを置く。
// calamity の行が無ければ置かない
func appearSpawner(world w.World) error {
	targets := query.RaidTargets(world)
	if len(targets) == 0 {
		return nil
	}
	center := targets[0]
	calamity := world.Resources.RawMaster.Calamity
	if calamity == nil {
		return nil
	}
	prop, err := raw.GetProp(world.Resources.RawMaster, calamity.Spawner)
	if err != nil {
		return err
	}
	if prop.EnemySpawner == nil {
		return fmt.Errorf("%w: %s", errSpawnerPropNotSpawner, calamity.Spawner)
	}
	spawner, ok, err := placeNest(world, center, prop.EnemySpawner.Facility)
	if err != nil {
		return err
	}
	if !ok {
		pos, ok := findSpawnerTile(world, center)
		if !ok {
			return nil
		}
		spawner, err = lifecycle.SpawnProp(world, calamity.Spawner, pos.X, pos.Y)
		if err != nil {
			return err
		}
	}
	initial := max(1, spawnerCap(world, spawner)/spawnerInitialShare)
	if err := addNestEnemies(world, spawner, initial); err != nil {
		return err
	}
	gamelog.New(query.GetGameLog(world)).
		Markup(gamelog.Tag("system", query.T(world, "Something has taken root to the north. A swarm may come from it."))).
		Log()
	return nil
}

// placeNest は的から北の荒れ地のチャンクに、巣の建物の絵をチャンクの中央にそろえて置き、絵の中のスポナーを返す。
// 置けるチャンクが無ければ false を返す
func placeNest(world w.World, center plane.Coord[consts.Tile], facility rawschema.FacilityId) (ecs.Entity, bool, error) {
	sb := query.GetSeamlessBand(world)
	if sb == nil || sb.ChunkH <= 0 {
		return ecs.Entity{}, false, nil
	}
	rng := world.Resources.Config.RNG
	seed := rng.Uint64()
	size, err := overworld.FacilitySize(facility, seed)
	if err != nil {
		return ecs.Entity{}, false, err
	}
	width, height := size.X, size.Y
	filled := filledContainers(world)
	at := entitiesByTile(world)
	chunks := nestChunks(world, center)
	rng.Shuffle(len(chunks), func(i, j int) { chunks[i], chunks[j] = chunks[j], chunks[i] })
	for _, ch := range chunks {
		ox := ch.X.Tiles(sb.ChunkW) + (sb.ChunkW-width)/2
		oy := ch.Y.Tiles(sb.ChunkH) + (sb.ChunkH-height)/2
		if !isNestSite(world, at, ox, oy, width, height, filled) {
			continue
		}
		mid := plane.Coord[consts.Tile]{X: ox + width/2, Y: oy + height/2}
		if err := overworld.PlaceFacilityAt(world, facility, ox, oy, nestDanger(world, mid), seed, sb.GenParams.Facility); err != nil {
			return ecs.Entity{}, false, err
		}
		spawner, ok := findPlacedSpawner(world, ox, oy, width, height)
		if !ok {
			return ecs.Entity{}, false, fmt.Errorf("%w: %s", errNestWithoutSpawner, facility)
		}
		return spawner, true, nil
	}
	return ecs.Entity{}, false, nil
}

// nestChunks は中心 center から北へ spawnerMinChunks から spawnerMaxChunks チャンクの間の、荒れ地のチャンクを帯ローカルの
// チャンク座標で返す。北に余地が無ければ返さず、開けた地面に置く道筋に任せる
func nestChunks(world w.World, center plane.Coord[consts.Tile]) []plane.Coord[consts.Chunk] {
	sb := query.GetSeamlessBand(world)
	row := consts.Chunk(int(center.Y) / int(sb.ChunkH))
	col := consts.Chunk(int(center.X) / int(sb.ChunkW))
	lo, hi := max(row-spawnerMaxChunks, 0), row-spawnerMinChunks
	if hi < lo {
		return nil
	}
	var out []plane.Coord[consts.Chunk]
	for r := lo; r <= hi; r++ {
		for c := max(col-spawnerSideChunks, 0); c <= min(col+spawnerSideChunks, sb.Cols-1); c++ {
			if overworld.IsWastelandChunk(world, c, r) {
				out = append(out, plane.Coord[consts.Chunk]{X: c, Y: r})
			}
		}
	}
	return out
}

// isNestSite は区画に巣の建物を置けるかを返す。通れない地形、扉、キャラクター、床のアイテム、中身の入った収納のある区画と、
// ほかのスポナーに近い区画には置かない
func isNestSite(world w.World, at map[plane.Coord[consts.Tile]][]ecs.Entity, ox, oy, width, height consts.Tile, filled map[ecs.Entity]bool) bool {
	si := query.GetSpatialIndex(world)
	if si == nil || ox < 1 || oy < 1 || ox+width > si.MapWidth-1 || oy+height > si.MapHeight-1 {
		return false
	}
	if !farFromSpawners(world, plane.Coord[consts.Tile]{X: ox + width/2, Y: oy + height/2}) {
		return false
	}
	// キューブの車体はキャラクターでも置物でもないので、マスの物とは別に重なりを見る
	if query.CubeBodyOverlapsRect(world, ox, oy, width, height) {
		return false
	}
	for y := oy; y < oy+height; y++ {
		for x := ox; x < ox+width; x++ {
			c := plane.Coord[consts.Tile]{X: x, Y: y}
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

// entitiesByTile は位置を持つ実体をマスごとにまとめて返す
func entitiesByTile(world w.World) map[plane.Coord[consts.Tile]][]ecs.Entity {
	out := map[plane.Coord[consts.Tile]][]ecs.Entity{}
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

// farFromSpawners は c がどのスポナーからも nestSpacing 以上離れているかを返す
func farFromSpawners(world w.World, c plane.Coord[consts.Tile]) bool {
	q := query.ActiveFilter2[gc.EnemySpawner, gc.GridElement](world).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		_, g := q.Get()
		if plane.Chebyshev(c, g.Coord) < int(nestSpacing) {
			q.Close()
			return false
		}
	}
	return true
}

// findPlacedSpawner は区画の中のスポナーを返す
func findPlacedSpawner(world w.World, ox, oy, width, height consts.Tile) (ecs.Entity, bool) {
	q := query.ActiveFilter2[gc.EnemySpawner, gc.GridElement](world).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		_, g := q.Get()
		if g.X >= ox && g.X < ox+width && g.Y >= oy && g.Y < oy+height {
			e := q.Entity()
			q.Close()
			return e, true
		}
	}
	return ecs.Entity{}, false
}

// findSpawnerTile は的から北で、周りの8マスも空いた開けた地面を探す
func findSpawnerTile(world w.World, center plane.Coord[consts.Tile]) (plane.Coord[consts.Tile], bool) {
	for range spawnerTries {
		c, ok := northTile(world, center)
		if !ok {
			return plane.Coord[consts.Tile]{}, false
		}
		if isOpenGround(world, c) && farFromSpawners(world, c) {
			return c, true
		}
	}
	return plane.Coord[consts.Tile]{}, false
}

// northTile は中心 center から北へ spawnerMinChunks から spawnerMaxChunks チャンクの間のマスを1つ引く。北に余地が無ければ
// 帯の北の端の1チャンクから引く
func northTile(world w.World, center plane.Coord[consts.Tile]) (plane.Coord[consts.Tile], bool) {
	si := query.GetSpatialIndex(world)
	sb := query.GetSeamlessBand(world)
	if si == nil || sb == nil || sb.ChunkH <= 0 {
		return plane.Coord[consts.Tile]{}, false
	}
	lo := max(center.Y-spawnerMaxChunks*sb.ChunkH, 1)
	hi := center.Y - spawnerMinChunks*sb.ChunkH
	if hi < lo {
		lo, hi = 1, min(sb.ChunkH-1, center.Y-spawnerFallbackGap)
	}
	left := max(center.X-spawnerSideChunks*sb.ChunkW, 1)
	right := min(center.X+spawnerSideChunks*sb.ChunkW, si.MapWidth-2)
	if hi < lo || right < left {
		return plane.Coord[consts.Tile]{}, false
	}
	rng := world.Resources.Config.RNG
	return plane.Coord[consts.Tile]{
		X: left + consts.Tile(rng.IntN(int(right-left)+1)),
		Y: lo + consts.Tile(rng.IntN(int(hi-lo)+1)),
	}, true
}

// isOpenGround は c とその周りの8マスが全て、通れて誰もいないかを返す
func isOpenGround(world w.World, c plane.Coord[consts.Tile]) bool {
	for dy := consts.Tile(-1); dy <= 1; dy++ {
		for dx := consts.Tile(-1); dx <= 1; dx++ {
			at := c.Add(plane.Coord[consts.Tile]{X: dx, Y: dy})
			if !query.CanMoveTo(world, at, at, ecs.Entity{}) {
				return false
			}
		}
	}
	return true
}

// addNestEnemies はスポナーの縄張りの空いたマスに、巣の敵を count 体まで湧かせる
func addNestEnemies(world w.World, spawner ecs.Entity, count int) error {
	center := world.Components.GridElement.Get(spawner).Coord
	table, err := raw.GetEnemyTable(world.Resources.RawMaster, world.Components.EnemySpawner.Get(spawner).EnemyTable)
	if err != nil {
		return err
	}
	danger := nestDanger(world, center)
	rng := world.Resources.Config.RNG
	r := int(consts.TerritorialRadius)
	for range count {
		var at plane.Coord[consts.Tile]
		found := false
		for range spawnerTries {
			c := center.Add(plane.Coord[consts.Tile]{X: consts.Tile(rng.IntN(2*r+1) - r), Y: consts.Tile(rng.IntN(2*r+1) - r)})
			if c != center && query.CanMoveTo(world, c, c, ecs.Entity{}) {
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

// nestCount はスポナー spawner の巣にいる敵の数を返す。縄張りの中心がスポナーのマスで、生きていて、まだ襲撃に出ていない敵を
// 数える。倒された敵の分は、次に足す時に足し直す
func nestCount(world w.World, spawner ecs.Entity) int {
	center := world.Components.GridElement.Get(spawner).Coord
	n := 0
	q := query.ActiveFilter2[gc.SoloAI, gc.GridElement](world).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		solo, _ := q.Get()
		if solo.Movement != rawschema.Converge && solo.Origin == center && query.IsEnemy(world, q.Entity()) {
			n++
		}
	}
	return n
}

// spawnerCap はスポナーの巣にいられる敵の数の上限を、スポナーの位置の危険度から返す
func spawnerCap(world w.World, spawner ecs.Entity) int {
	danger := nestDanger(world, world.Components.GridElement.Get(spawner).Coord)
	return min(spawnerBase+spawnerPerDanger*int(danger), spawnerMaxCap)
}

// nestDanger は位置 at の北の深さから危険度を返す
func nestDanger(world w.World, at plane.Coord[consts.Tile]) consts.Danger {
	sb := query.GetSeamlessBand(world)
	if sb == nil || sb.ChunkH <= 0 {
		return consts.MinDanger
	}
	return query.DangerLevelForDepth(consts.NorthDepth(sb.SpawnChunkY(), sb.AbsChunkRow(at.Y)))
}
