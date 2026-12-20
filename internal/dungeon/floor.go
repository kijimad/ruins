package dungeon

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/mapspawner"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/kijimaD/ruins/internal/world/stage"
	"github.com/mlange-42/ark/ecs"
)

// Floor は Start で作る遺跡の階
type Floor struct {
	// Name は遺跡の定義名
	Name string
	// Depth は階の深さ
	Depth int
	// Planner は階を作るプランナー。Random かゼロ値なら遺跡の定義のプールから選ぶ
	Planner mapplanner.PlannerType
}

// Start は階 f を、ほかのステージを退避せずに生成して現ステージにし、プレイヤーを置く。
// 共存を作らないので、地上と遺跡の往復や階の上り下りには Enter・Descend・Ascend を使う
func Start(world w.World, f Floor) error {
	def, err := GetDungeonDefinition(world.Resources.RawMaster, f.Name)
	if err != nil {
		return err
	}
	v := newVisit(f.Planner, query.DangerLevelAt(world))
	*query.GetDungeonVisit(world) = v
	key := gc.NewDungeonStage(f.Name, f.Depth)
	playerPos, _, err := spawnFloor(world, def, key, v)
	if err != nil {
		return err
	}
	if err := lifecycle.MovePlayerToPosition(world, playerPos); err != nil {
		return err
	}
	stage.ResetExploredTiles(world)
	query.GetDungeon(world).CurrentStage = key
	return nil
}

// errUnknownPlanner は訪れが raw に無いプランナー id を指すときに返す
var errUnknownPlanner = errors.New("unknown planner id")

// spawnFloor は階 key を、訪れ v の危険度とプランナーで生成して world に配置し、生成物に StageBound を付ける。
// プレイヤー開始位置と、開始位置に置いた上り階段エンティティを返す。上り階段には呼び出し側が
// 戻り先を結線する。プレイヤー配置・探索リセット・現ステージ更新は呼び出し側が行う
func spawnFloor(world w.World, def *DungeonDefinition, key gc.StageKey, v gc.DungeonVisit) (plane.Coord[consts.Tile], ecs.Entity, error) {
	var zero plane.Coord[consts.Tile]
	var noEntity ecs.Entity

	stageSeed := world.Resources.Config.RNG.Uint64()
	stageRNG := rand.New(rand.NewPCG(stageSeed, 0))

	// ビルダータイプを決定する。訪れがプランナーを持たなければ、定義のプランナープールから選ぶ
	var builderType mapplanner.PlannerType
	if v.Planner == "" {
		var err error
		builderType, err = def.SelectPlanner(stageRNG)
		if err != nil {
			return zero, noEntity, err
		}
	} else {
		p, ok := mapplanner.PlannerTypeByID(world.Resources.RawMaster, v.Planner)
		if !ok {
			return zero, noEntity, fmt.Errorf("%w: %s", errUnknownPlanner, v.Planner)
		}
		builderType = p
	}

	// テーブル名と危険度をプランナーに渡す。エントリの解決はプランナーが行う
	builderType.EnemyTableID = def.EnemyTableName()
	builderType.ItemTableID = def.ItemTableName()
	builderType.EnemyCount = def.EnemyCount()
	builderType.ItemCount = def.ItemCount()
	builderType.Ground = def.Ground()
	builderType.NextPortal = def.NextPortal()
	// 危険度は遺跡へ入る経路が訪れに決める。訪れを決めずに階を作ったときだけ日数から補い、訪れは書き換えない
	builderType.Danger = v.Danger
	if builderType.Danger == 0 {
		builderType.Danger = query.DangerLevelAt(world)
	}

	plan, err := mapplanner.Plan(world, consts.MapTileWidth, consts.MapTileHeight, stageSeed, builderType)
	if err != nil {
		return zero, noEntity, err
	}
	level, err := mapspawner.Spawn(world, plan)
	if err != nil {
		return zero, noEntity, err
	}
	// フィールド寸法と基本気温をこの階のStageFieldへ記録する。生成物と同じ明示 key に束縛するため、
	// SwapTo が CurrentStage を最後に更新する順序に依存しない
	field := query.EnsureStageField(world, key)
	field.Level = level
	field.BaseTemp = def.BaseTemperature()

	start, err := plan.GetPlayerStartPosition()
	if err != nil {
		return zero, noEntity, err
	}

	// 上り階段を開始位置に置く。降りてきた場所が、上りで戻ってくる場所になる。
	// 最上階(floor 1)では上り階段がダンジョン脱出口を兼ねる。町(depth 0)には置かない
	var upStair ecs.Entity
	if key.Depth > 0 {
		e, err := lifecycle.SpawnProp(world, def.PrevPortal(), start.X, start.Y)
		if err != nil {
			return zero, noEntity, err
		}
		upStair = e
	}

	// デバッグの街ステージの炉は長く燃える量を入れて点けておく。適温を確保して睡眠を入ってすぐ試せる。
	// 生成時はオフの決まりがあるので raw に書けず、ここで点ける
	if def.Name() == DebugTownID {
		lightDebugStageHearths(world)
	}

	// 生成物(上り階段を含む)をこのステージへ束縛して識別できるようにする
	stage.Bind(world, key)

	return start, upStair, nil
}

