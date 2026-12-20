package overworld

import (
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/engine/random"
	mapplanner "github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/mapspawner"
	"github.com/kijimaD/ruins/internal/raw"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/stage"
	"github.com/kijimaD/ruins/internal/worldstream"
)

// NewChunkGen は Band に渡す worldstream.ChunkGen を返す。
// チャンク座標ごとに (runSeed, 座標) から決定的に、地形→地物の層の順で生成し、
// 帯ローカルの (offsetX, offsetY) へ配置する。南北は北へ無限にストリーミングし、東西は帯の列数に有界。
// cols は帯の列数で当選列の抽選に使う。
func NewChunkGen(world w.World, runSeed uint64, chunkW, chunkH consts.Tile, cols consts.Chunk, planner mapplanner.PlannerType, p GenParams) worldstream.ChunkGen {
	return func(c plane.Coord[consts.Chunk], offsetX, offsetY consts.Tile) error {
		zone, ok := raw.GetScatterZone(world.Resources.RawMaster, string(scatterZoneAt(world.Resources.RawMaster, runSeed, c, cols, spawnRowOf(world), p.WideArea.RoadsideRange)))
		if !ok {
			return fmt.Errorf("chunk (x=%d, y=%d): %w", c.X, c.Y, errScatterZoneMissing)
		}
		zoned := planner
		zoned.Ground = zone.Ground
		plan, err := mapplanner.Plan(world, chunkW, chunkH, random.Mix2D(runSeed, c.X, c.Y), zoned)
		if err != nil {
			return fmt.Errorf("failed to generate chunk (x=%d, y=%d): %w", c.X, c.Y, err)
		}
		if _, err := mapspawner.SpawnAt(world, plan, offsetX, offsetY); err != nil {
			return fmt.Errorf("failed to place chunk (x=%d, y=%d): %w", c.X, c.Y, err)
		}
		// 地形の上に地物の層を重ねる。集落などの当選判定は (runSeed, 座標) の純関数
		if err := PlaceFeatures(world, runSeed, c, cols, offsetX, offsetY, chunkW, chunkH, p); err != nil {
			return err
		}
		// 生成したチャンクのフィールドエンティティをオーバーワールドステージへ束縛する。
		// ステージをまたいで束縛するので、遺跡へ入るとき帯のエンティティをまとめて退避できる。
		// シフトで生成される新チャンクもここで束縛される。Player・既束縛は
		// Bind が自然に除外する
		stage.Bind(world, gc.NewOverworldStage())
		RecalcAutotileInRect(world, plane.Coord[consts.Tile]{X: offsetX - 1, Y: offsetY - 1}, plane.Coord[consts.Tile]{X: offsetX + chunkW + 1, Y: offsetY + chunkH + 1})
		return nil
	}
}
