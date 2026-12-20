package overworld

import (
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
)

// NestMarks は帯の中の壊れていない巣を、俯瞰図に出す印へ詰め替えて返す
func NestMarks(world w.World) []NestMark {
	nests := query.Nests(world)
	out := make([]NestMark, 0, len(nests))
	for _, n := range nests {
		out = append(out, NestMark{Tile: n.Tile, Facility: n.Facility})
	}
	return out
}