// debugStageFireMinutes はデバッグ街の石組が燃え続ける分数。睡眠テスト中に消えない長さにする
const debugStageFireMinutes = 7 * 24 * 60

// lightDebugStageHearths はテンプレートが置いた、燃料をくべて暖める置物に長く燃える量を入れて点ける
func lightDebugStageHearths(world w.World) {
	q := query.ActiveFilter3[gc.HeatSource, gc.EnergyStore, gc.Switch](world).Query()
	for q.Next() {
		_, store, sw := q.Get()
		if !raw.BurnsFuel(world.Resources.RawMaster, store.Kind) {
			continue
		}
		store.Amount = debugStageFireMinutes
		sw.On = true
	}
}

// newVisit は planner と危険度 danger の訪れを返す。planner が Random かゼロ値なら、階ごとに
// 遺跡の定義のプールから選ぶ
func newVisit(planner mapplanner.PlannerType, danger consts.Danger) gc.DungeonVisit {
	v := gc.DungeonVisit{Danger: danger}
	if planner.PlannerFunc != nil && planner.Name != mapplanner.PlannerTypeRandom.Name {
		v.Planner = rawschema.LayoutId(planner.Name)
	}
	return v
}

// Descend は1つ下の階へ SwapTo で移動する。現階を退避し、未訪問なら生成、訪問済みなら再稼働する。
// 新しい画面を積むのでなく、同じ画面のまま現階と入れ替えるのが共存方式の要点
func Descend(world w.World) error {
	// 今いる遺跡の定義名と深さは現ステージのキーが持つ
	fromStage := query.GetDungeon(world).CurrentStage
	defName := fromStage.Name
	// 現階の下り階段の位置。生成する階の上り階段の戻り先として結線する
	fromDownStairPos, hasDownStair := findPortalPosition(world, gc.InteractionPortalNext)

	nextDepth := fromStage.Depth + 1
	target := gc.NewDungeonStage(defName, nextDepth)

	// 生成は swapTo の callback で行う。未訪問のときだけ呼ばれる。
	// def 参照も生成時だけに閉じ、訪問済みの再稼働では不要にする
	var playerPos plane.Coord[consts.Tile]
	var generated bool
	if err := stage.SwapTo(world, target, func(world w.World, key gc.StageKey) error {
		def, err := GetDungeonDefinition(world.Resources.RawMaster, defName)
		if err != nil {
			return err
		}
		start, upStair, err := spawnFloor(world, def, key, *query.GetDungeonVisit(world))
		if err != nil {
			return err
		}
		// 生成した階の上り階段に、降りてきた元階の下り階段への戻り先を焼く。
		// これで Ascend は探索なしに戻り先ステージと座標を引ける
		if hasDownStair {
			if cerr := setPortalConnection(world, upStair, fromStage, fromDownStairPos); cerr != nil {
				return cerr
			}
		}
		playerPos = start
		generated = true
		return nil
	}); err != nil {
		return err
	}

	// 生成フロアは開始位置(＝上り階段の位置)へ。訪問済みフロアの再訪は
	// そのフロアの上り階段、すなわち降りてくる側の位置へ戻す
	if generated {
		return lifecycle.MovePlayerToPosition(world, playerPos)
	}
	pos, ok := findPortalPosition(world, gc.InteractionPortalPrev)
	if !ok {
		// 訪問済みの階には必ず上り階段があるはず。無ければステージ切替済みで
		// プレイヤーが元座標に取り残されるので、silent にせず error にする
		return fmt.Errorf("no up stairs found on revisited floor: depth %d", nextDepth)
	}
	return lifecycle.MovePlayerToPosition(world, pos)
}

