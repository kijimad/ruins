package systems

import (
	"image/color"
	"math"

	"github.com/kijimaD/ruins/internal/colors"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/geometry"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// VisionSystem はタイルごとの視界を計算するUpdaterシステム。
// 計算結果の光源情報は VisionState シングルトンに書き込み、描画側はそこから参照する。
type VisionSystem struct {
	// プレイヤー位置キャッシュ（タイル移動ごとに更新）
	lastPlayer    consts.Coord[consts.WorldPixel]
	isInitialized bool
}

// NewVisionSystem はVisionSystemを初期化する
func NewVisionSystem() *VisionSystem {
	return &VisionSystem{}
}

// String はシステム名を返す
// w.Updater interfaceを実装
func (sys VisionSystem) String() string {
	return "VisionSystem"
}

// Update は視界計算を行う
// w.Updater interfaceを実装
func (sys *VisionSystem) Update(world w.World) error {
	// プレイヤー位置を取得
	var playerGridElement *gc.GridElement
	playerQuery := ecs.NewFilter2[gc.GridElement, gc.Player](world.ECS).Query()
	for playerQuery.Next() {
		entity := playerQuery.Entity()
		playerGridElement = world.Components.GridElement.Get(entity)
	}

	if playerGridElement == nil {
		return nil
	}

	// タイル座標をワールドピクセル座標に変換
	playerPos := consts.TileCenterToWorld(playerGridElement.Coord)

	if query.GetDungeon(world) == nil {
		return nil
	}
	field := query.GetCurrentStageField(world)
	if field == nil {
		return nil
	}
	vs := query.GetVisionState(world)

	// 移動ごとの視界更新判定（移動ごとに更新）
	const updateThreshold = int(consts.TileSize)
	needsUpdate := !sys.isInitialized ||
		geometry.Abs(int(playerPos.X-sys.lastPlayer.X)) >= updateThreshold ||
		geometry.Abs(int(playerPos.Y-sys.lastPlayer.Y)) >= updateThreshold

	// 外部から要求された視界更新を消費する
	if vs.ConsumePendingUpdate() {
		needsUpdate = true
	}

	if !needsUpdate {
		return nil
	}

	// 視界遮断タイルのインデックスを構築する
	blockViewIndex := buildBlockViewIndex(world)

	visionRadius := consts.WorldPixel(visionRadiusTiles(world)) * consts.TileSize
	visibilityData := calculateTileVisibilityWithDistance(playerPos, visionRadius, blockViewIndex)

	// 光源情報を更新前にクリアする
	vs.LightSourceCache = make(map[gc.GridElement]gc.LightInfo)

	// 視界内タイルの光源情報を計算し、探索済みマークを行う。
	// マップ外座標はデータに含めない。
	// 環境光は明るさと色を持つ。ダンジョンは微小で無彩色、地上は時間帯の日照と色で、屋根の下は
	// 囲われの日照を受ける割合だけ日照を受ける。昼の屋外は全体が明るく松明が要らず、
	// ダンジョンと深夜と屋内は松明の届く範囲だけが見える
	ambient := dungeonAmbient
	ambientColor := [3]float64{1, 1, 1}
	var daylightPercents map[gc.GridElement]int
	if query.IsOnOverworld(world) {
		gt := query.GetGameTime(world)
		ambient = overworldDaylight(world.Resources.CalendarDefs, gt)
		ambientColor = overworldAmbientColor(world.Resources.CalendarDefs, gt)
		daylightPercents = buildDaylightPercentIndex(world)
	}
	lights := collectLitLights(world)
	visibleTiles := make(map[gc.GridElement]bool)
	for _, tileData := range visibilityData {
		if !tileData.Visible {
			continue
		}
		gridElement := gc.GridElement{Coord: consts.Coord[consts.Tile]{X: consts.Tile(tileData.Col), Y: consts.Tile(tileData.Row)}}
		if !isInMapBounds(gridElement, field.Level) {
			continue
		}

		tileAmbient := ambient
		if p, ok := daylightPercents[gridElement]; ok {
			tileAmbient = shelteredAmbient(ambient, p)
		}
		info := calculateLightSourceDarkness(lights, consts.Coord[int]{X: tileData.Col, Y: tileData.Row}, blockViewIndex, tileAmbient, ambientColor)
		// 明るさが閾値未満なら見えない。視界を光の届く範囲へ寄せる。
		// 見えないタイルは記憶側へ回るので、暗所の敵やアイテムは自然に隠れる。
		// 足元の1マスは手探りで分かるので暗くても見える
		if 1.0-info.Darkness < visibilityThreshold && gridElement != *playerGridElement {
			continue
		}
		vs.LightSourceCache[gridElement] = info
		field.ExploredTiles[gridElement] = true
		visibleTiles[gridElement] = true
	}
	vs.VisibleTiles = visibleTiles

	sys.lastPlayer = playerPos
	sys.isInitialized = true

	return nil
}

// TileVisibility はレイキャストによるタイルの可視性判定結果を表す
type TileVisibility struct {
	Row     int
	Col     int
	Visible bool
}

type (
	// VisibleDarkness は視界内タイルの暗闇の強さを表す
	VisibleDarkness float64
	// RememberedDarkness は記憶済みタイルの暗闇の強さを表す
	RememberedDarkness float64
)

// TileRenderInfo はタイルごとの描画情報を表す
type TileRenderInfo interface {
	tileRenderInfo()
}

// TileRenderVisible は視界内の状態
type TileRenderVisible struct {
	Darkness   VisibleDarkness // 暗闘の強さ。0.0で完全に明るく、1.0で完全に暗い
	LightColor color.RGBA      // 光源がある場合の色
	Ambient    float64         // タイルが受ける環境光の明るさ。光の情報が無ければ 0 で、昼の底上げを受けない
}

func (TileRenderVisible) tileRenderInfo() {}

// TileRenderRemembered は視界外だが記憶済みの状態。動かない物だけを記憶の色味で暗く描く
type TileRenderRemembered struct {
	Darkness RememberedDarkness
}

func (TileRenderRemembered) tileRenderInfo() {}

// TileRenderUnexplored はまだ一度も見ていない未探索の状態。
// 未探索は viewport の大半を占め map へ格納するとコストが高いので、map には入れず
// tileRenderAt が不在時に返す番兵として使う。
type TileRenderUnexplored struct{}

func (TileRenderUnexplored) tileRenderInfo() {}

// tileRenderAt はタイルの描画情報を返す。map に無いタイルは未探索とみなし
// TileRenderUnexplored を返す。不在を未探索へ明示的に写し、呼び出し側で3状態を網羅できるようにする。
func tileRenderAt(m map[gc.GridElement]TileRenderInfo, grid gc.GridElement) TileRenderInfo {
	if info, ok := m[grid]; ok {
		return info
	}
	return TileRenderUnexplored{}
}

// computeTileRenderMap はタイルごとの描画情報を一括計算する。
// VisibleTiles・ExploredTiles・光源情報を統合して、
// 各描画関数が参照するだけで済む描画情報マップを返す
func computeTileRenderMap(world w.World, lights map[gc.GridElement]gc.LightInfo) map[gc.GridElement]TileRenderInfo {
	result := make(map[gc.GridElement]TileRenderInfo)
	field := query.GetCurrentStageField(world)
	vs := query.GetVisionState(world)

	// 現在見えているタイルを設定する。明るさは光源の加算結果 li.Darkness を使う。
	// ただし記憶タイルより暗くはしない。今見えているタイルが、ただ記憶しているだけの
	// タイルより暗く見えると、光の輪の縁だけが黒いリングになって不自然になるのを防ぐ
	for grid := range vs.VisibleTiles {
		visible := TileRenderVisible{Darkness: DarknessVisible}
		if li, ok := lights[grid]; ok {
			visible.Darkness = VisibleDarkness(math.Min(li.Darkness, float64(DarknessRemembered)))
			visible.Ambient = li.Ambient
			// 完全な暗黒には色を乗せない。描画側も無視するが、意図を明示する
			if li.Darkness < 1.0 {
				visible.LightColor = li.Color
			}
		}
		result[grid] = visible
	}

	// 視界外だが記憶済みのタイルを設定する
	if field != nil {
		for grid := range field.ExploredTiles {
			if _, exists := result[grid]; !exists {
				result[grid] = TileRenderRemembered{Darkness: DarknessRemembered}
			}
		}
	}

	return result
}

// isInMapBounds は座標がマップの有効範囲内かを判定する
func isInMapBounds(grid gc.GridElement, level gc.Level) bool {
	return grid.X >= 0 && grid.X < level.TileWidth && grid.Y >= 0 && grid.Y < level.TileHeight
}

// calculateTileVisibilityWithDistance はレイキャストでタイルごとの可視性と距離を計算する。
// 結果はキーで引かず順に走査するだけなので、マップでなくスライスで返す。座標は各要素の
// Row・Col が持つ。タイルごとの文字列キー生成を避け、視界内タイル数ぶんの alloc を無くす。
func calculateTileVisibilityWithDistance(playerPos consts.Coord[consts.WorldPixel], radius consts.WorldPixel, blockIndex map[gc.GridElement]bool) []TileVisibility {
	// プレイヤーの位置からタイル座標を計算
	playerTileX := int(playerPos.X) / int(consts.TileSize)
	playerTileY := int(playerPos.Y) / int(consts.TileSize)

	// 視界範囲を分割して段階的処理（視界範囲最適化）
	maxTileDistance := int(radius)/int(consts.TileSize) + 2

	// 走査する正方形のタイル数を上限に事前確保し、追加時の再確保を避ける
	side := 2*maxTileDistance + 1
	visibility := make([]TileVisibility, 0, side*side)

	// タイルベース視界判定（Dark Days Ahead風）

	for dx := -maxTileDistance; dx <= maxTileDistance; dx++ {
		for dy := -maxTileDistance; dy <= maxTileDistance; dy++ {
			tileX := playerTileX + dx
			tileY := playerTileY + dy

			// タイルの中心座標を計算
			tileCenter := consts.TileCenterToWorld(consts.Coord[consts.Tile]{X: consts.Tile(tileX), Y: consts.Tile(tileY)})

			// プレイヤーからタイル中心への距離をチェック（平方根計算の最適化）
			dxF := float64(tileCenter.X - playerPos.X)
			dyF := float64(tileCenter.Y - playerPos.Y)
			distanceSquared := dxF*dxF + dyF*dyF
			radiusSquared := float64(radius) * float64(radius)

			// 視界範囲内のタイルのみ処理
			if distanceSquared <= radiusSquared {
				visible := isTileVisibleByRaycast(playerPos, tileCenter, blockIndex)

				visibility = append(visibility, TileVisibility{
					Row:     tileY,
					Col:     tileX,
					Visible: visible,
				})
			}
			// 視界外のタイルは処理しない（最適化）
		}
	}

	return visibility
}

// isTileVisibleByRaycast はタイルベース視界判定
func isTileVisibleByRaycast(player, target consts.Coord[consts.WorldPixel], blockIndex map[gc.GridElement]bool) bool {
	// タイル座標に変換
	playerTileX := int(player.X / consts.TileSize)
	playerTileY := int(player.Y / consts.TileSize)
	targetTileX := int(target.X / consts.TileSize)
	targetTileY := int(target.Y / consts.TileSize)

	// 同じタイルまたは隣接タイルは常に見える
	if geometry.Abs(targetTileX-playerTileX) <= 1 && geometry.Abs(targetTileY-playerTileY) <= 1 {
		return true
	}

	// ブレゼンハムのライン描画アルゴリズムでタイルベースの視線判定
	return bresenhamLineOfSight(playerTileX, playerTileY, targetTileX, targetTileY, blockIndex)
}

// bresenhamLineOfSight はブレゼンハムアルゴリズムを使用したタイルベース視線判定。起点と終点のタイルは遮らない
func bresenhamLineOfSight(x0, y0, x1, y1 int, blockIndex map[gc.GridElement]bool) bool {
	dx := geometry.Abs(x1 - x0)
	dy := geometry.Abs(y1 - y0)

	var sx, sy int
	if x0 < x1 {
		sx = 1
	} else {
		sx = -1
	}
	if y0 < y1 {
		sy = 1
	} else {
		sy = -1
	}

	err := dx - dy
	x, y := x0, y0

	for {
		// ターゲットに到達したら見える
		if x == x1 && y == y1 {
			return true
		}

		if (x != x0 || y != y0) && blockIndex[gc.GridElement{Coord: consts.Coord[consts.Tile]{X: consts.Tile(x), Y: consts.Tile(y)}}] {
			return false
		}

		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x += sx
		}
		if e2 < dx {
			err += dx
			y += sy
		}
	}
}

