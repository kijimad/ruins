package query

import (
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
)

// regionAtDepth は world の帯で、起点から北へ depth チャンクの行が属するリージョンを返す。帯が無いか、リージョンの表が無ければ nil
func regionAtDepth(world w.World, depth int) *rawschema.Region {
	sb := GetSeamlessBand(world)
	if sb == nil {
		return nil
	}
	return raw.RegionsOf(world.Resources.RawMaster, sb.RunSeed).At(consts.DangerLevelForDepth(consts.Chunk(depth)))
}
