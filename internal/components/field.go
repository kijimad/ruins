package components

import (
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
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
func (r *Rect) Center() (x, y consts.Tile) {
	return (r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2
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

// Vehicle は乗り物であることを示す。位置は車体の1マスで、車体のマスは乗り物の行の形を Facing へ回して位置へずらしたもの。
// 燃料タンクは EnergyStore で持ち、持たない乗り物は燃料を使わない。
// 乗り物は、Deployed を持つ停めた状態か、持たない運転している状態のどちらかにある。
type Vehicle struct {
	// Facing は車体の前の向き。東西南北のどれかで、ゼロなら北
	Facing plane.Coord[consts.Tile]
}

// Deployed は乗り物が停めてあることを示す。無い乗り物は、プレイヤーが車体のマスに立って運転している
type Deployed struct{}

// VehicleModule は乗り物に装着するモジュールの性能。値は導出でなくアイテム固有なので spawn 時に raw から
// 設定して保持し、実効範囲は装着関係から読み取り時に導く。
type VehicleModule struct {
	FuelCapacityBonus consts.Heat // 燃料タンクの容量の伸び幅
}

// Deployable は乗り物の車体のマスに付ける部品であることを表す。車輪も座席も収納も灯りも同じ部品で、設備の効果は付けた実体が
// 持つコンポーネントに内在する。付けても実体を削除せずロケーションを移すだけ。付け外しは設備画面からのみ行い、
// フィールドで歩いて拾えないよう拾得から除外する。同じマスでは Location ごとに1つまで付く。Provides は付いていると乗り物が
// 持つ働きで、乗り物の行の drive が数を求める。Mount は外すのにも付けるのにも要る物。Weld は耐久を満たすのに要る物で、
// nil なら溶接で直せない。耐久は Charge に持つ
type Deployable struct {
	Location rawschema.PartLocation
	Provides []rawschema.PartRoleId
	Mount    Requirements
	Weld     *Requirements
}

// LocationInstalled は乗り物に装着したモジュールであることを示すロケーション。Backpack・Storage・
// Equipped・Field・Stowed と排他。Owner は装着先の乗り物。装着関係を保存し、実効 stat は導出する。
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
