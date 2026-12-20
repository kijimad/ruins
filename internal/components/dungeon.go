package components

import (
	"image/color"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// TileIdx はタイル番号
type TileIdx int

// LightInfo は視界内タイルの光源情報を保持する
type LightInfo struct {
	Darkness float64
	Color    color.RGBA
	Ambient  float64 // タイルが受ける環境光の明るさ。屋根の下ほど日照を受けず暗い
}

// SeamlessBand はオーバーワールドのアクティブ帯の永続状態を保持する。
// Active が true のときのみ有効。全フィールドがスカラーなので serde に乗る。
// これによりロード後や遺跡遷移後に Band を再構築できる。
type SeamlessBand struct {
	// Active はシームレスワールド中かを表す
	Active bool
	// RunSeed はチャンク決定的生成の元 seed
	RunSeed uint64
	// NorthIndex は北進したチャンク数。北へ進むほど増える
	NorthIndex consts.Chunk
	// ChunkW は1チャンクの幅
	ChunkW consts.Tile
	// ChunkH は帯の高さ
	ChunkH consts.Tile
	// Cols は帯の横のチャンク列数。有界
	Cols consts.Chunk
	// Rows は帯の縦チャンク行数。ゼロ値なら復元時に 1 へ正規化する
	Rows consts.Chunk
}

// BandOriginY は帯ローカル Y=0 すなわち北端が指す絶対タイル Y。北は -Y なので NorthIndex ぶん負へ伸びる。
func (sb SeamlessBand) BandOriginY() consts.AbsTileY {
	return consts.BandOriginY(sb.NorthIndex, sb.ChunkH)
}

// LocalToAbsY は帯ローカル Y を絶対 Y に変換する。
func (sb SeamlessBand) LocalToAbsY(localY consts.Tile) consts.AbsTileY {
	return consts.AbsTileY(localY) + sb.BandOriginY()
}

// AbsChunkRow は帯ローカルなタイル行 localY を絶対チャンク行へ移す。localY は帯ローカルで非負なので
// 素の整数除算で足りる。北は -Y なので NorthIndex ぶん引く。探索フォグ・マクロ地図・全画面図の単一出どころ。
func (sb SeamlessBand) AbsChunkRow(localY consts.Tile) consts.Chunk {
	return consts.Chunk(int(localY)/int(sb.ChunkH)) - sb.NorthIndex
}

// SpawnChunkY はプレイヤーが湧いた位置の絶対チャンク Y。奥行きの起点。プレイヤーは初期帯の中央行に
// 湧くので Rows/2 で確定し、以後 NorthIndex がいくつでも変わらない不変値になる。
func (sb SeamlessBand) SpawnChunkY() consts.Chunk {
	return sb.Rows / 2
}

// Dungeon は現在地を指すシングルトン。共存する複数ステージのうち、今どれが稼働中かを指す
// identity だけを持つ。フィールド寸法・探索履歴・帯データなどステージ固有の状態は各ステージの
// StageField が、時間や視界などグローバルな状態は専用シングルトンが持つ。
type Dungeon struct {
	// CurrentStage は現在稼働しているステージのキー。往復の swap で切り替える。
	// 階層数は CurrentStage.Depth から、ダンジョン定義名は CurrentStage.Name から導出する。
	// オーバーワールドは深度0で NewOverworldStage() の固定名を持つ。フィールド寸法・探索履歴・帯データは
	// 各ステージの StageField が持ち、ここは identity だけを指す。
	CurrentStage StageKey
}

// DungeonVisit は今入っている遺跡の訪れを持つシングルトン。遺跡へ入るたびに決め直し、その遺跡の全ての階を
// 作るときに使う。読み込みの後も同じ遺跡の続きの階を同じ決まりで作れるよう保存する。地上へ戻っても前の遺跡の
// 値が残るので、遺跡へ入る経路は階を作る前にかならず決め直す
type DungeonVisit struct {
	// Danger は遺跡の危険度。決めた危険度は consts.MinDanger 以上なので、0 は決めていないことだけを表す。
	// 0 なら階を作るたびに日数から決める
	Danger consts.Danger
	// Planner は階を作るプランナーの名前。空なら遺跡の定義のプールから選ぶ
	Planner rawschema.LayoutId
}

// NewDungeon は初期化されたDungeonを返す
func NewDungeon() *Dungeon {
	return &Dungeon{}
}

// Level は現在の階層
// タイル計算メソッドを提供する
type Level struct {
	// 横のタイル数
	TileWidth consts.Tile
	// 縦のタイル数
	TileHeight consts.Tile
}

// CoordToIndex はタイル座標から、タイルスライスのインデックスを求める
func (l *Level) CoordToIndex(pos plane.Coord[consts.Tile]) TileIdx {
	return TileIdx(int(pos.Y)*int(l.TileWidth) + int(pos.X))
}

// IndexToCoord はタイルスライスのインデックスからタイル座標を求める。CoordToIndex の逆操作
func (l *Level) IndexToCoord(idx TileIdx) plane.Coord[consts.Tile] {
	x := consts.Tile(int(idx) % int(l.TileWidth))
	y := consts.Tile(int(idx) / int(l.TileWidth))

	return plane.Coord[consts.Tile]{X: x, Y: y}
}

// Width はステージ幅。横の全体ピクセル数
func (l *Level) Width() consts.WorldPixel {
	return consts.WorldPixel(int(l.TileWidth) * int(consts.TileSize))
}

// Height はステージ縦。縦の全体ピクセル数
func (l *Level) Height() consts.WorldPixel {
	return consts.WorldPixel(int(l.TileHeight) * int(consts.TileSize))
}
