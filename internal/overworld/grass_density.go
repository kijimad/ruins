package overworld

import (
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
)

// 草の茂みの濃淡を決める定数
const (
	// grassPatchCell は茂みの大きさを決める格子の間隔。ノイズの値をこの間隔の格子点に置き、間を補間する
	grassPatchCell consts.Tile = 8
	// grassNoiseChannel は茂みのノイズを他の抽選と無相関にするハッシュチャネル
	grassNoiseChannel uint64 = 0x67726173735f6e7a // "grass_nz"
)

// grassPatchFactor は絶対タイル座標 p の草の密度倍率を返す。値ノイズ n の 3n² で、平均はおよそ0.9
func grassPatchFactor(seed uint64, p plane.Coord[consts.Tile]) float64 {
	n := plane.ValueNoise(seed, p, grassPatchCell)
	return 3 * n * n
}

// placesGrass は絶対タイル座標 p に草を置くかを、密度 density と茂みの倍率から決める
func placesGrass(seed uint64, density float64, p plane.Coord[consts.Tile]) bool {
	return random.HashRoll(random.Mix2D(seed, p.X, p.Y)).Float64() < density*grassPatchFactor(seed^grassNoiseChannel, p)
}
