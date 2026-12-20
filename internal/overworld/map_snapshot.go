package overworld

import (
	"fmt"
	"maps"
	"slices"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// 地上の地図の生成の途中経過。マップ生成の PlannerChain が段階ごとに MetaPlan の写しを取るのと同じく、地上の地図の生成の
// 段階を終えるたびに、その時点の地図の写しを記録係 mapRecorder に残す。段階は記録係の place か snapshot を呼ぶだけで
// 途中経過に加わり、MapSnapshots が写しを俯瞰図と同じ描画モデルにして返す

// mapRecorder は地上の地図の生成の段階ごとの写しを残す記録係。nil の記録係は何も残さず、写しの名前も作らないので、本番の生成は
// nil を渡す。ゼロ値のまま使える
type mapRecorder struct {
	// placed はここまでの段階で置いたチャンクの種類。写しは置いた種類のチャンクだけを描く
	placed    map[chunkType]bool
	snapshots []mapSnapshot
}

// mapSnapshot は地上の地図の生成の1段階を終えた時点の写し
type mapSnapshot struct {
	label    string
	placed   map[chunkType]bool
	roads    map[plane.Coord[consts.Chunk]][]roadPort
	reserved map[plane.Coord[consts.Chunk]]bool
}

// place はチャンクの種類 kind を置いた段階として、label の名前で写しを残す
func (r *mapRecorder) place(label string, plan *roadPlan, kind chunkType) {
	if r == nil {
		return
	}
	if r.placed == nil {
		r.placed = map[chunkType]bool{}
	}
	r.placed[kind] = true
	r.snapshot(label, plan)
}

// road は経路を step 本目まで足した段階として写しを残す
func (r *mapRecorder) road(step int, plan *roadPlan) {
	if r == nil {
		return
	}
	r.snapshot(fmt.Sprintf("road %d", step), plan)
}

// snapshot は今の地図の写しを label の名前で残す
func (r *mapRecorder) snapshot(label string, plan *roadPlan) {
	if r == nil {
		return
	}
	roads := make(map[plane.Coord[consts.Chunk]][]roadPort, len(plan.roads))
	for c, ports := range plan.roads {
		roads[c] = slices.Clone(ports)
	}
	r.snapshots = append(r.snapshots, mapSnapshot{
		label:    label,
		placed:   maps.Clone(r.placed),
		roads:    roads,
		reserved: maps.Clone(plan.reserved),
	})
}

// MapSnapshot は地上の地図の生成の途中の1段階を、俯瞰図と同じ描画モデルで表す
type MapSnapshot struct {
	Label string
	View  MacroView
}

// MapSnapshots は行 y を持つ計画区間の地上の地図を記録しながら作り直し、段階ごとの写しを北から南への俯瞰図にして返す。
// 段階は墜落現場、区域、行き先の予約、道を1本ずつ、集落、点在ランドマークの順に並ぶ。チャンクの種類は完成した地図から判定し、
// 段階の写しで、その段階までに置いた所だけを見せる。予約は集落を置くまで見せるので、最後の段階は俯瞰図と同じになる。
// 写しが持つのは置いた種類と道と予約だけなので、後の段階が前の段階の置いた所を書き換えると、写しは途中の状態を表さない
func MapSnapshots(raws rawschema.Raws, runSeed uint64, y, cols, spawnRow consts.Chunk, wa gc.WideAreaParams) []MapSnapshot {
	network, ok := roadNetworkOf(raws)
	if !ok {
		return nil
	}
	rows := consts.Chunk(network.SpanRows)
	k := plane.FloorDiv(y, rows)
	rec := &mapRecorder{}
	plan := planSpan(raws, runSeed, network, k, cols, spawnRow, rec, wa)
	rec.place("landmarks", plan, chunkLandmark)

	// finished は完成した地図のチャンクの種類と記号。段階の写しはこのうち見せる所を選ぶだけ
	type finished struct {
		kind  chunkType
		glyph rune
	}
	cat := zoneCatalogFrom(raws)
	done := make([][]finished, rows)
	for cy := range rows {
		done[cy] = make([]finished, cols)
		for x := range cols {
			c := plane.Coord[consts.Chunk]{X: x, Y: k*rows + cy}
			done[cy][x] = finished{kind: chunkTypeAt(raws, runSeed, c, cols, spawnRow, wa), glyph: chunkPlace(raws, cat, runSeed, c, cols, spawnRow, wa)}
		}
	}

	colorOf := glyphColorMap(raws)
	wasteland := chunkGlyph(raws, rawschema.GlyphChunkWasteland)
	out := make([]MapSnapshot, 0, len(rec.snapshots))
	for _, s := range rec.snapshots {
		cells := make([][]MacroCell, rows)
		for cy := range rows {
			cells[cy] = make([]MacroCell, cols)
			for x := range cols {
				c := plane.Coord[consts.Chunk]{X: x, Y: k*rows + cy}
				f := done[cy][x]
				glyph := wasteland
				switch {
				// 下地の地形は道と区域より先に決まるので、どの段階の写しにも出す
				case f.kind == chunkWasteland:
					glyph = f.glyph
				case f.kind != chunkRoad && s.placed[f.kind]:
					glyph = f.glyph
				case s.reserved[c] && s.roads[c] == nil && !s.placed[chunkSettlement]:
					glyph = reservedGlyph
				}
				col, hasCol := colorOf[glyph]
				cells[cy][x] = MacroCell{Glyph: glyph, Color: col, HasColor: hasCol, Discovered: true, Road: portDirs(s.roads[c])}
			}
		}
		out = append(out, MapSnapshot{Label: s.label, View: MacroView{Cells: cells}})
	}
	return out
}

// reservedGlyph は途中経過の俯瞰図で、行き先の前に予約したチャンクを示す記号
const reservedGlyph = '+'
