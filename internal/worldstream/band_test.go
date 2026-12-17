package worldstream_test

import (
	"errors"
	"testing"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/engine/plane"
	"github.com/kijimaD/ruins/internal/testutil"
	"github.com/kijimaD/ruins/internal/world/lifecycle"
	"github.com/kijimaD/ruins/internal/world/query"
	"github.com/kijimaD/ruins/internal/worldstream"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNewBand_getterは構築時の寸法・チャンク数がそのまま各getterに反映されることを固定する。
func TestNewBand_getter(t *testing.T) {
	t.Parallel()

	b := worldstream.NewBand(60, 100, 4, 3)

	assert.Equal(t, consts.Tile(60), b.ChunkW(), "ChunkWはコンストラクタのchunkWをそのまま返す")
	assert.Equal(t, consts.Chunk(4), b.Cols(), "Colsはコンストラクタのcolsをそのまま返す")
	assert.Equal(t, consts.Chunk(3), b.Rows(), "Rowsはコンストラクタのrowsをそのまま返す")
	assert.Equal(t, consts.Tile(240), b.Width(), "Widthはcols×chunkWのタイル数")
	assert.Equal(t, consts.Tile(300), b.Height(), "Heightはrows×chunkHのタイル数")
	assert.Equal(t, consts.Chunk(0), b.NorthIndex(), "NewBandはnorthIndex=0で作る")
}

// TestNewBandAt_getterはnorthIndexを指定した復元時に、原点も連動して求まることを固定する。
func TestNewBandAt_getter(t *testing.T) {
	t.Parallel()

	b := worldstream.NewBandAt(60, 100, 1, 3, 5)

	assert.Equal(t, consts.Chunk(5), b.NorthIndex(), "NewBandAtは指定したnorthIndexで作る")
	assert.Equal(t, consts.AbsTileY(-500), b.BandOriginY(), "帯原点はnorthIndex×chunkHぶん北(負)へ伸びる")
}

func TestBand_ShouldShiftNorth(t *testing.T) {
	t.Parallel()

	b := worldstream.NewBand(60, 100, 1, 3) // 中央チャンク行は帯ローカル [100,200)

	assert.False(t, b.ShouldShiftNorth(100), "中央チャンク内では北シフトしない")
	assert.True(t, b.ShouldShiftNorth(99), "中央チャンクを北へ出たら北シフト")
}

// TestBand_ShouldShiftNorth_1行帯は発火しない は退化した rows=1 帯でシフトが発火しないことを固定する。
// centerSlot=rows/2=0 で閾値0となり、非負の帯ローカル Y は下回らない。Rows ゼロ値フォールバックでも安全。
func TestBand_InSouthRow(t *testing.T) {
	t.Parallel()
	b := worldstream.NewBand(60, 100, 1, 3) // 南端の行は帯ローカル [200,300)
	assert.False(t, b.InSouthRow(199), "南端の1つ北の行の下端は含まない")
	assert.True(t, b.InSouthRow(200), "南端の行の上端から含む")
	assert.True(t, b.InSouthRow(299), "南端の行の下端まで含む")
}

func TestBand_ShouldShiftNorth_1行帯は発火しない(t *testing.T) {
	t.Parallel()

	b := worldstream.NewBand(60, 100, 1, 1)

	assert.False(t, b.ShouldShiftNorth(0), "北端でも閾値0を下回らないので発火しない")
	assert.False(t, b.ShouldShiftNorth(50), "帯内のどこでも発火しない")
}

// TestBand_ShiftNorth は北へ1回シフトする核心動作を固定する:
// 南端破棄・リベース・ExploredTiles追従・northIndex前進・北端生成。
func TestBand_ShiftNorth(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t, testutil.WithStageLevel(gc.Level{TileWidth: 60, TileHeight: 300})) // K=3 * chunkH=100
	field := query.GetCurrentStageField(world)
	visState := query.GetVisionState(world)

	// プレイヤーは北チャンクへ踏み込んでいる（localY=90）
	player, err := lifecycle.SpawnPlayer(world, plane.Coord[consts.Tile]{X: 30, Y: 90}, "ash")
	require.NoError(t, err)
	// 南端チャンク [200,300) の敵 → 破棄される
	southEnemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 30, Y: 250}, "fireball")
	require.NoError(t, err)
	// 北チャンク [0,100) の敵 → 残ってリベースされる
	northEnemy, err := lifecycle.SpawnEnemy(world, plane.Coord[consts.Tile]{X: 30, Y: 50}, "fireball")
	require.NoError(t, err)

	// 探索済み: 中央(30,150)は生存→(30,250)へ、南寄り(30,250)は破棄ゾーンへ落ちて消える
	field.ExploredTiles = map[gc.GridElement]bool{
		{Coord: plane.Coord[consts.Tile]{X: 30, Y: 150}}: true,
		{Coord: plane.Coord[consts.Tile]{X: 30, Y: 250}}: true,
	}
	// 視界も付け替え対象（チラつき防止のためクリアでなく平行移動する）
	visState.VisibleTiles = map[gc.GridElement]bool{{Coord: plane.Coord[consts.Tile]{X: 30, Y: 150}}: true}
	// 光源キャッシュもチラつき防止のため付け替え対象。値は問わずキーの追従だけ見る
	visState.LightSourceCache = map[gc.GridElement]gc.LightInfo{{Coord: plane.Coord[consts.Tile]{X: 30, Y: 150}}: {Darkness: 0.5}}

	b := worldstream.NewBand(60, 100, 1, 3)
	require.True(t, b.ShouldShiftNorth(90), "前提: 北シフト条件を満たす")

	var gotCoord plane.Coord[consts.Chunk]
	var gotOffsetX, gotOffsetY consts.Tile
	gen := func(c plane.Coord[consts.Chunk], offsetX, offsetY consts.Tile) error {
		gotCoord = c
		gotOffsetX = offsetX
		gotOffsetY = offsetY
		// 北端に新チャンクのタイルを1枚だけ置く（マーカー）
		world.Components.GridElement.NewEntity(&gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 5, Y: offsetY + 5}})
		return nil
	}

	require.NoError(t, b.ShiftNorth(world, gen))

	// northIndex 前進・原点更新。北は -Y なので原点は負へ伸びる
	assert.Equal(t, 1, int(b.NorthIndex()), "northIndex が1つ進む")
	assert.Equal(t, consts.AbsTileY(-100), b.BandOriginY(), "帯原点が chunkH ぶん北へ")

	// 南端チャンクの敵は破棄
	assert.False(t, world.ECS.Alive(southEnemy), "南端チャンクの敵は破棄される")

	// リベース：プレイヤー 90→190（中央へ）、北敵 50→150
	assert.Equal(t, consts.Tile(190), world.Components.GridElement.Get(player).Y, "プレイヤーは中央へ引き戻される")
	assert.Equal(t, consts.Tile(150), world.Components.GridElement.Get(northEnemy).Y, "北敵もリベースされる")

	// 生成呼び出し: 北端の絶対チャンク Y=-northIndex=-1, offsetY=0。1列帯なので X=0, offsetX=0
	assert.Equal(t, plane.Coord[consts.Chunk]{X: 0, Y: -1}, gotCoord, "新チャンクの絶対座標")
	assert.Equal(t, consts.Tile(0), gotOffsetX, "1列帯の横オフセットは0")
	assert.Equal(t, consts.Tile(0), gotOffsetY, "北スラブのオフセットは0")

	// ExploredTiles 追従: (30,150)→(30,250) 生存、(30,250)→(30,350) は帯外で破棄
	assert.True(t, field.ExploredTiles[gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 30, Y: 250}}], "中央の探索済みは付け替わって残る")
	assert.False(t, field.ExploredTiles[gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 30, Y: 150}}], "元キーは残らない")
	assert.NotContains(t, field.ExploredTiles, gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 30, Y: 350}}, "帯外へリベースされた探索済みはキーごと破棄される")
	assert.Len(t, field.ExploredTiles, 1, "帯外に落ちた探索済みキーは捨てられる")

	// 視界も付け替えられる（クリアでなく平行移動。シフトフレームの暗転＝チラつきを防ぐ）
	assert.True(t, visState.VisibleTiles[gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 30, Y: 250}}], "VisibleTiles も付け替わって残る")
	assert.False(t, visState.VisibleTiles[gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 30, Y: 150}}], "元キーは残らない")

	// LightSourceCache も同じく付け替えられる。VisibleTiles と揃ってチラつきを防ぐ要のロジック
	_, lightMoved := visState.LightSourceCache[gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 30, Y: 250}}]
	assert.True(t, lightMoved, "LightSourceCache も付け替わって残る")
	assert.NotContains(t, visState.LightSourceCache, gc.GridElement{Coord: plane.Coord[consts.Tile]{X: 30, Y: 150}}, "元キーは残らない")

	// 壁配置が帯ローカル座標に対して変わったので、視界の強制再計算を要求する。
	// 立てないと VisionSystem のレイキャストキャッシュが旧壁配置の遮蔽結果を再利用し、幽霊影が出る
	assert.True(t, visState.ConsumePendingUpdate(), "シフト後は視界の強制再計算が要求される")
}

