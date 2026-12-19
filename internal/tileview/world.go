package tileview

import (
	"errors"
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// ErrNoPlayerCamera はプレイヤーのカメラが無いときに返す
var ErrNoPlayerCamera = errors.New("player camera not found")

// WorldProjector は画面寸法とプレイヤーの立つタイルを world から読み、平行投影を組む。
// プレイヤーが無ければ投影は組めないので error を返す
func WorldProjector(world w.World) (Projector, error) {
	sw, sh := world.Resources.GetScreenDimensions()
	tile, err := PlayerTile(world)
	if err != nil {
		return Projector{}, err
	}
	return NewProjector(tile, sw, sh), nil
}

// WorldPerspectiveProjector は world の状態から透視投影を組む。画面寸法もカメラ姿勢も world から読み、呼び出し側に取らせない。
//
// ダンジョン描画はプレイヤーの存在を前提とする。カメラやプレイヤーが無ければ投影は組めないので、
// error を返して呼び出し側の描画をやめさせる。
func WorldPerspectiveProjector(world w.World) (PerspectiveProjector, error) {
	sw, sh := world.Resources.GetScreenDimensions()
	camera := query.GetPlayerCamera(world)
	if camera == nil {
		return PerspectiveProjector{}, ErrNoPlayerCamera
	}
	tile, err := PlayerTile(world)
	if err != nil {
		return PerspectiveProjector{}, err
	}
	return NewPerspectiveProjector(*camera, tile, sw, sh), nil
}

// PlayerTile はプレイヤーの立つタイルを返す。投影の注視点と、描画範囲を絞るカリングの中心が
// 同じ位置を指すようにする。プレイヤーや位置が無ければ error を返す。
func PlayerTile(world w.World) (plane.Coord[consts.Tile], error) {
	pe, err := query.GetPlayerEntity(world)
	if err != nil {
		return plane.Coord[consts.Tile]{}, err
	}
	if !world.Components.GridElement.Has(pe) {
		return plane.Coord[consts.Tile]{}, fmt.Errorf("player has no GridElement")
	}
	return world.Components.GridElement.Get(pe).Coord, nil
}

// IsBoxTile はそのタイルが高さのある箱として描かれるかを返す。
//
// 箱になるのは、描画の段が高さのあるもの taller のタイルだけである。扉やキューブは通行を
// 塞ぐが箱にはならないので、通れるかで代わりに判定してはいけない。全てのエンティティでなく
// 箱のタイルだけを走査する。
//
// 内部でエンティティ検索のクエリを開くので、クエリ反復中には呼ばない。呼び出し元は Draw の
// カーソル描画で、その時点でアクティブなクエリは無い。
func IsBoxTile(world w.World, c plane.Coord[consts.Tile]) bool {
	q := query.ActiveFilter2[gc.GridElement, gc.SpriteRender](world).With(ecs.C[gc.Tile]()).Query()
	for q.Next() {
		if IsBoxTileEntity(world, q.Entity()) && world.Components.GridElement.Get(q.Entity()).Coord == c {
			q.Close()
			return true
		}
	}
	return false
}

// IsBoxTileEntity は箱として描かれるタイルの述語。壁の集合を組む側と、タイルを指す側が
// 同じ判定を通ることで、どのタイルが箱かの認識が2箇所に分かれない。
// Has を見るだけでクエリを開かないので、BoxTileSet のクエリ反復中から呼んでも安全。
// 座標からエンティティを引く IsBoxTile とはこの点が異なる。
func IsBoxTileEntity(world w.World, e ecs.Entity) bool {
	return world.Components.Tile.Has(e) && world.Components.SpriteRender.Has(e) &&
		world.Components.SpriteRender.Get(e).Depth == rawschema.SpriteDepthTaller
}

// BoxTileSet は箱として描かれるタイルの集合を組む。壁の側面を隣と突き合わせて省くのに使う
func BoxTileSet(world w.World) map[plane.Coord[consts.Tile]]bool {
	walls := map[plane.Coord[consts.Tile]]bool{}
	wallQ := query.ActiveFilter2[gc.GridElement, gc.SpriteRender](world).With(ecs.C[gc.Tile]()).Query()
	for wallQ.Next() {
		if IsBoxTileEntity(world, wallQ.Entity()) {
			walls[world.Components.GridElement.Get(wallQ.Entity()).Coord] = true
		}
	}
	return walls
}

// TileTopHeight はタイル上面の高さを返す。壁は箱として描かれるので天面、床は地面になる。
// タイルを指すカーソルはこの高さへ描く。壁タイルを地面の高さで描くと箱に埋もれて見えなくなる。
func TileTopHeight(world w.World, c plane.Coord[consts.Tile]) float64 {
	if IsBoxTile(world, c) {
		return WallHeight
	}
	return 0
}
