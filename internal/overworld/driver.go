package overworld

import (
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/gamelog"
	mapplanner "github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/raw"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/kijimaD/ruins/internal/worldstream"
	"github.com/mlange-42/ark/ecs"
)

// NewGameParams は新規オーバーワールド開始時のプレイ固有パラメータ。
// プレイごとに変わるのは RunSeed だけ。帯形状は OverworldDefinition マスタが持つ。
type NewGameParams struct {
	RunSeed uint64
}

// Driver はオーバーワールド帯の実行時状態と操作をまとめる。DungeonState が保持し委譲する。
// オーバーワールドとダンジョンの本質的な違いは「フロアを作り直さず帯をスライドさせ続ける」点だけで、
// その帯固有のロジックをこの Driver に閉じ込め、states パッケージから分離する。
type Driver struct {
	planner mapplanner.PlannerType
	// definition は帯形状の供給元。新規開始で使い、ロード復元では帯形状を SeamlessBand から得るので不要
	definition *dungeon.OverworldDefinition
	params     *NewGameParams // 新規開始のプレイ固有パラメータ。ロード復元では nil
	band       *worldstream.Band
	gen        worldstream.ChunkGen
}

// NewDriver は帯ドライバを構成する。params が非 nil なら新規開始、nil ならロード復元。
// definition は新規開始時の帯形状の供給元。ロード復元では帯形状を SeamlessBand から得るので nil でよい。
// 実際の帯生成・復元は Start で行う。
func NewDriver(planner mapplanner.PlannerType, definition *dungeon.OverworldDefinition, params *NewGameParams) *Driver {
	return &Driver{planner: planner, definition: definition, params: params}
}

// Start は帯ドライバを用意する。新規開始なら初期帯を生成し現ステージをオーバーワールドに
// 確定する。ロード復元なら SeamlessBand から Band と ChunkGen を作り直す。
func (dr *Driver) Start(world w.World) error {
	d := query.GetDungeon(world)

	// 視界の強制再計算は呼び出し側 DungeonState.OnStart が開始時にまとめて立てる。
	// オーバーワールドと通常ダンジョンで同じ扱いにするため、ここでは触らない。

	// 帯データは現ステージの StageField が持つ。ロード復元なら serde で戻っており、新規開始なら未生成で nil。
	sb := query.GetSeamlessBand(world)
	if sb != nil && sb.Active {
		// ロード復元。CurrentStage は serde で復元済みなので触らない。帯データは
		// オーバーワールドの StageField にしか無く、遺跡滞在中のセーブは現ステージが遺跡なので
		// ここには到達しない。newResumeStateFactory が DungeonState を選ぶ。
		if err := dr.restoreFromSave(world, sb); err != nil {
			return err
		}
	} else {
		// 新規開始。オーバーワールドから始める。共存機構が現在地を識別するのに使う。
		d.CurrentStage = gc.NewOverworldStage()
		if err := dr.startInitialBand(world); err != nil {
			return err
		}
	}

	return nil
}

// restoreFromSave はセーブ済みの SeamlessBand から Band ドライバと ChunkGen を再構築する。
// 帯タイル・Level・プレイヤーは serde で復元済みなので再生成はしない。帯の生成の調整値が使えない値ならエラーを返す
func (dr *Driver) restoreFromSave(world w.World, sb *gc.SeamlessBand) error {
	if err := validateGenParams(sb.GenParams); err != nil {
		return err
	}
	// Rows がゼロ値なら1へ正規化して1行の帯として復元する
	rows := max(sb.Rows, 1)
	dr.band = worldstream.NewBandAt(sb.ChunkW, sb.ChunkH, sb.Cols, rows, sb.NorthIndex)
	dr.gen = NewChunkGen(world, sb.RunSeed, sb.ChunkW, sb.ChunkH, max(sb.Cols, 1), dr.planner, sb.GenParams)
	query.InvalidateSpatialIndex(world)
	return nil
}

