package overworld

import (
	"strconv"
	"strings"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// RecalcAutotileInRect は矩形 [lo, hi) のタイルのオートタイルを、実エンティティの近傍から計算し直す。
// 近傍を引くため矩形の外側1マスも集めるが、書き換えるのは矩形の中だけにする。
// チャンクを作った後は、チャンクを1マス広げた矩形を渡す。地物が置き換えたタイル自身と、隣のチャンクとの継ぎ目の
// 両側がそろう。チャンクは隣を void として独立に作るので、継ぎ目は隣ができた後に計算し直すまで端の絵のまま残る。
// 隣のチャンクがまだ無い側は外側のマスにタイルが無く、何も書き換えない
func RecalcAutotileInRect(world w.World, lo, hi plane.Coord[consts.Tile]) {
	tiles := make(map[gc.GridElement]ecs.Entity)
	q := query.ActiveFilter3[gc.GridElement, gc.SpriteRender, gc.Tile](world).Query()
	for q.Next() {
		e := q.Entity()
		g := *world.Components.GridElement.Get(e)
		if g.X >= lo.X-1 && g.X <= hi.X && g.Y >= lo.Y-1 && g.Y <= hi.Y {
			tiles[g] = e
		}
	}
	idOf := func(g gc.GridElement) (string, bool) {
		e, ok := tiles[g]
		if !ok || !world.Components.RawID.Has(e) {
			return "", false
		}
		return world.Components.RawID.Get(e).ID, true
	}
	for g, e := range tiles {
		if g.X < lo.X || g.X >= hi.X || g.Y < lo.Y || g.Y >= hi.Y {
			continue
		}
		recalcTileAutotile(world, e, g, idOf)
	}
}

// recalcTileAutotile は1タイルのオートタイル SpriteKey を4近傍から再計算する。
func recalcTileAutotile(world w.World, e ecs.Entity, g gc.GridElement, idOf func(gc.GridElement) (string, bool)) {
	if !world.Components.RawID.Has(e) {
		return
	}
	self := world.Components.RawID.Get(e).ID
	sr := world.Components.SpriteRender.Get(e)
	base, ok := autotileBase(sr.SpriteKey)
	if !ok {
		return // オートタイルでないタイルはスキップする。数値サフィックスが無い void 等が該当する
	}

	// 同 id タイルとだけ接続する。表示名は色違いをまとめるので接続判定には使わない。ビット割り当ては
	// mapplanner.AutoTileBits に集約し、生成時の CalculateAutoTileIndex と継ぎ目再計算でビットがずれない
	// ようにする。
	same := func(x, y consts.Tile) bool {
		n, ok := idOf(gc.GridElement{Coord: plane.Coord[consts.Tile]{X: x, Y: y}})
		return ok && n == self
	}
	up := same(g.X, g.Y-1)
	right := same(g.X+1, g.Y)
	down := same(g.X, g.Y+1)
	left := same(g.X-1, g.Y)
	bit := int(mapplanner.AutoTileBits(up, right, down, left))
	sr.SpriteKey = base + "_" + strconv.Itoa(bit)
}

// autotileBase は "dirt_15" → ("dirt", true) を返す。サフィックスが数値でなければ false。
func autotileBase(key string) (string, bool) {
	base, suffix, found := strings.CutLast(key, "_")
	if !found {
		return "", false
	}
	if _, err := strconv.Atoi(suffix); err != nil {
		return "", false
	}
	return base, true
}
