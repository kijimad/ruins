package consts

import (
	"fmt"

	"github.com/kijimaD/ruins/internal/engine/plane"
)

// TileCenterToWorld はタイル座標を、そのタイル中心のワールドピクセル座標へ変換する。
// スプライトはタイル中心に合わせて配置するため中心へ半タイルぶんずらす。
func TileCenterToWorld(grid plane.Coord[Tile]) plane.Coord[WorldPixel] {
	half := TileSize / 2
	return plane.Coord[WorldPixel]{X: WorldPixel(grid.X)*TileSize + half, Y: WorldPixel(grid.Y)*TileSize + half}
}

// AbsTileY は南北の絶対タイル Y 座標。
//
// 北が上すなわち -Y で、奥へ進むほど負へ無限に伸びる絶対軸。帯ローカルの GridElement.Y とは別物で、
// GridElement.Y は常に 0..rows*chunkH の有界。絶対と局所の取り違えを Go の型で弾くための別名型。
// 帯原点はこの絶対軸で扱う。東西はストリーミングせず幅固定なので、絶対軸は Y のみで足りる。
//
// worldstream の帯ドライバも components の永続状態 SeamlessBand も同じ絶対軸を扱うため、
// 双方から import できる leaf の consts に置く。これで境界のキャストを無くせる。
type AbsTileY int

// BandOriginY は帯ローカルの0行目の絶対チャンク行を負にした northIndex と帯高 chunkH から帯の絶対原点 Y を返す。
// 帯ローカル Y=0 すなわち北端が絶対軸で指す位置。北は -Y なので northIndex ぶん負へ伸びる。
// worldstream と components の双方が同じ式を要るので、両者が import する leaf の consts を単一出典にする。
func BandOriginY(northIndex Chunk, chunkH Tile) AbsTileY {
	return AbsTileY(-int(northIndex.Tiles(chunkH)))
}

// Cardinal は地図の東西南北のどれかの向き。北は Y が減る向き。画面の上下左右と斜めを表す移動の向きとは別
type Cardinal int

// 東西南北の向き
const (
	North Cardinal = iota
	East
	South
	West
)

// Delta はその向きの隣のマスへのずれを返す
func (c Cardinal) Delta() plane.Coord[Tile] {
	switch c {
	case North:
		return plane.Coord[Tile]{X: 0, Y: -1}
	case East:
		return plane.Coord[Tile]{X: 1, Y: 0}
	case South:
		return plane.Coord[Tile]{X: 0, Y: 1}
	case West:
		return plane.Coord[Tile]{X: -1, Y: 0}
	}
	panic(fmt.Sprintf("unknown cardinal: %d", int(c)))
}
