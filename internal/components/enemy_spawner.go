package components

import (
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// EnemySpawner は巣のスポナー。Radius の中に敵を足し、NextRaid に Radius の中の巣の敵を襲撃に出す
type EnemySpawner struct {
	// EnemyTable は湧かせる敵を引く raw の敵の表の id
	EnemyTable rawschema.EnemyTableId
	// Facility は巣として建てる施設の id。俯瞰図にはこの施設の記号を出す
	Facility rawschema.FacilityId
	// Radius はスポナーを中心とする巣の範囲のチェビシェフ距離
	Radius consts.Tile
	// NextSpawn は次に敵を足す経過ターン
	NextSpawn consts.Turn
	// NextRaid は次に襲撃に来る経過ターン
	NextRaid consts.Turn
}