// findPortal は現ステージの指定種別ポータルのエンティティと位置を返す。
// 退避中ステージのポータルは ActiveFilter で除外される。先着1件を採用するが、途中 return せず
// 反復は最後まで続ける。Ark のワールドロックを外すため。実ゲームでは各ステージにポータルは
// 1つなので先着で一意に定まる
func findPortal(world w.World, kind gc.InteractionKind) (ecs.Entity, plane.Coord[consts.Tile], bool) {
	var found ecs.Entity
	var pos plane.Coord[consts.Tile]
	ok := false
	q := query.ActiveFilter2[gc.Interactable, gc.GridElement](world).Query()
	for q.Next() {
		e := q.Entity()
		if !ok && slices.Contains(world.Components.Interactable.Get(e).Interactions, kind) {
			found = e
			pos = world.Components.GridElement.Get(e).Coord
			ok = true
		}
	}
	return found, pos, ok
}

// findPortalPosition は findPortal のうち位置だけを返す薄いラッパー。
func findPortalPosition(world w.World, kind gc.InteractionKind) (plane.Coord[consts.Tile], bool) {
	_, pos, ok := findPortal(world, kind)
	return pos, ok
}

// setPortalConnection はポータルに行き先ステージと着地座標を結線する。
// 生成時に両端を結線し、以降の往復は探索でなくこの結線から行き先を引く。
func setPortalConnection(world w.World, portal ecs.Entity, target gc.StageKey, coord plane.Coord[consts.Tile]) error {
	return gc.Upsert(world.ECS, world.Components.PortalConnection, portal, &gc.PortalConnection{Stage: target, Coord: coord})
}

// Ascend は現階の上り階段の結線した戻り先へ SwapTo で移動する。上り先は訪問済み前提で再稼働する。
// 戻り先ステージと着地座標は生成時に上り階段へ結線済みなので、探索でなく結線から引く。
// 上り階段の結線があれば移動して true を返す。結線が無い、たとえば最上階の脱出口なら false を
// 返し、街やオーバーワールドへの脱出は呼び出し側が扱う。上り先が浅い階でも遺跡→地上でも同一機構。
func Ascend(world w.World) (bool, error) {
	// 現階の上り階段。生成時に戻り先が結線されている
	upStair, _, ok := findPortal(world, gc.InteractionPortalPrev)
	if !ok {
		return false, nil
	}
	if !world.Components.PortalConnection.Has(upStair) {
		// 結線なし。最上階の脱出口。呼び出し側が脱出を扱う
		return false, nil
	}
	// 行き先を値でコピーする。swapTo が Suspended を付けてアーキタイプが変わると
	// コンポーネントポインタは無効化されるため、構造変更の前に取り出す
	conn := *world.Components.PortalConnection.Get(upStair)
	target := conn.Stage

	// 上り先は訪問済み前提。未訪問なら生成でなくエラーにする
	if err := stage.SwapTo(world, target, func(_ w.World, _ gc.StageKey) error {
		return fmt.Errorf("destination floor above does not exist: %+v", target)
	}); err != nil {
		return false, err
	}

	if err := lifecycle.MovePlayerToPosition(world, conn.Coord); err != nil {
		return false, err
	}
	return true, nil
}

// Enter はオーバーワールドから遺跡へ入る。現在地、すなわち入口座標を上り階段へ結線して戻れるようにする。
// Descend の遺跡版で、行き先が1つ深い階でなく遺跡1階になる。プランナーは遺跡定義のプールから選ぶ
func Enter(world w.World, defName string) error {
	return enterWith(world, defName, mapplanner.PlannerTypeRandom)
}