// visionRadiusTiles は視界の半径を返す。屋外の天候で視程を縮める。地下では地上の天候は視界に効かせない。
// VisionDelta は負か0のみを想定し、下限で床を打ち0にはしない。正の値を足す天候を作るなら上限も要る
func visionRadiusTiles(world w.World) consts.Tile {
	const minVisionTiles consts.Tile = 8
	weatherVision := 0
	if query.IsOnOverworld(world) {
		weatherVision = world.Resources.WeatherDefs.Kinds[query.GetWeather(world).Current].Effect.VisionDelta
	}
	return max(consts.VisionRadiusTiles+consts.Tile(weatherVision), minVisionTiles)
}

// overworldDaylight は地上の日照の明るさを、隣接する時間帯の中心値の間を線形補間して連続に返す。
// 段差だと夕へ入った瞬間に暗くなり夜のように見えるので、代表値をなだらかにつないで徐々に変える。
func overworldDaylight(defs gc.CalendarDefs, gt *gc.GameTime) float64 {
	from, to, t := gt.GetDaylightLerp()
	a := defs.TimesOfDay[from].Daylight
	b := defs.TimesOfDay[to].Daylight
	return a + (b-a)*t
}

// overworldAmbientColor は地上の環境光の色を、隣接する時間帯の中心色の間を線形補間して連続に返す。
// 段差だと夕焼け色が一瞬で寒色の夜へ切り替わるので、代表色をなだらかにつないで徐々に変える。
// 明るさは overworldDaylight が持つので、ここは色味だけを表す。
func overworldAmbientColor(defs gc.CalendarDefs, gt *gc.GameTime) [3]float64 {
	from, to, t := gt.GetDaylightLerp()
	a := defs.TimesOfDay[from].AmbientColor
	b := defs.TimesOfDay[to].AmbientColor
	return [3]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

// shelteredAmbient は日照 daylight のうち percent の割合だけを受けた環境光を返す。0 ならダンジョンと同じ暗さになる。
// 日照がダンジョンより暗くても、屋根の下が屋外より明るくはならない
func shelteredAmbient(daylight float64, percent int) float64 {
	return math.Min(daylight, dungeonAmbient+(daylight-dungeonAmbient)*float64(percent)/100)
}

// buildDaylightPercentIndex は日照を減らして受けるタイルの座標と、日照を受ける割合を集める。表に無い座標は日照をそのまま受ける
func buildDaylightPercentIndex(world w.World) map[gc.GridElement]int {
	index := make(map[gc.GridElement]int)
	shelters := world.Resources.TileEnvDefs.Shelters
	q := query.ActiveFilter3[gc.GridElement, gc.TileEnvironment, gc.Tile](world).Query()
	for q.Next() {
		def, ok := shelters[world.Components.TileEnvironment.Get(q.Entity()).Shelter]
		if ok && def.DaylightPercent < 100 {
			index[*world.Components.GridElement.Get(q.Entity())] = def.DaylightPercent
		}
	}
	return index
}

// lightAccum は環境光と光源を畳んで明るさと色を溜める。フィルタ列で順に組み立てる。
type lightAccum struct {
	brightness       float64 // 加算した明るさ。resolve で 0..1 にクランプする
	sumR, sumG, sumB float64 // 色の加重和。weight で割って平均色にする
	weight           float64 // 加重和の総重み
}

// ambientLight は環境光を基底に置いた accum を返す。無照明のタイルはこの色と明るさになる。
func ambientLight(ambient float64, color [3]float64) lightAccum {
	return lightAccum{
		brightness: ambient,
		sumR:       color[0] * 255 * ambient,
		sumG:       color[1] * 255 * ambient,
		sumB:       color[2] * 255 * ambient,
		weight:     ambient,
	}
}

// addSource は光源1つを寄与 contrib で足す。明るさは加算合成、色は加重和へ積む。
func (a lightAccum) addSource(c color.RGBA, contrib float64) lightAccum {
	a.brightness += contrib
	a.sumR += float64(c.R) * contrib
	a.sumG += float64(c.G) * contrib
	a.sumB += float64(c.B) * contrib
	a.weight += contrib
	return a
}

// resolve は溜めた明るさと色を LightInfo にまとめる。
func (a lightAccum) resolve() gc.LightInfo {
	brightness := math.Max(0, math.Min(1, a.brightness))
	col := colors.Black
	if a.weight > 0 {
		col.R = uint8(math.Min(255, a.sumR/a.weight))
		col.G = uint8(math.Min(255, a.sumG/a.weight))
		col.B = uint8(math.Min(255, a.sumB/a.weight))
	}
	return gc.LightInfo{Darkness: 1 - brightness, Color: col}
}

// litLight は視界の計算で照らす光源1つの位置と光
type litLight struct {
	pos   gc.GridElement
	light gc.LightSource
}

// collectLitLights は位置を持ち今照らしている光源を集める。タイルごとに走査しないよう視界の計算の先頭で1度だけ呼ぶ。
// 手持ち欄の灯りは位置を持たず、プレイヤー自身の光源を通して照らす
func collectLitLights(world w.World) []litLight {
	player, err := query.GetPlayerEntity(world)
	if err != nil {
		player = ecs.Entity{}
	}
	var lights []litLight
	lightQuery := query.ActiveFilter2[gc.LightSource, gc.GridElement](world).Query()
	for lightQuery.Next() {
		e := lightQuery.Entity()
		if !query.LightLit(world, player, e) {
			continue
		}
		ls, pos := lightQuery.Get()
		lights = append(lights, litLight{pos: *pos, light: *ls})
	}
	return lights
}

// calculateLightSourceDarkness はタイルの明るさを光源の加算合成で求め、暗さ=1-明るさで返す。
// 環境光を基底に、各光源を減衰と suppress で絞って足し込む。壁で視線が遮られた光源は寄与しない。
func calculateLightSourceDarkness(lights []litLight, tile consts.Coord[int], blockIndex map[gc.GridElement]bool, ambient float64, ambientColor [3]float64) gc.LightInfo {
	acc := ambientLight(ambient, ambientColor)

	// 環境光で光源の寄与を絞る係数。lightFadeLow 以下で満額、lightFadeHigh 以上で 0。明るさと色の両方にかける
	suppress := 1 - smoothstep(lightFadeLow, lightFadeHigh, ambient)

	for i := range lights {
		lightSource, lightGrid := &lights[i].light, lights[i].pos
		distance := geometry.Distance(float64(tile.X), float64(tile.Y), float64(lightGrid.X), float64(lightGrid.Y))
		if distance > float64(lightSource.Radius) {
			continue
		}
		// 光源からタイルへの視線が壁で遮られているなら光は届かない。壁の裏へ漏らさない。
		if !bresenhamLineOfSight(int(lightGrid.X), int(lightGrid.Y), tile.X, tile.Y, blockIndex) {
			continue
		}

		// 中心1タイルまでは最大の明るさにする
		if distance < 1.0 {
			distance = 1.0
		}
		nd := distance / float64(lightSource.Radius)

		// 平坦な床を照らす見た目にする。半径の内側 lightPlateau までは一様に明るく、
		// 外縁だけ滑らかに0へ落とす。中心だけ極端に明るい逆二乗だと、トップダウンでは
		// 光った球のように見えてしまうのを避ける
		atten := 1.0 - smoothstep(lightPlateau, 1.0, nd)

		acc = acc.addSource(lightSource.Color, atten*suppress)
	}

	info := acc.resolve()
	info.Ambient = ambient
	return info
}

// 各タイル状態の暗闇の強さ
const (
	DarknessVisible    VisibleDarkness    = 0.15
	DarknessRemembered RememberedDarkness = 0.75
)

// ライティングの調整値
const (
	// dungeonAmbient はダンジョンの環境光。松明が無いと見えないくらい暗い
	dungeonAmbient = 0.06
	// lightFadeLow は光源のフェードの下端。これ以下の環境光では光源が満額効く
	lightFadeLow = 0.45
	// lightFadeHigh は光源のフェードの上端。これ以上の環境光では光源が明るさも色も足さない。
	// ここで消えた明るさは render3d.go の dayOverbright が日中の底上げで補う
	lightFadeHigh = 0.8
	// visibilityThreshold はこの明るさ未満のタイルを見えないとみなす境界。視界を光の届く範囲へ寄せる
	visibilityThreshold = 0.10
	// lightPlateau は光源の平坦域。正規化距離がこの値までは一様に明るく、外縁で滑らかに落とす
	lightPlateau = 0.45
)

// smoothstep は edge0..edge1 を 0..1 へ滑らかに写す。両端の傾きが0のS字。
func smoothstep(edge0, edge1, x float64) float64 {
	t := (x - edge0) / (edge1 - edge0)
	t = math.Max(0, math.Min(1, t))
	return t * t * (3 - 2*t)
}

// buildBlockViewIndex は見通せない地形と置物のタイル座標をインデックス化する
func buildBlockViewIndex(world w.World) map[gc.GridElement]bool {
	index := make(map[gc.GridElement]bool)
	q := query.ActiveFilter2[gc.GridElement, gc.Visibility](world).Without(ecs.C[gc.Dead]()).Query()
	for q.Next() {
		if !world.Components.Visibility.Get(q.Entity()).SeeThrough {
			index[*world.Components.GridElement.Get(q.Entity())] = true
		}
	}
	return index
}
