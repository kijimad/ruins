package overworld

import (
	"fmt"
	"math/rand/v2"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
)

// spawnFieldLoot は item group から1山を引き、pos の床へ置く。地上なので深度は扱わない
func spawnFieldLoot(world w.World, groupID rawschema.ItemGroupId, pos plane.Coord[consts.Tile], rng *rand.Rand) error {
	draws, err := raw.SelectFromItemGroup(world.Resources.RawMaster, groupID, rng)
	if err != nil {
		return err
	}
	for _, d := range draws {
		if d.ID == "" {
			continue
		}
		if err := lifecycle.SpawnFieldLoot(world, d.ID, pos.X, pos.Y, d.Count, rng); err != nil {
			return err
		}
	}
	return nil
}

// spawnFacilityBeing は施設 fac の敵の表から危険度で1体を引き、建物の中の pos へ置く。危険度帯に該当が無ければ置かない。
func spawnFacilityBeing(world w.World, fac rawschema.FacilityId, danger consts.Danger, pos plane.Coord[consts.Tile], rng *rand.Rand) error {
	table, err := urbanEnemyTableFor(world.Resources.RawMaster, fac)
	if err != nil {
		return err
	}
	name, err := raw.SelectEnemyByWeight(table, rng, int(danger))
	if err != nil {
		return err
	}
	if name == "" {
		return nil
	}
	_, err = lifecycle.SpawnEnemy(world, pos, name)
	return err
}

// populateStorageLoot は収納家具に、パレットが書いた戦利品表 tableID から件数に倍率 multiplier を掛けた回数だけ引いて入れる。施設 fac の
// 荒らされ率に当たるか何も引けなければ、開けない置物にする。収納家具なのに表が無ければ error を返す。
func populateStorageLoot(world w.World, entity ecs.Entity, propID rawschema.PropId, tableID rawschema.ItemTableId, fac rawschema.FacilityId, multiplier float64, rng *rand.Rand) error {
	propRaw, err := raw.GetProp(world.Resources.RawMaster, propID)
	if err != nil {
		return err
	}
	if propRaw.Storage == nil {
		return nil
	}
	if tableID == "" {
		return fmt.Errorf("storage furniture %q has no loot table in the room definition", propID)
	}
	looted, err := raw.FacilityLootedChance(world.Resources.RawMaster, fac)
	if err != nil {
		return err
	}
	if rng.IntN(100) < looted {
		lifecycle.StripEmptyStorage(world, entity)
		return nil
	}
	danger := query.DangerLevelAt(world)
	if sb := query.GetSeamlessBand(world); sb != nil {
		depth := consts.NorthDepth(sb.SpawnChunkY(), sb.AbsChunkRow(world.Components.GridElement.Get(entity).Y))
		if d := query.DangerLevelForDepth(depth); d > danger {
			danger = d
		}
	}
	return lifecycle.FillStorage(world, entity, propRaw, tableID, danger, multiplier, rng)
}
