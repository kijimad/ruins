package overworld

import (
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/dungeon"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/mapplanner"
	"github.com/kijimaD/ruins/internal/maptemplate"
	"github.com/kijimaD/ruins/internal/overworld/macroplan"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/testutil"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/mlange-42/ark/ecs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestChunkTypeAt_開始チャンクは墜落現場で区域が重ならない(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	_, _, cols, _ := dungeon.DungeonOverworld.BandShape()
	for seed := range uint64(100) {
		spawnRow := macroplan.CrashSite(seed).Y
		start := spawnChunkOf(cols, spawnRow)
		assert.Equal(t, chunkCrashSite, chunkTypeAt(raws, seed, start, cols, spawnRow, DefaultGenParams(raws).WideArea), "seed=%d", seed)
		for y := spawnRow - 20; y <= spawnRow+20; y++ {
			for x := range cols {
				r, ok := districtAt(raws, seed, plane.Coord[consts.Chunk]{X: x, Y: y}, cols, spawnRow, DefaultGenParams(raws).WideArea)
				if ok {
					assert.False(t, r.contains(start), "seed=%d 区域 %v は開始チャンクを含まない", seed, r.anchor)
				}
			}
		}
	}
}

func TestCrashSites_全ての絵は奇数の大きさでチャンクに収まる(t *testing.T) {
	t.Parallel()

	raws := testutil.InitTestWorld(t).Resources.RawMaster
	loader, err := maptemplate.FacilityTemplates()
	require.NoError(t, err)
	chunkW, chunkH, _, _ := dungeon.DungeonOverworld.BandShape()
	for _, site := range raw.PtrSlice(raws.CrashSites) {
		names := loader.FacilityChunkNames(site.Id)
		require.NotEmpty(t, names, site.Id)
		for _, name := range names {
			_, _, cells, err := loader.LoadTemplateByName(name, 1)
			require.NoError(t, err, name)
			h, wd := len(cells), len(cells[0])
			assert.Equal(t, 1, h%2, "%s の高さは真ん中のマスを持つ奇数", name)
			assert.Equal(t, 1, wd%2, "%s の幅は真ん中のマスを持つ奇数", name)
			assert.LessOrEqual(t, wd, int(chunkW), name)
			assert.LessOrEqual(t, h, int(chunkH), name)
		}
	}
}

// crashSiteGroundNames は墜落現場の地面のタイルに載る、タイル以外の名前を集める
func crashSiteGroundNames(world w.World) []string {
	ground := map[plane.Coord[consts.Tile]]bool{}
	tiles := ecs.NewFilter2[gc.GridElement, gc.Tile](world.ECS).Query()
	for tiles.Next() {
		e := tiles.Entity()
		if n := world.Components.Name.Get(e).Name; n == "Impact Crater" || n == "Scorched Ground" {
			ground[world.Components.GridElement.Get(e).Coord] = true
		}
	}
	var names []string
	// 車体の部品は乗り物の一部で、いくつが墜落現場の地面に掛かるかは置き場所で変わるので数えない
	q := ecs.NewFilter2[gc.GridElement, gc.Name](world.ECS).Without(ecs.C[gc.Tile](), ecs.C[gc.Deployable]()).Query()
	for q.Next() {
		e := q.Entity()
		if ground[world.Components.GridElement.Get(e).Coord] {
			names = append(names, string(world.Components.Name.Get(e).Name))
		}
	}
	return names
}

// cargoPodContents は貨物ポッドに入っているアイテムの名前を集める
func cargoPodContents(world w.World) []string {
	var names []string
	q := ecs.NewFilter2[gc.LocationInStorage, gc.Name](world.ECS).Query()
	for q.Next() {
		e := q.Entity()
		owner := world.Components.LocationInStorage.Get(e).Owner
		if world.Components.Name.Has(owner) && world.Components.Name.Get(owner).Name == "Cargo Pod" {
			names = append(names, string(world.Components.Name.Get(e).Name))
		}
	}
	return names
}

func TestDriver_Start_墜落現場で始まる(t *testing.T) {
	t.Parallel()

	const chunkW, chunkH consts.Tile = 30, 30
	const cols, rows consts.Chunk = 3, 3
	for _, seed := range []uint64{1, 777, 12345} {
		world := testutil.InitTestWorld(t)
		s := NewDriver(mapplanner.PlannerTypeOverworldField, dungeon.NewOverworldDefinition("オーバーワールド", 0, chunkW, chunkH, cols, rows), &NewGameParams{RunSeed: seed})
		require.NoError(t, s.Start(world))

		sb := query.GetSeamlessBand(world)
		assert.Equal(t, macroplan.CrashSite(seed).Y, sb.DepthOriginY, "seed=%d 北の深さの起点は墜落現場の行", seed)
		center := plane.Coord[consts.Tile]{X: (cols / 2).Tiles(chunkW) + chunkW/2, Y: (rows / 2).Tiles(chunkH) + chunkH/2}
		player, err := query.GetPlayerEntity(world)
		require.NoError(t, err)
		at := world.Components.GridElement.Get(player).Coord
		assert.Equal(t, center, at, "seed=%d プレイヤーは帯の真ん中のチャンクにある絵の真ん中に立つ", seed)
		assert.Equal(t, sb.DepthOriginY, sb.AbsChunkRow(at.Y), "seed=%d 帯の真ん中の行は墜落現場の行", seed)

		playerName := string(world.Components.Name.Get(player).Name)
		assert.ElementsMatch(t,
			[]string{playerName, "Wreckage", "Wreckage", "Wreckage", "Wreckage", "Cargo Pod"},
			crashSiteGroundNames(world),
			"seed=%d 墜落現場の地面には絵の置物とプレイヤーだけが載り、乗り物も散布物も戦利品も敵も載らない", seed)
		assert.ElementsMatch(t, []string{"Bandage", "Ration Bar", "Iron Knife"}, cargoPodContents(world), "seed=%d", seed)
	}
}
