// Package mapplanner の敵NPC配置プランナー
package mapplanner

import (
	"fmt"
	"log"

	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/rawschema"
	w "github.com/kijimaD/ruins/internal/world"
)

// 敵NPC配置用の定数
const (
	// 敵NPC生成関連
	maxHostileNPCFailCount = 200 // 敵NPC生成の最大失敗回数

	// クラスタ関連
	maxRoomAttempts = 50 // 部屋内の座標探索の最大試行回数
	clusterRadius   = 4  // ホットスポットクラスタの半径（タイル数）
)

// NPCSpec はNPC配置仕様を表す
type NPCSpec struct {
	plane.Coord[consts.Tile]
	Name rawschema.MemberId // NPCタイプ
}

// HostileNPCPlanner は敵NPC配置を担当するプランナー
type HostileNPCPlanner struct {
	world       w.World
	plannerType PlannerType
}

// NewHostileNPCPlanner は敵NPCプランナーを作成する
func NewHostileNPCPlanner(world w.World, plannerType PlannerType) *HostileNPCPlanner {
	return &HostileNPCPlanner{
		world:       world,
		plannerType: plannerType,
	}
}

// PlanMeta は敵NPC配置情報をMetaPlanに追加する
// 部屋がある場合は部屋ベースで同種クラスタ配置する
func (n *HostileNPCPlanner) PlanMeta(planData *MetaPlan) error {
	if planData.NPCs == nil {
		planData.NPCs = []NPCSpec{}
	}

	entries, err := resolveEnemyEntries(planData.RawMaster, n.plannerType.EnemyTableName, int(n.plannerType.Danger))
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}

	if n.plannerType.EnemyCount.Spread < 1 {
		return fmt.Errorf("%w: enemy table %s", ErrFloorCountUnset, n.plannerType.EnemyTableName)
	}
	total := n.plannerType.EnemyCount.Roll(planData.RNG)

	// 部屋がある場合は部屋ベースでクラスタ配置
	if len(planData.Rooms) > 0 {
		return n.planWithRoomCluster(planData, entries, total)
	}

	// 部屋がない場合はフォールバック
	return n.planWithRandomPosition(planData, entries, total)
}

// planWithRoomCluster は部屋を選び、同種の敵をクラスタとしてまとめて配置する
// パックサイズはSpawnEntryのPackMin/PackMaxで制御する
func (n *HostileNPCPlanner) planWithRoomCluster(planData *MetaPlan, entries []SpawnEntry, total int) error {
	placed := 0
	failCount := 0
	// 部屋ごとに割り当てられた敵種を記録する
	roomSpecies := map[int]SpawnEntry{}

	for placed < total && failCount <= maxHostileNPCFailCount {
		room, roomIdx, _ := planData.selectRoom()

		entry, decided := roomSpecies[roomIdx]
		if !decided {
			var ok bool
			entry, ok = selectSpawnEntry(entries, planData.RNG)
			if !ok {
				break
			}
			roomSpecies[roomIdx] = entry
		}

		// パックサイズはデータから取得する
		packSize := entry.PackSize(planData.RNG)
		remaining := total - placed
		if packSize > remaining {
			packSize = remaining
		}

		// パックの最初の1体を部屋内でランダムに配置する
		anchorX, anchorY, err := findPosition(planData, n.world, inRoomSelector(room, maxRoomAttempts))
		if err != nil {
			failCount++
			continue
		}
		planData.NPCs = append(planData.NPCs, NPCSpec{
			Coord: plane.Coord[consts.Tile]{X: anchorX, Y: anchorY},
			Name:  entry.Name,
		})
		placed++
		failCount = 0

		// 残りのパックメンバーはアンカーの近くに配置する
		for i := 1; i < packSize; i++ {
			tx, ty, nearErr := findPosition(planData, n.world, nearSelector(anchorX, anchorY, clusterRadius, room, maxRoomAttempts))
			if nearErr != nil {
				failCount++
				break
			}
			planData.NPCs = append(planData.NPCs, NPCSpec{
				Coord: plane.Coord[consts.Tile]{X: tx, Y: ty},
				Name:  entry.Name,
			})
			placed++
			failCount = 0
		}
	}

	if failCount > maxHostileNPCFailCount {
		log.Printf("HostileNPCPlanner: reached max attempts placing hostile NPCs. placed: %d/%d", placed, total)
	}
	return nil
}

// planWithRandomPosition は部屋がない場合のフォールバック。マップ全体からランダムに配置する
func (n *HostileNPCPlanner) planWithRandomPosition(planData *MetaPlan, entries []SpawnEntry, total int) error {
	selector := onMapSelector(maxHostileNPCFailCount)
	placed := 0

	for placed < total {
		entry, ok := selectSpawnEntry(entries, planData.RNG)
		if !ok {
			break
		}

		tx, ty, posErr := findPosition(planData, n.world, selector)
		if posErr != nil {
			log.Printf("HostileNPCPlanner: reached max attempts placing hostile NPCs. placed: %d/%d", placed, total)
			break
		}

		planData.NPCs = append(planData.NPCs, NPCSpec{
			Coord: plane.Coord[consts.Tile]{X: tx, Y: ty},
			Name:  entry.Name,
		})
		placed++
	}
	return nil
}