// startInitialBand は新規開始として初期帯を決定的生成し、帯状態を SeamlessBand へ記録し、
// プレイヤーとキューブを中央チャンク付近へ置く。帯パラメータは params から取る。
//
// この関数は新規開始で一度だけ走る。セーブ復帰は Start が restoreFromSave の枝を選ぶのでここは走らず、
// プレイヤー・キューブ・全エンティティは serde で復元される。したがってここでの生成に復帰時の
// 二重生成対策は要らない。
func (dr *Driver) startInitialBand(world w.World) error {
	p := dr.params
	if p == nil {
		return fmt.Errorf("starting a new overworld requires band parameters")
	}
	if dr.definition == nil {
		return fmt.Errorf("starting a new overworld requires a band shape definition")
	}

	// 帯形状はマスタ、すなわち OverworldDefinition から取る。RunSeed だけがプレイ固有
	chunkW, chunkH, cols, rows := dr.definition.BandShape()
	dr.band = worldstream.NewBand(chunkW, chunkH, cols, rows)
	// 帯データを現ステージ、すなわちオーバーワールドの StageField エンティティへ確保する。
	// 以後この帯データの有無がオーバーワールド判定を兼ねる。値を書き込んでセーブに対応する
	sb := query.EnsureSeamlessBand(world)
	sb.Active = true
	sb.RunSeed = p.RunSeed
	sb.NorthIndex = dr.band.NorthIndex()
	sb.ChunkW = chunkW
	sb.ChunkH = chunkH
	sb.Cols = dr.band.Cols()
	sb.Rows = dr.band.Rows()
	sb.GenParams = DefaultGenParams(world.Resources.RawMaster)
	dr.gen = NewChunkGen(world, p.RunSeed, chunkW, chunkH, cols, dr.planner, sb.GenParams)

	// 初期帯 ＝ cols*chunkW × chunkH の単一マップを決定的生成する。探索履歴はStageField が持ち初期化済み
	if err := dr.generateBandChunks(world, chunkW, chunkH); err != nil {
		return err
	}

	// プレイヤーを開始チャンクの真ん中に一番近い歩行可能タイルへ湧かせる。開始チャンクは墜落現場で、
	// 絵の真ん中を歩ける地面にしてある。居なければ生成、居れば移動
	start := spawnChunkOf(sb.Cols, sb.SpawnChunkY())
	center := plane.Coord[consts.Tile]{
		X: start.X.Tiles(chunkW) + chunkW/2,
		Y: start.Y.Tiles(chunkH) + chunkH/2,
	}
	spawn := walkableSpawnNear(world, center)
	if _, err := query.GetPlayerEntity(world); err != nil {
		name, perr := raw.PlayerMemberID(world.Resources.RawMaster)
		if perr != nil {
			return perr
		}
		if _, serr := lifecycle.SpawnPlayer(world, spawn, name); serr != nil {
			return fmt.Errorf("failed to spawn player: %w", serr)
		}
	} else if merr := lifecycle.MovePlayerToPosition(world, spawn); merr != nil {
		return fmt.Errorf("failed to place player: %w", merr)
	}

	// プレイヤーの行が最初のキューブを持てば、近くで車体が空く場所へ1台停め、最初の設備を載せておく
	query.InvalidateSpatialIndex(world)
	member, err := raw.PlayerMember(world.Resources.RawMaster)
	if err != nil {
		return err
	}
	if member.StartingCube == nil {
		return nil
	}
	cubeAt, ok := query.FindBodySpace(world, gc.InvalidEntity, spawn.Add(plane.Coord[consts.Tile]{X: cubeSpawnOffset}), query.DefaultBodyShape(), cubeSpawnReach)
	if !ok {
		return fmt.Errorf("no space to place the cube near %s", spawn)
	}
	cube, cerr := lifecycle.SpawnCube(world, *member.StartingCube, cubeAt)
	if cerr != nil {
		return fmt.Errorf("failed to spawn cube: %w", cerr)
	}
	if derr := lifecycle.LoadStartingFacilities(world, *member.StartingCube, cube); derr != nil {
		return fmt.Errorf("failed to load starting facilities: %w", derr)
	}

	query.InvalidateSpatialIndex(world)
	return nil
}

const (
	// cubeSpawnOffset は始めるときにキューブの車体を探し始める、プレイヤーから東への距離。基準の車体がプレイヤーに掛からない
	cubeSpawnOffset consts.Tile = 4
	// cubeSpawnReach は始めるときにキューブの車体を探す輪の数
	cubeSpawnReach consts.Tile = 20
)

// walkableSpawnNear は center から外側のリングへ順に探し、通れる最初のタイル座標を返す。
// 開始チャンクが荒れ地でなく建物でも、プレイヤーを壁の中へ湧かせないための安全策。
// 帯は全域が dirt で埋まり歩行可能タイルが必ず近くにあるため、見つからなければ中央を返す。
func walkableSpawnNear(world w.World, center plane.Coord[consts.Tile]) plane.Coord[consts.Tile] {
	blocked := make(map[gc.GridElement]bool)
	query.ForEachImpassable(world, func(e ecs.Entity) {
		blocked[*world.Components.GridElement.Get(e)] = true
	})
	x0, y0 := int(center.X), int(center.Y)
	at := func(x, y int) plane.Coord[consts.Tile] {
		return plane.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}
	}
	isBlocked := func(x, y int) bool { return blocked[gc.GridElement{Coord: at(x, y)}] }
	for r := range 100 {
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				// リングの外周だけ見る。内側は前の r で確認済み
				if r > 0 && dx > -r && dx < r && dy > -r && dy < r {
					continue
				}
				if !isBlocked(x0+dx, y0+dy) {
					return at(x0+dx, y0+dy)
				}
			}
		}
	}
	return at(x0, y0)
}

