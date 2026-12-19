package systems

import (
	"math"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/tileview"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// fogWallSegmentWidth は霧の筒を囲む縦長の板1枚の、霧の端での幅。単位はタイル幅。
// 板ごとに視線が届くかを確かめるので、1マスより細くして、細い戸口からの視線でも見えている所にだけ立てる
const fogWallSegmentWidth = 0.75

// fogWallHeight は霧の筒の高さ。単位はタイル幅。下は霧の色で不透明、上へ行くほど透明になる
const fogWallHeight = 8.0

// fogFloorInset と fogWallOutset は霧の床の輪の内と外の半径を、霧の端から測った幅。単位はタイル幅。
// 見えるマスは四角の並びで円の縁がギザギザになり、外側にまだ見ていないマスの隙間が残る。床の輪を霧の端の1マス内側から
// 見えるマスの角が届かない外まで敷いて隙間を埋め、その外の縁に筒を立てる。筒は見えるマスより外にあり、見えている物を隠さない
const (
	fogFloorInset = 1.0
	fogWallOutset = 0.75
)

// silhouetteFogMax は立つ物にかける霧の濃さの上限。見えている敵が霧の色に消えず輪郭が残る
const silhouetteFogMax = 0.7

// fogStartRatio は視界の半径のうち霧がかかり始める割合。ここから半径の端に向けて霧が濃くなる
const fogStartRatio = 0.7

// sceneFog は視界の端の霧。プレイヤーから start までは霧が無く、end で霧の色だけになる。
// 霧は描いたマスにだけかかる。まだ見ていないマスは描かないので、背景のまま残る
type sceneFog struct {
	enabled    bool
	color      [3]float64
	cx, cz     float64
	start, end float64
}

// fogOf は地上の霧を返す。霧の色は白に地上の日照と環境光の色を掛け、夜は暗くなる。
// 視界を使わない描画と地上でない場所では霧をかけない
func (sys *Render3DSystem) fogOf(world w.World) (sceneFog, error) {
	if !sys.UseFOV || !query.IsOnOverworld(world) {
		return sceneFog{}, nil
	}
	tile, err := tileview.PlayerTile(world)
	if err != nil {
		return sceneFog{}, err
	}
	gt := query.GetGameTime(world)
	daylight := overworldDaylight(world.Resources.CalendarDefs, gt)
	r := float64(visionRadiusTiles(world))
	return sceneFog{
		enabled: true,
		color:   scaleCol(overworldAmbientColor(world.Resources.CalendarDefs, gt), daylight),
		cx:      float64(tile.X) + 0.5,
		cz:      float64(tile.Y) + 0.5,
		start:   r * fogStartRatio,
		end:     r,
	}, nil
}

// amount は点 p の霧の濃さを 0..1 で返す。高さは見ず、床の上の距離だけで決める
func (f sceneFog) amount(p tileview.Vec) float64 {
	if !f.enabled {
		return 0
	}
	return smoothstep(f.start, f.end, math.Hypot(p.X-f.cx, p.Z-f.cz))
}

// outside は c のマスの中心が霧の端より外にあるかを返す。霧の端は視界の半径なので、外のマスは今見えることが無い。
// 外の記憶のマスを描くと、霧の床の輪の上や、筒が立たない方向の黒い背景の上に浮く。地上で描く物はこれで外を落とす
func (f sceneFog) outside(c plane.Coord[consts.Tile]) bool {
	return f.enabled && math.Hypot(float64(c.X)+0.5-f.cx, float64(c.Y)+0.5-f.cz) > f.end
}

// clip は霧の端より外のマスを描かない判定にする。見えるマスは中心が視界の半径以内なので落ちない
func (f sceneFog) clip(t tintFunc) tintFunc {
	if !f.enabled {
		return t
	}
	return func(g *gc.GridElement) ([3]float64, bool, bool) {
		if f.outside(g.Coord) {
			return [3]float64{}, false, false
		}
		return t(g)
	}
}

// collectBank は霧の端に霧の床の輪と、上の開いた霧の筒を積む。地面の端の霧から立ち上がり、視界の外の背景を下から隠す。
// 視界が霧の端まで届く方向にだけ積む。板ごとに霧の端の1マス内側のマスが見えているかを seen で確かめ、壁の陰や地図の外には立てない。
// 見えるマスは中心が視界の半径以内なので、遮る物が無ければそのマスは必ず見えている。
// 床の輪と筒は場面より先に描く。半径の内側の物は霧より手前にあり、外の物は霧の濃さが1で霧と同じ色なので、前後を比べなくてよい。筒は内側の面がカメラを向く板だけを積む。吹雪で筒が狭まりカメラが筒の外に出ても、手前の板が場面を隠さない
func (f sceneFog) collectBank(quads []r3quad, projector tileview.PerspectiveProjector, seen func(plane.Coord[consts.Tile]) bool) []r3quad {
	if !f.enabled {
		return quads
	}
	segments := int(math.Ceil(2 * math.Pi * f.end / fogWallSegmentWidth))
	at := func(i int, radius, y float64) tileview.Vec {
		a := 2 * math.Pi * float64(i) / float64(segments)
		return tileview.At(f.cx+radius*math.Cos(a), y, f.cz+radius*math.Sin(a))
	}
	inner, outer := f.end-fogFloorInset, f.end+fogWallOutset
	// 床の輪を全部積んでから筒を積み、筒の半透明な部分の上に隣の床が重ならないようにする
	seenAt := make([]bool, segments)
	for i := range segments {
		mid := tileview.Scale(tileview.Add(at(i, inner, 0), at(i+1, inner, 0)), 0.5)
		seenAt[i] = seen(plane.Coord[consts.Tile]{X: consts.Tile(math.Floor(mid.X)), Y: consts.Tile(math.Floor(mid.Z))})
		if !seenAt[i] {
			continue
		}
		quads = append(quads, r3quad{
			p:     [4]tileview.Vec{at(i, inner, 0), at(i+1, inner, 0), at(i+1, outer, 0), at(i, outer, 0)},
			atlas: whitePixel(),
			col:   f.color,
			alpha: opaque,
		})
	}
	for i := range segments {
		p := [4]tileview.Vec{at(i, outer, fogWallHeight), at(i+1, outer, fogWallHeight), at(i+1, outer, 0), at(i, outer, 0)}
		if !seenAt[i] || !projector.FacesCamera(p) {
			continue
		}
		quads = append(quads, r3quad{
			p:     p,
			atlas: whitePixel(),
			col:   f.color,
			alpha: [4]float64{0, 0, 1, 1},
		})
	}
	return quads
}
