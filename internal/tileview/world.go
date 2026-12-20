package tileview

import (
	"errors"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// WorldProjector は画面寸法とプレイヤーの立つタイルを world から読み、平行投影を組む。
// 画面寸法も中心も world から読み、呼び出し側に取らせない。プレイヤーが無ければ投影は組めないので error を返す
func WorldProjector(world w.World) (Projector, error) {
	sw, sh := world.Resources.GetScreenDimensions()
	tile, err := PlayerTile(world)
	if err != nil {
		return Projector{}, err
	}
	return NewProjector(tile, sw, sh), nil
}

// PlayerTile はプレイヤーの立つタイルを返す。投影の中心と、霧の中心が同じ位置を指すようにする。
// プレイヤーや位置が無ければ error を返す。
func PlayerTile(world w.World) (plane.Coord[consts.Tile], error) {
	pe, err := query.GetPlayerEntity(world)
	if err != nil {
		return plane.Coord[consts.Tile]{}, err
	}
	if !world.Components.GridElement.Has(pe) {
		return plane.Coord[consts.Tile]{}, errors.New("player has no GridElement")
	}
	return world.Components.GridElement.Get(pe).Coord, nil
}