// enterWith はプランナーを固定して遺跡へ入る。planner が Random か未設定なら遺跡定義のプールから選ぶ。
// 共存機構の往復は Enter と同じ。同じ遺跡の深い階から入り直すときは、危険度は保ち、プランナーは planner に従う
func enterWith(world w.World, defName string, planner mapplanner.PlannerType) error {
	fromStage := query.GetDungeon(world).CurrentStage
	target := gc.NewDungeonStage(defName, 1)
	// 既にその遺跡1階にいるなら自己スワップになるので何もしない。デバッグ進入で
	// 今いる遺跡を選んだ場合など。SwapTo は自己スワップを前提としない
	if fromStage == target {
		return nil
	}

	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	// 入口のオーバーワールド座標。swapTo 前に値でコピーする
	fromPos := world.Components.GridElement.Get(player).Coord

	// 危険度は遺跡の外から入るたびに、入口の北進度と日数の高い方で引き直し、遺跡の全階で使う。swapTo 前の入口座標
	// fromPos から引く。同じ遺跡の深い階から入り直すときは、入口の座標が無いので引き直さない
	danger := query.GetDungeonVisit(world).Danger
	if fromStage.Name != defName {
		danger = query.DangerLevelAt(world)
		if sb := query.GetSeamlessBand(world); sb != nil {
			danger = max(danger, query.DangerLevelForDepth(consts.NorthDepth(sb.SpawnChunkY(), sb.AbsChunkRow(fromPos.Y))))
		}
	}
	v := newVisit(planner, danger)
	*query.GetDungeonVisit(world) = v

	var landing plane.Coord[consts.Tile]
	var generated bool
	if err := stage.SwapTo(world, target, func(world w.World, key gc.StageKey) error {
		def, derr := GetDungeonDefinition(world.Resources.RawMaster, defName)
		if derr != nil {
			return derr
		}
		start, upStair, serr := spawnFloor(world, def, key, v)
		if serr != nil {
			return serr
		}
		// 遺跡の上り階段(=出口)に、入ってきたオーバーワールドの入口座標を結線する。
		// これで exit は入った入口へ正確に戻れる。入口が複数でも曖昧にならない
		if cerr := setPortalConnection(world, upStair, fromStage, fromPos); cerr != nil {
			return cerr
		}
		landing = start
		generated = true
		return nil
	}); err != nil {
		return err
	}

	if generated {
		return lifecycle.MovePlayerToPosition(world, landing)
	}
	// 再訪。遺跡の上り階段(入口)へ戻す。訪問済みなら必ず存在するはず。
	// 無ければプレイヤーが元座標に取り残されるので silent にせず error にする
	pos, ok := findPortalPosition(world, gc.InteractionPortalPrev)
	if !ok {
		return fmt.Errorf("no up stairs found in revisited ruins: %s", defName)
	}
	return lifecycle.MovePlayerToPosition(world, pos)
}

// demolish は遺跡 defName の全ての階を消し、遺跡の入口の戻り先を返す。入口の戻り先は1階の上り階段の結線で、
// 無ければ偽を返す。ほかのステージに残る、この遺跡を指す結線は、入口の戻り先へ付け替え、無ければ外す
func demolish(world w.World, defName string) (gc.PortalConnection, bool) {
	// 1階は退避中のことがあるので、稼働中だけを見る findPortal でなく束縛から探す。結線を持つのは上り階段だけ
	var back gc.PortalConnection
	found := false
	for _, e := range stage.BoundEntities(world, gc.NewDungeonStage(defName, 1)) {
		if world.Components.PortalConnection.Has(e) {
			back = *world.Components.PortalConnection.Get(e)
			found = true
			break
		}
	}

	lifecycle.Destroy(world, stage.BoundEntitiesNamed(world, defName))

	var linked []ecs.Entity
	q := ecs.NewFilter1[gc.PortalConnection](world.ECS).Query()
	for q.Next() {
		if world.Components.PortalConnection.Get(q.Entity()).Stage.Name == defName {
			linked = append(linked, q.Entity())
		}
	}
	for _, e := range linked {
		if found {
			*world.Components.PortalConnection.Get(e) = back
		} else {
			world.Components.PortalConnection.Remove(e)
		}
	}
	return back, found
}

// Rebuild は遺跡 defName の階を全て消し、1階を planner で作り直して入る。
//
// 共存方式では StageKey が永続し、再訪時 SwapTo は再生成せず既存ステージを resume する。プランナーを変えて
// 見た目を試す用途では、それだと最初に作った階が resume され続けて変わらないので、全ての階を消す。
// 遺跡の中から作り直すと、出口は元の入口の戻り先を引き継ぎ、危険度を保つ。外から作り直すと、ふつうの進入と同じく、
// 出口は今いる場所を指し、危険度を引き直す
func Rebuild(world w.World, defName string, planner mapplanner.PlannerType) error {
	from := query.GetDungeon(world).CurrentStage
	if from.Name != defName {
		demolish(world, defName)
		return enterWith(world, defName, planner)
	}

	def, err := GetDungeonDefinition(world.Resources.RawMaster, defName)
	if err != nil {
		return err
	}
	// 今いる階に置いた物を束縛し、階と一緒に消して新しい1階へ持ち込まない
	stage.Bind(world, from)
	back, hasBack := demolish(world, defName)

	// 生成は今いる階が1階のキーで、その StageField が消えた状態で走らせる
	target := gc.NewDungeonStage(defName, 1)
	query.GetDungeon(world).CurrentStage = target
	v := newVisit(planner, query.GetDungeonVisit(world).Danger)
	landing, upStair, err := spawnFloor(world, def, target, v)
	if err != nil {
		return err
	}
	if hasBack {
		if cerr := setPortalConnection(world, upStair, back.Stage, back.Coord); cerr != nil {
			return cerr
		}
	}
	*query.GetDungeonVisit(world) = v
	query.InvalidateSpatialIndex(world)
	return lifecycle.MovePlayerToPosition(world, landing)
}
