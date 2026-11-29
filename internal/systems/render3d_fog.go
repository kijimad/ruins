package systems

import (
	"fmt"
	"math"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/assets"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/render3d"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// fogWallSegments は霧の筒を何枚の縦長の板で囲むか。描画は四角形の奥行き順なので、細かく分けて前後の誤りを小さくする
const fogWallSegments = 96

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

// fogShader は記憶のマスをセピアに染め、頂点ごとの霧の濃さで色を霧の色へ寄せるシェーダを返す。
var fogShader = sync.OnceValues(func() (*ebiten.Shader, error) {
	src, err := assets.FS.ReadFile("file/shaders/fog.kage")
	if err != nil {
		return nil, fmt.Errorf("read fog shader: %w", err)
	}
	return ebiten.NewShader(src)
})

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
	tile, err := render3d.PlayerTile(world)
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
func (f sceneFog) amount(p render3d.Vec) float64 {
	if !f.enabled {
		return 0
	}
	return smoothstep(f.start, f.end, math.Hypot(p.X-f.cx, p.Z-f.cz))
}

// collectBank は霧の端に霧の床の輪と、上の開いた霧の筒を積む。地面の端の霧から立ち上がり、視界の外の背景を下から隠す。
// 視界が霧の端まで届く方向にだけ積む。板ごとに霧の端の1マス内側のマスが見えているかを seen で確かめ、壁の陰や地図の外には立てない。
// 見えるマスは中心が視界の半径以内なので、遮る物が無ければそのマスは必ず見えている。
// 床の輪と筒は筒の根元の奥行きで並べ、その内側の物を必ず後に描く。筒は内側の面がカメラを向く板だけを積む。吹雪で筒が狭まりカメラが筒の外に出ても、手前の板が場面を隠さない
func (f sceneFog) collectBank(quads []r3quad, projector render3d.Projector, seen func(consts.Coord[consts.Tile]) bool) []r3quad {
	if !f.enabled {
		return quads
	}
	at := func(i int, radius, y float64) render3d.Vec {
		a := 2 * math.Pi * float64(i) / fogWallSegments
		return render3d.At(f.cx+radius*math.Cos(a), y, f.cz+radius*math.Sin(a))
	}
	inner, outer := f.end-fogFloorInset, f.end+fogWallOutset
	for i := range fogWallSegments {
		mid := render3d.Scale(render3d.Add(at(i, inner, 0), at(i+1, inner, 0)), 0.5)
		if !seen(consts.Coord[consts.Tile]{X: consts.Tile(math.Floor(mid.X)), Y: consts.Tile(math.Floor(mid.Z))}) {
			continue
		}
		quads = append(quads, r3quad{
			p:         [4]render3d.Vec{at(i, inner, 0), at(i+1, inner, 0), at(i+1, outer, 0), at(i, outer, 0)},
			atlas:     whitePixel(),
			col:       f.color,
			alpha:     opaque,
			keyAtEdge: true,
		})
		p := [4]render3d.Vec{at(i, outer, fogWallHeight), at(i+1, outer, fogWallHeight), at(i+1, outer, 0), at(i, outer, 0)}
		if !projector.FacesCamera(p) {
			continue
		}
		quads = append(quads, r3quad{
			p:         p,
			atlas:     whitePixel(),
			col:       f.color,
			alpha:     [4]float64{0, 0, 1, 1},
			keyAtEdge: true,
		})
	}
	return quads
}
