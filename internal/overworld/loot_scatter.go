package overworld

import (
	"fmt"
	"math"
	"math/rand/v2"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
	"github.com/kijimaD/ruins/internal/raw"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
)

// 屋外の散布 loot は開けた地形へ拾える物をごくまばらに撒く。建物内の役割別 loot と違い、屋外は屑物だけを
// 置く。屋外に武器・防具・回復薬や錬金素材のような価値ある品を撒くと拾い放題になりバランスを壊し、原野に
// 装備が落ちている絵面も不自然なので、無価値な item group からだけ引く。道沿いは人の営みの残りの紙屑、奥地は
// 打ち捨てられた廃材やくず鉄。密度も低くして原野を埋め尽くさない。土系の地面かつ非占有のタイルにだけ置く。

// outdoorLootItemChannel はアイテム抽選を座標選択と無相関にするハッシュチャネル。scatterTiles のタイル選択
// seed と別チャネルにし、どのタイルに何が出るかの相関を切る。scatter.go の grass/weed チャネルと同じ考え方。
const outdoorLootItemChannel uint64 = 0x6c6f6f745f69746d // "loot_itm"

// outdoorLootCountChannel は置くタイルの数の端数を切り上げるかの引きを、座標選択とアイテム抽選から切り離すハッシュチャネル
const outdoorLootCountChannel uint64 = 0x6c6f6f745f636e74 // "loot_cnt"

// scatterOutdoorLoot は開けたチャンクの地表へ屑物をごく疎に撒く。候補は土系の地面かつ非占有で、accept と
// occupied は草・樹木の散布と共有して重なりを避ける。group は散布ゾーン行の lootGroup から引き、
// 抽選は建物 loot と同じ raw.SelectFromItemGroup で行い、深度は扱わない。乱数は
// 散布とは別の salt から引き、地物や建物 loot の消費順と干渉させない。同一 seed で同一結果、再訪で一致する。
func scatterOutdoorLoot(world w.World, runSeed uint64, c plane.Coord[consts.Chunk], g chunkGeom, cat scatterCatalog, accept func(plane.Coord[consts.Tile]) bool, occupied map[gc.GridElement]bool, multiplier float64) error {
	groupID := cat.LootGroup

	// タイル選択の seed とアイテム抽選の rng を別チャネルにする。同一 seed だと「どこに置くか」と「何を置くか」が
	// 相関しうるので、アイテム側は専用チャネルを XOR して無相関にする
	selSeed := random.Mix2D(runSeed^outdoorLootSalt, c.X, c.Y)
	rng := rand.New(rand.NewPCG(selSeed^outdoorLootItemChannel, outdoorLootSalt))
	for _, rel := range scatterTiles(g.chunkW, g.chunkH, accept, selSeed, outdoorLootTileCount(g.chunkW, g.chunkH, cat.LootDensity, multiplier, random.HashRoll(random.Mix64(selSeed^outdoorLootCountChannel)))) {
		draws, err := raw.SelectFromItemGroup(world.Resources.RawMaster, groupID, rng)
		if err != nil {
			return err
		}
		if len(draws) == 0 {
			continue // 屑物 group は確率が低く、何も出ないタイルが多い。そのタイルは空けておく
		}
		bl := plane.Coord[consts.Tile]{X: g.offsetX + rel.X, Y: g.offsetY + rel.Y}
		for _, d := range draws {
			if d.Name == "" {
				continue
			}
			if err := lifecycle.SpawnFieldLoot(world, d.Name, bl.X, bl.Y, d.Count, rng); err != nil {
				return fmt.Errorf("failed to place outdoor loot (%s): %w", d.Name, err)
			}
		}
		occupied[gc.GridElement{Coord: bl}] = true
	}
	return nil
}

// outdoorLootTileCount は幅 w 高さ h のチャンクに屋外の物を置くタイルの数を返す。面積と密度 density から基準の数を丸めて出し、
// 倍率 multiplier を掛けた端数は roll で切り上げるので、期待値は基準の数の multiplier 倍になる。roll はチャンクの位置から
// 導くハッシュを渡すので、チャンクの生成は位置の純関数のまま
func outdoorLootTileCount(w, h consts.Tile, density, multiplier float64, roll random.Roller) int {
	return random.Scale(roll, int(math.Round(float64(w)*float64(h)*density)), multiplier)
}