// TestBand_ShiftNorth_gen関数のエラーを伝播する は、チャンク生成が失敗したら
// ShiftNorth がそのエラーをそのまま返すことを固定する。
func TestBand_ShiftNorth_gen関数のエラーを伝播する(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t, testutil.WithStageLevel(gc.Level{TileWidth: 60, TileHeight: 300}))

	errGen := errors.New("生成失敗")
	gen := func(_ plane.Coord[consts.Chunk], _, _ consts.Tile) error {
		return errGen
	}

	b := worldstream.NewBand(60, 100, 1, 3)
	err := b.ShiftNorth(world, gen)

	require.ErrorIs(t, err, errGen, "genが返したエラーがそのまま返る")
}

// TestBand_ShiftNorth_未束縛ステージでは座標マップ追従をスキップする は、現ステージに
// StageField が束縛されていなくても panic せず、northIndex 前進とチャンク生成は続くことを固定する。
func TestBand_ShiftNorth_未束縛ステージでは座標マップ追従をスキップする(t *testing.T) {
	t.Parallel()

	world := testutil.InitTestWorld(t, testutil.WithStageLevel(gc.Level{TileWidth: 60, TileHeight: 300}))
	// 現ステージを、StageFieldが束縛されていない別ステージへ切り替える
	query.GetDungeon(world).CurrentStage = gc.NewDungeonStage("未束縛ステージ", 1)
	require.Nil(t, query.GetCurrentStageField(world), "前提: 切り替え後は現ステージのStageFieldが無い")

	genCalled := false
	gen := func(_ plane.Coord[consts.Chunk], _, _ consts.Tile) error {
		genCalled = true
		return nil
	}

	b := worldstream.NewBand(60, 100, 1, 3)
	require.NoError(t, b.ShiftNorth(world, gen))

	assert.Equal(t, consts.Chunk(1), b.NorthIndex(), "StageField不在でもnorthIndexは前進する")
	assert.True(t, genCalled, "StageField不在でも北端チャンクの生成は呼ばれる")
}
