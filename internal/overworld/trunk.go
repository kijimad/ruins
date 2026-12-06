package overworld

import (
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// 幹線は帯を南から北まで途切れずに貫く道。区域や集落より先に、seed と行だけから決まる。区域は幹線の脇に置き、
// 集落と墜落現場は、行が指す道で網につなぐ

// trunkSalt は幹線の節の列を引く種に混ぜる値
const trunkSalt uint64 = 0x5bd1e9955bd1e995

// trunkKnotRows は幹線の節の間隔。チャンクの行数。節の間は列を補間し、ゆるく曲がる。区域は高さの中で幹線が通る列の範囲を丸ごと避けるので、
// 節の間隔が区域の高さより十分長く、区域の高さの中で幹線が大きく曲がらないことを前提にする
const trunkKnotRows consts.Chunk = 6

// trunkColumns は幹線が通ってよい列の範囲を返す。墜落現場の置かれる真ん中の列 cols/2 より西に寄せ、
// 幹線が墜落現場を通らないようにする。区域は幹線の東に置くので、東に広い場所を残す。列が足りなければ ok=false
func trunkColumns(cols consts.Chunk) (lo, hi consts.Chunk, ok bool) {
	hi = cols/2 - 1
	if hi < 0 {
		return 0, 0, false
	}
	return min(1, hi), hi, true
}

// trunkKnot は節 k の列を返す
func trunkKnot(runSeed uint64, k, cols consts.Chunk) consts.Chunk {
	lo, hi, _ := trunkColumns(cols)
	return lo + consts.Chunk(consts.Mix2D(runSeed^trunkSalt, k, 0)%uint64(hi-lo+1))
}

// trunkX は行 y で幹線が北の縁を越える列を返す。前後の節の列を、行の位置で線形に補間して丸める。
// 列が足りず幹線を引けなければ ok=false
func trunkX(runSeed uint64, y, cols consts.Chunk) (consts.Chunk, bool) {
	if _, _, ok := trunkColumns(cols); !ok {
		return 0, false
	}
	k := consts.FloorDiv(y, trunkKnotRows)
	a, b := trunkKnot(runSeed, k, cols), trunkKnot(runSeed, k+1, cols)
	t := y - k*trunkKnotRows
	// 四捨五入を整数で行う。2倍して足してから割ると、端数がちょうど半分のときに切り上がる
	return a + consts.FloorDiv(2*(b-a)*t+trunkKnotRows, 2*trunkKnotRows), true
}

// trunkSpan は行 y で幹線が通る列の範囲を返す。幹線は南の縁を行 y+1 の北の列で越え、行の中で東西へ進み、北の縁を行 y の列で越える
func trunkSpan(runSeed uint64, y, cols consts.Chunk) (lo, hi consts.Chunk, ok bool) {
	north, ok := trunkX(runSeed, y, cols)
	if !ok {
		return 0, 0, false
	}
	south, _ := trunkX(runSeed, y+1, cols)
	return min(north, south), max(north, south), true
}

// trunkPorts は幹線がチャンク c を通るなら、道の種類 road の c の出入り口を返す。南の縁から入り、東西に曲がって、北の縁から出る
func trunkPorts(runSeed uint64, c consts.Coord[consts.Chunk], cols consts.Chunk, road rawschema.EntityID) ([]roadPort, bool) {
	north, ok := trunkX(runSeed, c.Y, cols)
	if !ok {
		return nil, false
	}
	south, _ := trunkX(runSeed, c.Y+1, cols)
	if c.X < min(north, south) || c.X > max(north, south) {
		return nil, false
	}
	var ports []roadPort
	if c.X == north {
		ports = append(ports, roadPort{dir: RoadN, road: road})
	}
	if c.X == south {
		ports = append(ports, roadPort{dir: RoadS, road: road})
	}
	if c.X > min(north, south) {
		ports = append(ports, roadPort{dir: RoadW, road: road})
	}
	if c.X < max(north, south) {
		ports = append(ports, roadPort{dir: RoadE, road: road})
	}
	return ports, true
}
