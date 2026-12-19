package systems

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// snowLayer は1回の描画で地面に重ねる雪の層。雪の割合はその日の平均気温から決まり行ごとに同じなので、
// 行ごとに1回だけ求める
type snowLayer struct {
	// atlas は雪の絵を含む画像。nil なら雪を重ねない
	atlas *ebiten.Image
	// src は atlas の中の雪の絵の矩形
	src image.Rectangle
	// fractions は行ごとの雪の割合。行の y で引き、求めた行だけを持つ
	fractions map[consts.Tile]float64
}

// newSnowLayer は雪の層の絵を raw の雪のタイルから引く。引けなければ雪を重ねない
func newSnowLayer(world w.World) *snowLayer {
	l := &snowLayer{fractions: map[consts.Tile]float64{}}
	row, err := raw.GetTile(world.Resources.RawMaster, consts.TileNameSnow)
	if err != nil {
		return l
	}
	l.atlas, l.src, _ = spriteRect(world, &gc.SpriteRender{SpriteSheetName: row.SpriteRender.SpriteSheetName, SpriteKey: row.SpriteRender.SpriteKey})
	return l
}

// amount は地面 e に積もる雪の量を返す。通れて屋根の無い地面のときだけ正になり、タイルの解けやすさの分だけ減る
func (l *snowLayer) amount(world w.World, e ecs.Entity, c plane.Coord[consts.Tile]) float64 {
	if !world.Components.Passage.Has(e) || !world.Components.Passage.Get(e).Passable || !world.Components.TileEnvironment.Has(e) {
		return 0
	}
	env := world.Components.TileEnvironment.Get(e)
	if world.Resources.TileEnvDefs.Covered(env.Shelter) {
		return 0
	}
	f, ok := l.fractions[c.Y]
	if !ok {
		f = query.SnowFractionAt(world, c.Y)
		l.fractions[c.Y] = f
	}
	return query.SnowAmount(f, query.SnowRankAt(world, c.X, c.Y)) * float64(100-env.SnowMeltPercent) / 100
}

// add は地面 e の上に、積もる量を不透明度にした雪の絵を重ねる。雪の段で、地面より後、跡や床の模様より先に描く。
// 雪の絵は白に近く、日中の底上げで 1.0 を超えると影の色まで白に潰れるので、色味を保ったまま最大の成分を 1.0 に抑える
func (l *snowLayer) add(draws []spriteDraw, world w.World, e ecs.Entity, c plane.Coord[consts.Tile], tint [3]float64, remembered bool) []spriteDraw {
	if l.atlas == nil {
		return draws
	}
	a := l.amount(world, e, c)
	if a <= 0 {
		return draws
	}
	if m := max(tint[0], tint[1], tint[2]); m > 1 {
		tint = scaleCol(tint, 1/m)
	}
	return append(draws, spriteDraw{
		atlas: l.atlas, src: l.src, geo: fitTile(l.src, c), tint: tint, alpha: a, remembered: remembered,
		layer: drawLayerGround, depth: rawschema.SpriteDepthSnow.Rank(),
	})
}