// generateBandChunks は Level を帯全域に設定し、rows × K のチャンクを各スロットへ決定的生成する。
// Level 設定は帯寸法が不変なので再設定しても冪等で無害。
func (dr *Driver) generateBandChunks(world w.World, chunkW, chunkH consts.Tile) error {
	overworldKey := gc.NewOverworldStage()
	field := query.EnsureStageField(world, overworldKey)
	field.Level = gc.Level{TileWidth: dr.band.Width(), TileHeight: dr.band.Height()}
	field.BaseTemp = dungeon.BaseTemperatureFor(world.Resources.RawMaster, overworldKey.Name)
	for cy := range dr.band.Rows() {
		for i := range dr.band.Cols() {
			// X は有界なので絶対チャンク列はそのまま i。Y は北進ぶん負へずらした絶対チャンク行
			c := plane.Coord[consts.Chunk]{X: i, Y: cy - dr.band.NorthIndex()}
			if err := dr.gen(c, i.Tiles(chunkW), cy.Tiles(chunkH)); err != nil {
				return fmt.Errorf("failed to generate chunk (x=%d, y=%d): %w", c.X, c.Y, err)
			}
		}
	}
	return nil
}

// NorthIndex は帯の現在の北インデックスを返す。テストや検証用。
func (dr *Driver) NorthIndex() consts.Chunk {
	return dr.band.NorthIndex()
}

// MaybeShift はプレイヤーが中央チャンクを出ていれば帯をシフトし、シフトしたかを返す。
// 停めたキューブがあり、運転しているキューブが無い間はシフトしない。運転している間はプレイヤーの位置でずれる。
// シフトするとリベースでプレイヤーが中央へ動くため、呼び出し側はカメラを再センタリングする。
//
// 座標を平行移動する破壊的操作なので、ターンが完全に解決した安定点でのみ行う。すなわち
// プレイヤーターンの Player フェーズかつプレイヤーが継続アクティビティ中でないとき。
func (dr *Driver) MaybeShift(world w.World) (bool, error) {
	if query.GetTurnState(world).Phase != gc.TurnPhasePlayer {
		return false, nil
	}
	if query.CubeHoldsBand(world) {
		return false, nil
	}
	playerEntity, err := query.GetPlayerEntity(world)
	if err != nil {
		return false, fmt.Errorf("shift check requires a player: %w", err)
	}
	if query.HasActivity(world, playerEntity) {
		return false, nil
	}
	// 中央チャンクに収まるまでシフトを繰り返す。各シフトはプレイヤーを chunkH ぶん中央へ寄せるため、
	// 必ず有限回で収束する。
	shifted := false
	for {
		localY := world.Components.GridElement.Get(playerEntity).Y
		if dr.band.ShouldShiftNorth(localY) {
			dr.dropCubesInSouthRow(world)
			if err := dr.band.ShiftNorth(world, dr.gen); err != nil {
				return shifted, err
			}
			shifted = true
			continue
		}
		// 南シフトはしない。帯は北へのみ進み破棄済みチャンクを再生成しないので、
		// 到達した最南端より南へは戻れない。後戻り不可はこの北進だけで保つ
		break
	}
	if shifted {
		// Band の最終 northIndex を永続状態へ書き戻す。セーブに要るのは最終値だけなので、
		// シフトのたびでなくループを抜けてから一度だけ同期する
		query.GetSeamlessBand(world).NorthIndex = dr.band.NorthIndex()
		dr.warnStrandedCube(world)
	}
	return shifted, nil
}

// dropCubesInSouthRow は、車体が南端の行に掛かるキューブを、設備とその中身ごと消す。南端の行はマスごとに消えるので、
// 消える前に車体をまとまりで消さないと、中心だけ、または設備だけが残り、どのキューブにも属さない設備ができる
func (dr *Driver) dropCubesInSouthRow(world w.World) {
	// 運転しているキューブは消えない。帯はプレイヤーが中央の行より北へ出たときにずれ、操縦盤から一番遠い枠までは枠の数の
	// 上限より短い。帯の中央の行から南端の行までの距離がその上限より大きいので、届かない。この帯の形の条件はテストで守る
	var drop []ecs.Entity
	for _, cube := range query.CubesOnStage(world) {
		if dr.bodyInSouthRow(world, cube) {
			drop = append(drop, cube)
			drop = append(drop, query.BodyFacilities(world, cube)...)
		}
	}
	lifecycle.Destroy(world, drop)
	if len(drop) > 0 {
		query.InvalidateSpatialIndex(world)
	}
}

// warnStrandedCube は次の北シフトで破棄される南端の行に車体が掛かるキューブがあればログで警告する。
func (dr *Driver) warnStrandedCube(world w.World) {
	for _, cube := range query.CubesOnStage(world) {
		if dr.bodyInSouthRow(world, cube) {
			gamelog.New(query.GetGameLog(world)).
				Markup(query.T(world, "The cube is too far behind. Go further north and it will be left behind.")).
				Log()
			return
		}
	}
}

// bodyInSouthRow は cube の車体のマスが1つでも南端の行に掛かるかを返す
func (dr *Driver) bodyInSouthRow(world w.World, cube ecs.Entity) bool {
	for _, t := range query.BodyTiles(world, cube) {
		if dr.band.InSouthRow(t.Y) {
			return true
		}
	}
	return false
}
