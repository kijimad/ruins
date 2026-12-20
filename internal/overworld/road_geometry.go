package overworld

import (
	"cmp"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// 道のチャンクの中の道の形。道がどのチャンクを通りどの縁へ抜けるかは計画区間の計画 road_plan.go が決め、ここは出入り口から
// チャンクの中に描く道の辺を作る。舗装 road.go と散布の回避 scatter.go が同じ辺を使う。

// roadOrient は道の一辺の向き。実体は文字列で、%v やテスト失敗の出力に種別名が出る。
type roadOrient string

const (
	orientHorizontal roadOrient = "horizontal" // 行を固定して列方向へ伸びる
	orientVertical   roadOrient = "vertical"   // 列を固定して行方向へ伸びる
)

// roadSeg は道の一辺。座標は絶対タイルで、fixed は道の中心線。
type roadSeg struct {
	orient roadOrient
	fixed  consts.Tile // orient=horizontal なら固定する Y、vertical なら固定する X
	lo, hi consts.Tile // 可変軸の範囲。lo<=hi で端点を含む
}

// span は lo と hi を小さい順に並べた辺を作る
func span(orient roadOrient, fixed, a, b consts.Tile) roadSeg {
	return roadSeg{orient: orient, fixed: fixed, lo: min(a, b), hi: max(a, b)}
}

// roadDirToward は c から隣のチャンク n への方角を返す
func roadDirToward(c, n plane.Coord[consts.Chunk]) RoadDir {
	switch {
	case n.Y < c.Y:
		return RoadN
	case n.Y > c.Y:
		return RoadS
	case n.X > c.X:
		return RoadE
	default:
		return RoadW
	}
}

// lanedPort は縁に沿った位置を決めた出入り口。at はチャンクの中の座標で、width は出入り口から入る道の幅
type lanedPort struct {
	dir   RoadDir
	at    consts.Tile
	width int
}

// classedSegs は道のチャンクの、1つの種類の道の辺と描き方
type classedSegs struct {
	spec roadSpec
	segs []roadSeg
}

// roadSegsAt は c が道のチャンクなら、出入り口を道の種類ごとに分けて道の辺にする。幅の広い道を先に、同じ幅なら raw の行の順に並べる。
// 道は土のマスだけを置き換えるので、先に敷いた広い道の上には狭い道が敷かれず、交差点は広い道のまま残る
func roadSegsAt(raws rawschema.Raws, runSeed uint64, c plane.Coord[consts.Chunk], cols, spawnRow consts.Chunk, chunkW, chunkH consts.Tile, wa gc.WideAreaParams) ([]classedSegs, bool, error) {
	ports, ok := roadAt(raws, runSeed, c, cols, spawnRow, wa)
	if !ok {
		return nil, false, nil
	}
	var roads []int
	for _, p := range ports {
		if i, ok := roadIndex(raws, p.road); ok && !slices.Contains(roads, i) {
			roads = append(roads, i)
		}
	}
	slices.SortFunc(roads, func(a, b int) int {
		return cmp.Or(cmp.Compare((*raws.Roads)[b].Width, (*raws.Roads)[a].Width), cmp.Compare(a, b))
	})
	laned := make([]lanedPort, len(ports))
	for j, p := range ports {
		size := chunkW
		if p.dir == RoadW || p.dir == RoadE {
			size = chunkH
		}
		at := size / 2
		switch p.lane {
		case laneCenter:
		case laneGate:
			// 門は区域の西の通りの帯に開く
			at = urbanStreetW / 2
		case laneEntrance:
			l, err := settlementLayoutAt(raws, runSeed, c.Add(stepOf(p.dir)), cols, spawnRow, chunkW, chunkH, wa)
			if err != nil {
				return nil, false, err
			}
			at = l.entrance
		}
		laned[j] = lanedPort{dir: p.dir, at: at, width: roadWidth(raws, p.road)}
	}
	// 種類の違う道も同じ点で折れるので、狭い道が広い道の折れる所から離れない
	hub := roadHub(laned, chunkW, chunkH)
	var out []classedSegs
	for _, i := range roads {
		id := (*raws.Roads)[i].Id
		spec, _ := roadSpecOf(raws, id)
		var class []lanedPort
		for j, p := range ports {
			if p.road == id {
				class = append(class, laned[j])
			}
		}
		if len(class) > 0 {
			out = append(out, classedSegs{spec: spec, segs: roadChunkSegs(c, class, hub, int(spec.width), chunkW, chunkH)})
		}
	}
	return out, true, nil
}

// roadHub は道のチャンクの出入り口 ports が折れる点を、チャンクの中の座標で返す。列は、南北の出入り口のうち一番幅の広い道の
// 出入り口が1つの列だけならその列、ほかは中心の列にする。行も東西の出入り口で同じに決める。門の列に寄せた出入り口へ折れる道が、
// 中心まで行って戻る切れ端を残さない。狭い道は広い道の折れる点から自分の列まで寄る。
// 折れる点に置く一番広い道の四角がチャンクの縁からはみ出さないよう、点は縁から半幅より内へ寄せる。道の幅はチャンクの1辺より狭い前提で、
// 広いと寄せる先が縁の外になる
func roadHub(ports []lanedPort, chunkW, chunkH consts.Tile) plane.Coord[consts.Tile] {
	widestAll := 0
	for _, p := range ports {
		widestAll = max(widestAll, p.width)
	}
	wd := consts.Tile(widestAll)
	at := func(dirs RoadDir, size consts.Tile) consts.Tile {
		widest := 0
		for _, p := range ports {
			if p.dir&dirs != 0 {
				widest = max(widest, p.width)
			}
		}
		var seen []consts.Tile
		for _, p := range ports {
			if p.dir&dirs != 0 && p.width == widest && !slices.Contains(seen, p.at) {
				seen = append(seen, p.at)
			}
		}
		v := size / 2
		if len(seen) == 1 {
			v = seen[0]
		}
		return min(max(v, wd/2), size-(wd-wd/2))
	}
	return plane.Coord[consts.Tile]{X: at(RoadN|RoadS, chunkW), Y: at(RoadW|RoadE, chunkH)}
}

// roadChunkSegs は道のチャンク c の中に描く道の辺を、絶対タイル座標で返す。各出入り口の位置から縁に垂直に、チャンクの中の折れる点 hub の
// 行か列まで進み、折れる点まで折れる。各辺は折れる点にある幅 width の四角まで含めるので、折れる所や交わる所が欠けない。
// 出入り口の辺は隣のチャンクへ続くので、縁の外へ1マス延ばす。交わりの四角から隣へ道が続くと分かり、延ばしたマスは描くときに外す
func roadChunkSegs(c plane.Coord[consts.Chunk], ports []lanedPort, hub plane.Coord[consts.Tile], width int, chunkW, chunkH consts.Tile) []roadSeg {
	wd := consts.Tile(width)
	lo, hi := wd/2, wd-wd/2-1
	x0, y0 := c.X.Tiles(chunkW), c.Y.Tiles(chunkH)
	hx, hy := x0+hub.X, y0+hub.Y
	var segs []roadSeg
	for _, p := range ports {
		switch p.dir {
		case RoadN, RoadS:
			x := x0 + p.at
			if p.dir == RoadN {
				segs = append(segs, span(orientVertical, x, y0-1, hy+hi))
			} else {
				segs = append(segs, span(orientVertical, x, hy-lo, y0+chunkH))
			}
			if x != hx {
				segs = append(segs, span(orientHorizontal, hy, min(x, hx)-lo, max(x, hx)+hi))
			}
		case RoadW, RoadE:
			y := y0 + p.at
			if p.dir == RoadW {
				segs = append(segs, span(orientHorizontal, y, x0-1, hx+hi))
			} else {
				segs = append(segs, span(orientHorizontal, y, hx-lo, x0+chunkW))
			}
			if y != hy {
				segs = append(segs, span(orientVertical, hx, min(y, hy)-lo, max(y, hy)+hi))
			}
		}
	}
	return segs
}

// portDirs は出入り口の方角を集める
func portDirs(ports []roadPort) RoadDir {
	var d RoadDir
	for _, p := range ports {
		d |= p.dir
	}
	return d
}
