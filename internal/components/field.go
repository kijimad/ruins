package components

import (
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/mlange-42/ark/ecs"
)

// Position はフィールド上に座標をもって存在する
// 値はカメラ変換前のワールド座標。描画時にはスクリーン座標へ変換する必要がある
// スプライトはこの位置に中心を合わせて配置する
// -----
// |   |
// | * |
// |   |
// -----
type Position struct {
	plane.Coord[consts.WorldPixel]
}

// GridElement はフィールド上にグリッドに沿って存在する
// スプライトはグリッドに沿って配置する
// *----
// |   |
// |   |
// |   |
// -----
type GridElement struct {
	plane.Coord[consts.Tile]
}

// Rect は矩形を表す構造体。Min が左上、Max が右下の隅
type Rect struct {
	Min plane.Coord[consts.Tile]
	Max plane.Coord[consts.Tile]
}

// Center は矩形の中心座標を返す
func (r *Rect) Center() (consts.Tile, consts.Tile) {
	x := (r.Min.X + r.Max.X) / 2
	y := (r.Min.Y + r.Max.Y) / 2
	return x, y
}

// Width は矩形の幅をタイル数で返す。Min と Max は両端を含む閉区間なので Max-Min+1。
func (r *Rect) Width() consts.Tile { return r.Max.X - r.Min.X + 1 }

// Height は矩形の高さをタイル数で返す。Min と Max は両端を含む閉区間なので Max-Min+1。
func (r *Rect) Height() consts.Tile { return r.Max.Y - r.Min.Y + 1 }

// Tile はタイルエンティティであることを示すタグコンポーネント
type Tile struct{}

// Passage は地形と置物の通り方。キャラクターは持たない。置く設備は置物へ変わるときに備えてアイテムのうちから持つ
type Passage struct {
	Passable bool
	// Cost は上へ移るときに標準の移動に足す移動コスト。通れないときは使わない
	Cost int
}

// Visibility は地形と置物の見通し。キャラクターは持たない。置く設備は置物へ変わるときに備えてアイテムのうちから持つ
type Visibility struct {
	SeeThrough bool
}

// Renderable はフィールド上で描画できる
type Renderable struct{}

// Cube は移動拠点キューブであることを示すマーカー。SpawnCube が付与し、熱をためる EnergyStore を一緒に持たせる。
// 車体を持つキューブは、Deployed を持つ停めた状態か、持たない運転している状態のどちらかにある。
type Cube struct {
	// Facing は車体の前の向き。東西南北のどれかで、ゼロなら北
	Facing plane.Coord[consts.Tile]
}

// CubeCore はキューブの核に付く。核を使うと、隣に新しいキューブを組み上げる
type CubeCore struct {
	// Cube は組み上げるキューブの種類。raw の cubes の行を id で指す
	Cube string
}

// Deployed はキューブが停めてあることを示す。無いキューブは、プレイヤーが操縦盤に立って運転している
type Deployed struct{}

// CubeControls は操縦盤の設備に付く。上に立ってキューブメニューを開き、運転を始める
type CubeControls struct{}

// CubeModule はキューブに装着するモジュールの性能。値は導出でなくアイテム固有なので spawn 時に raw から
// 設定して保持し、実効範囲は装着関係から読み取り時に導く。
type CubeModule struct {
	FuelCapacityBonus consts.Heat // 燃料タンクの容量の伸び幅
}

// CubeFrame は車体の枠の置物に付く。キューブの位置から上下左右でつながる枠のマスが、その車体になる
type CubeFrame struct{}

// Deployable はキューブの車体へ装着できるアイテムであることを表すマーカー。設備の効果は装着した実体が
// 持つコンポーネントに内在する。装備品の実効 stat が装備品自身に内在するのと同じで、装着は実体を削除せず
// ロケーションを移すだけ。装着・撤去は設備画面からのみ行い、フィールドで歩いて拾えないよう拾得から除外する。
type Deployable struct{}

// LocationInstalled はキューブに装着したモジュールであることを示すロケーション。Backpack・Storage・
// Equipped・Field・Stowed と排他。Owner は装着先のキューブ。装着関係を保存し、実効 stat は導出する。
// Slot は装着スロット番号。装備と同様に固定し、外しても他のスロットは繰り上がらない。
type LocationInstalled struct {
	Owner ecs.Entity
	Slot  int
}

// Direction はタイルベース移動の方向
type Direction int

const (
	// DirectionNone は移動なし（待機）
	DirectionNone Direction = iota
	// DirectionUp は上方向
	DirectionUp
	// DirectionDown は下方向
	DirectionDown
	// DirectionLeft は左方向
	DirectionLeft
	// DirectionRight は右方向
	DirectionRight
	// DirectionUpLeft は左上方向
	DirectionUpLeft
	// DirectionUpRight は右上方向
	DirectionUpRight
	// DirectionDownLeft は左下方向
	DirectionDownLeft
	// DirectionDownRight は右下方向
	DirectionDownRight
)

// GetDelta は方向から移動量をタイル座標の差分として取得する。各成分は -1/0/1
func (d Direction) GetDelta() plane.Coord[consts.Tile] {
	switch d {
	case DirectionUp:
		return plane.Coord[consts.Tile]{X: 0, Y: -1}
	case DirectionDown:
		return plane.Coord[consts.Tile]{X: 0, Y: 1}
	case DirectionLeft:
		return plane.Coord[consts.Tile]{X: -1, Y: 0}
	case DirectionRight:
		return plane.Coord[consts.Tile]{X: 1, Y: 0}
	case DirectionUpLeft:
		return plane.Coord[consts.Tile]{X: -1, Y: -1}
	case DirectionUpRight:
		return plane.Coord[consts.Tile]{X: 1, Y: -1}
	case DirectionDownLeft:
		return plane.Coord[consts.Tile]{X: -1, Y: 1}
	case DirectionDownRight:
		return plane.Coord[consts.Tile]{X: 1, Y: 1}
	default:
		return plane.Coord[consts.Tile]{X: 0, Y: 0}
	}
}
