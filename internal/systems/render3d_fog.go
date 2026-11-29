package systems

import (
	"fmt"
	"math"
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kijimaD/ruins/assets"
	"github.com/kijimaD/ruins/internal/render3d"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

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
