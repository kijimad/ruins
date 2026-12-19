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

// fogStartRatio は視界の半径のうち霧がかかり始める割合。ここから半径の端に向けて霧が濃くなる
const fogStartRatio = 0.7

// sceneFog は視界の端の霧。霧は今見えているマスにだけかかる。まだ見ていないマスは描かないので、背景のまま残る
type sceneFog struct {
	// enabled は霧をかけるか
	enabled bool
	// color は霧の色
	color [3]float64
	// cx は距離を測る中心のタイル座標の x。プレイヤーの立つマスの中心
	cx float64
	// cy は距離を測る中心のタイル座標の y
	cy float64
	// start は霧がかかり始める中心からの距離。ここまでは霧が無い
	start float64
	// end は霧の色だけになる中心からの距離
	end float64
}

// fogOf は地上の霧を返す。霧の色は白に地上の日照と環境光の色を掛け、夜は暗くなる。地上でない場所では霧をかけない
func fogOf(world w.World) (sceneFog, error) {
	if !query.IsOnOverworld(world) {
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
		cy:      float64(tile.Y) + 0.5,
		start:   r * fogStartRatio,
		end:     r,
	}, nil
}

// amount はマス c の中心にかかる霧の濃さを 0..1 で返す
func (f sceneFog) amount(c plane.Coord[consts.Tile]) float64 {
	if !f.enabled {
		return 0
	}
	return smoothstep(f.start, f.end, f.distance(c))
}

// distance はマス c の中心からプレイヤーのマスの中心までの距離。単位はタイル
func (f sceneFog) distance(c plane.Coord[consts.Tile]) float64 {
	return math.Hypot(float64(c.X)+0.5-f.cx, float64(c.Y)+0.5-f.cy)
}

// clip は霧の端より外のマスを描かない判定にする。霧の端は視界の半径なので、外のマスは今見えることが無い。
// 外の記憶のマスを描くと、晴れた日の視界より遠くの記憶が、吹雪で狭まった霧の向こうに浮いて見える
func (f sceneFog) clip(t tintFunc) tintFunc {
	if !f.enabled {
		return t
	}
	return func(g *gc.GridElement) ([3]float64, bool, bool) {
		if f.distance(g.Coord) > f.end {
			return [3]float64{}, false, false
		}
		return t(g)
	}
}
