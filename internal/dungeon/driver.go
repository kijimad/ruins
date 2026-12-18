package dungeon

import (
	"fmt"
	"math/rand/v2"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	mapplanner "github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/mapspawner"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/kijimaD/ruins/internal/world/stage"
	"github.com/mlange-42/ark/ecs"
)

// Driver は遺跡の階を生成し、入る・降りる・上がるときにステージを入れ替える。
// 地上の帯の進め方を overworld.Driver が持つのと同じく、遺跡の階の進め方をここに閉じ込める。
// 階のキーは遺跡名と深さで決まるので、複数の遺跡が同じ world に共存できる
type Driver struct {
	depth int
	// danger はこの遺跡の危険度。入るときに確定し全階で共有する。ゼロ値は未確定を表す
	danger consts.Danger
	// planner は階を作るプランナー。Random かゼロ値なら遺跡の定義のプールから選ぶ
	planner mapplanner.PlannerType
}

// NewDriver は深さ depth にいて、planner で階を作る Driver を返す
func NewDriver(depth int, planner mapplanner.PlannerType) *Driver {
	return &Driver{depth: depth, planner: planner}
}

// Depth は今いる階の深さを返す。地上は0
func (d *Driver) Depth() int {
	return d.depth
}

// Start は今の深さの階を、ほかのステージを退避せずに生成して現ステージにし、プレイヤーを置く。
// 初回の進入や golden の単発の描画で使う。共存を作らないので、地上と遺跡の往復や階の上り下りには
// Enter・Descend・Ascend を使う
func (d *Driver) Start(world w.World, defName string) error {
	def, err := GetDungeonDefinition(world.Resources.RawMaster, defName)
	if err != nil {
		return err
	}
	key := gc.NewDungeonStage(defName, d.depth)
	playerPos, _, err := d.spawnFloor(world, d.depth, def, key)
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

// spawnFloor は depth のフロアを生成して world に配置し、生成物に StageBound を付ける。
// プレイヤー開始位置と、開始位置に置いた上り階段エンティティを返す。上り階段には呼び出し側が
// 戻り先を結線する。プレイヤー配置・探索リセット・現ステージ更新は呼び出し側が行う
func (d *Driver) spawnFloor(world w.World, depth int, def *DungeonDefinition, key gc.StageKey) (plane.Coord[consts.Tile], ecs.Entity, error) {
	var zero plane.Coord[consts.Tile]
	var noEntity ecs.Entity

	stageSeed := world.Resources.Config.RNG.Uint64()
	stageRNG := rand.New(rand.NewPCG(stageSeed, 0))

	// ビルダータイプを決定する
	var builderType mapplanner.PlannerType
	switch {
	case d.planner.PlannerFunc == nil || d.planner.Name == mapplanner.PlannerTypeRandom.Name:
		// プランナーが未設定か Random なら、定義のプランナープールから選ぶ。ゼロ値をそのまま使うと
		// PlannerFunc が nil で生成が panic する
		var err error
		builderType, err = def.SelectPlanner(stageRNG)
		if err != nil {
			return zero, noEntity, err
		}
	default:
		builderType = d.planner
	}

	// テーブル名と危険度をプランナーに渡す。エントリの解決はプランナーが行う。
	// 危険度は最初のフロア生成時に確定して全階で共有する。階に依らず同じ。
	builderType.EnemyTableName = def.EnemyTableName()
	builderType.ItemTableName = def.ItemTableName()
	builderType.EnemyCount = def.EnemyCount()
	builderType.ItemCount = def.ItemCount()
	builderType.Ground = def.Ground()
	// 危険度は enterWith が入口深度込みで確定し全階で共有する。未設定の経路だけ日数版で補う
	if d.danger == 0 {
		d.danger = query.DangerLevelAt(world)
	}
	builderType.Danger = d.danger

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
	if depth > 0 {
		e, err := lifecycle.SpawnProp(world, "warp_prev", start.X, start.Y)
		if err != nil {
			return zero, noEntity, err
		}
		upStair = e
	}

	// デバッグの街ステージの石組は長く燃える量を入れて点けておく。適温を確保して睡眠を入ってすぐ試せる。
	// 生成時はオフの決まりがあるので raw に書けず、ここで点ける
	if def.Name() == DebugTownID {
		lightDebugStageHearth(world)
	}

	// 生成物(上り階段を含む)をこのステージへ束縛して識別できるようにする
	stage.Bind(world, key)

	return start, upStair, nil
}

// debugStageFireMinutes はデバッグ街の石組が燃え続ける分数。睡眠テスト中に消えない長さにする
const debugStageFireMinutes = 7 * 24 * 60

// lightDebugStageHearth はテンプレートが置いた石組に長く燃える量を入れて点ける。石組が無ければ何もしない
func lightDebugStageHearth(world w.World) {
	q := query.ActiveFilter3[gc.RawID, gc.EnergyStore, gc.Switch](world).Query()
	for q.Next() {
		e := q.Entity()
		if world.Components.RawID.Get(e).ID == "hearth" {
			world.Components.EnergyStore.Get(e).Amount = debugStageFireMinutes
			world.Components.Switch.Get(e).On = true
			q.Close()
			return
		}
	}
}

// Descend は1つ下の階へ SwapTo で移動する。現階を退避し、未訪問なら生成、訪問済みなら再稼働する。
// 新しい画面を積むのでなく、同じ画面のまま現階と入れ替えるのが共存方式の要点
func (d *Driver) Descend(world w.World) error {
	// 今いる遺跡の定義名は現ステージのキーから導出する
	defName := query.GetDungeon(world).CurrentStage.Name
	fromStage := gc.NewDungeonStage(defName, d.depth)
	// 現階の下り階段の位置。生成する階の上り階段の戻り先として結線する
	fromDownStairPos, hasDownStair := findPortalPosition(world, gc.InteractionPortalNext)

	nextDepth := d.depth + 1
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
		start, upStair, err := d.spawnFloor(world, nextDepth, def, key)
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

	d.depth = nextDepth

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
func (d *Driver) Ascend(world w.World) (bool, error) {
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

	d.depth = target.Depth
	// SwapTo 後は現ステージ=target なので現在地で判定する
	if query.IsOnOverworld(world) {
		// 地上の StageField が resume で帯寸法の Level を戻すため寸法の手復元は不要。視界だけ強制再計算する
		query.GetVisionState(world).RequestUpdate()
	}

	if err := lifecycle.MovePlayerToPosition(world, conn.Coord); err != nil {
		return false, err
	}
	return true, nil
}

// Enter はオーバーワールドから遺跡へ入る。現在地、すなわち入口座標を上り階段へ結線して戻れるようにする。
// Descend の遺跡版で、行き先が1つ深い階でなく遺跡1階になる。プランナーは遺跡定義のプールから選ぶ
func (d *Driver) Enter(world w.World, defName string) error {
	return d.enterWith(world, defName, mapplanner.PlannerTypeRandom)
}

// enterWith はプランナーを固定して遺跡へ入る。planner が Random か未設定なら遺跡定義のプールから選ぶ。
// 共存機構の往復は Enter と同じ
func (d *Driver) enterWith(world w.World, defName string, planner mapplanner.PlannerType) error {
	// spawnFloor は d.planner を読んでプランナーを決める。ここで進入ごとに確定する
	d.planner = planner

	fromStage := query.GetDungeon(world).CurrentStage
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		return err
	}
	// 入口のオーバーワールド座標。swapTo 前に値でコピーする
	fromPos := world.Components.GridElement.Get(player).Coord

	// 危険度は入口の北進度と日数の高い方で進入ごとに引き直し全階で共有する。swapTo 前の入口座標 fromPos から引く
	d.danger = query.DangerLevelAt(world)
	if sb := query.GetSeamlessBand(world); sb != nil {
		if danger := query.DangerLevelForDepth(consts.NorthDepth(sb.SpawnChunkY(), sb.AbsChunkRow(fromPos.Y))); danger > d.danger {
			d.danger = danger
		}
	}

	target := gc.NewDungeonStage(defName, 1)
	// 既にその遺跡1階にいるなら自己スワップになるので何もしない。デバッグ進入で
	// 今いる遺跡を選んだ場合など。SwapTo は自己スワップを前提としない
	if fromStage == target {
		return nil
	}

	var landing plane.Coord[consts.Tile]
	var generated bool
	if err := stage.SwapTo(world, target, func(world w.World, key gc.StageKey) error {
		def, derr := GetDungeonDefinition(world.Resources.RawMaster, defName)
		if derr != nil {
			return derr
		}
		start, upStair, serr := d.spawnFloor(world, 1, def, key)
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

	d.depth = 1
	// 現ステージ=遺跡1階のキーが定義名を持つため、別途 DefinitionName を記録する必要はない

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

// Rebuild はデバッグ遺跡1階を指定プランナーで毎回作り直して入る。
//
// 共存方式では StageKey が永続し、再訪時 SwapTo は再生成せず既存ステージを resume する。
// プランナーを変えて見た目を試すこの用途では、それだと最初に作った階が resume され続けて
// 変わらない。そこで既存の階を Purge してから作り直す。現在地がその遺跡かどうかで分岐する。
func (d *Driver) Rebuild(world w.World, defName string, planner mapplanner.PlannerType) error {
	// spawnFloor は d.planner を読む。自己スワップ経路でも効くよう先に確定する
	d.planner = planner
	d.depth = 1

	target := gc.NewDungeonStage(defName, 1)
	from := query.GetDungeon(world).CurrentStage

	if from != target {
		// 他ステージから入る。既存のデバッグ階を消してから通常の進入経路に載せる。
		// Purge 済みなので SwapTo は resume でなく generate を通り、新プランナーで作り直す
		stage.Purge(world, target)
		return d.enterWith(world, defName, planner)
	}

	// 既にその遺跡にいる。SwapTo は自己スワップを前提としないので、その場で作り直す。
	// 上り階段の戻り先結線を引き継がないと Ascend が結線なしで失敗するため、Purge 前に控える
	def, err := GetDungeonDefinition(world.Resources.RawMaster, defName)
	if err != nil {
		return err
	}
	var carriedBack *gc.PortalConnection
	if up, _, ok := findPortal(world, gc.InteractionPortalPrev); ok && world.Components.PortalConnection.Has(up) {
		conn := *world.Components.PortalConnection.Get(up)
		carriedBack = &conn
	}

	stage.Purge(world, target)
	landing, upStair, err := d.spawnFloor(world, 1, def, target)
	if err != nil {
		return err
	}
	// 控えた戻り先を新しい上り階段へ移す。これで作り直しても元の階へ Ascend できる
	if carriedBack != nil {
		if cerr := setPortalConnection(world, upStair, carriedBack.Stage, carriedBack.Coord); cerr != nil {
			return cerr
		}
	}
	stage.ResetExploredTiles(world)
	query.InvalidateSpatialIndex(world)
	return lifecycle.MovePlayerToPosition(world, landing)
}
