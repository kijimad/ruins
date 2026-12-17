package balance

import (
	"regexp"
	"strings"
	"testing"

	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTargetPowerRatio_境界と補間(t *testing.T) {
	t.Parallel()
	// day1 とそれ以前は下限クランプで 2.5、day20 とそれ以降は上限クランプで 1.3。
	assert.InDelta(t, 2.5, TargetPowerRatio(1), 1e-9, "day1 は始点")
	assert.InDelta(t, 2.5, TargetPowerRatio(0), 1e-9, "day1 未満はクランプ")
	assert.InDelta(t, 1.3, TargetPowerRatio(20), 1e-9, "day20 は終点")
	assert.InDelta(t, 1.3, TargetPowerRatio(21), 1e-9, "day20 超えはクランプ")
	// 中間は線形補間。day10 は始点と終点の間に入る
	mid := TargetPowerRatio(10)
	assert.Less(t, mid, 2.5)
	assert.Greater(t, mid, 1.3)
}

func TestBaseline_行数と範囲判定(t *testing.T) {
	t.Parallel()
	master := loadTestMaster(t)
	weapon, err := LoadWeaponFromBodyAttack(master, raw.BareHands)
	require.NoError(t, err)
	rows, err := Baseline(master, BaselinePlayer, weapon, BaselineAreaTable, BaselineDays)
	require.NoError(t, err)
	require.Len(t, rows, BaselineDays)

	for _, r := range rows {
		// InRange は目標帯 中心±targetBand の内外と一致する
		want := r.PowerRatio >= r.Target-targetBand && r.PowerRatio <= r.Target+targetBand
		assert.Equal(t, want, r.InRange, "day %d の範囲判定", r.Day)
		assert.InDelta(t, TargetPowerRatio(r.Day), r.Target, 1e-9, "day %d の目標値", r.Day)
	}
}

func TestRenderBaselineMarkdown_全区画とテーブル順を含む(t *testing.T) {
	t.Parallel()
	master := loadTestMaster(t)
	md, err := RenderBaselineMarkdown(master, "ash", "bare_hands", 21)
	require.NoError(t, err)

	// 見出しと各セクションが出る
	assert.Contains(t, md, "# バランスベースライン")
	assert.Contains(t, md, "## 生存圧")
	assert.Contains(t, md, "## 感度")
	assert.Contains(t, md, "## 戦闘リスク")

	// 敵テーブルは id 昇順で並ぶ。cave < forest < ruins_area
	iCave := strings.Index(md, "(cave)")
	iForest := strings.Index(md, "(forest)")
	iRuins := strings.Index(md, "(ruins_area)")
	require.Positive(t, iCave)
	require.Positive(t, iForest)
	require.Positive(t, iRuins)
	assert.Less(t, iCave, iForest, "cave が forest より前")
	assert.Less(t, iForest, iRuins, "forest が ruins_area より前")

	// 各テーブルに day1 行が出る。難易度カーブの行は 戦力比・目標の2列がともに小数で 内/外 で終わり、
	// 3列目が整数の経済や % を持つリスクの進行表と構造で区別できる。特定の戦力比の値に依存させないため、
	// 両小数+内外で数える。表は列幅で桁揃えされるので空白数に依らず正規表現で数える。
	day1Curve := regexp.MustCompile(`\|\s+1 \|\s+1 \|\s+\d+\.\d+ \|\s+\d+\.\d+ \|\s+[内外]`)
	assert.Len(t, day1Curve.FindAllString(md, -1), len(raw.PtrSlice(master.EnemyTables)), "全テーブルの day1 難易度カーブ行が1本ずつ出る")
}

// TestBaseline_基準の表は基準のダンジョンの表と同じ は、表の名前で試算する指標と、ダンジョンの行で試算する
// 指標が同じ廃墟を見ていることを固定する。片方の行の表を差し替えると落ちる
func TestBaseline_基準の表は基準のダンジョンの表と同じ(t *testing.T) {
	t.Parallel()
	d, err := raw.GetDungeon(loadTestMaster(t), BaselineDungeon)
	require.NoError(t, err)
	assert.Equal(t, []string{BaselineAreaTable, BaselineAreaTable}, []string{d.EnemyTable, d.ItemTable})
}

func TestRangeText(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "-", rangeText(nil), "空は-")
	assert.Equal(t, "2.0〜2.0", rangeText([]float64{2}), "要素1つは最小最大とも同じ値")
	assert.Equal(t, "1.0〜5.0", rangeText([]float64{3, 1, 5}), "最小と最大を並べる")
}

func TestMedian(t *testing.T) {
	t.Parallel()
	assert.Zero(t, median(nil), "空は0")
	assert.InDelta(t, 2.0, median([]float64{2}), 1e-9, "要素1つはその値")
	assert.InDelta(t, 3.0, median([]float64{5, 1, 3}), 1e-9, "奇数個は並べた中央")
	assert.InDelta(t, 2.5, median([]float64{1, 2, 3, 4}), 1e-9, "偶数個は中央2つの平均")
}

func TestBaseline_不明なプレイヤーはエラー(t *testing.T) {
	t.Parallel()
	master := loadTestMaster(t)
	weapon, err := LoadWeaponFromBodyAttack(master, raw.BareHands)
	require.NoError(t, err)
	_, err = Baseline(master, "nonexistent_player", weapon, BaselineAreaTable, BaselineDays)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "nonexistent_player", Collection: "Members"}, notFound)
}

func TestBaseline_不明な敵テーブルはエラー(t *testing.T) {
	t.Parallel()
	master := loadTestMaster(t)
	weapon, err := LoadWeaponFromBodyAttack(master, raw.BareHands)
	require.NoError(t, err)
	_, err = Baseline(master, BaselinePlayer, weapon, "nonexistent_table", BaselineDays)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "nonexistent_table", Collection: "EnemyTables"}, notFound)
}

func TestRenderBaselineMarkdown_不明な攻撃IDはエラー(t *testing.T) {
	t.Parallel()
	master := loadTestMaster(t)
	_, err := RenderBaselineMarkdown(master, "ash", "nonexistent_attack", 21)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "nonexistent_attack", Collection: "BodyAttacks"}, notFound)
}

func TestRenderBaselineMarkdown_不明なプレイヤーはエラーを伝播する(t *testing.T) {
	t.Parallel()
	// renderBaselineTables 内の Baseline の失敗が RenderBaselineMarkdown まで伝播することを確かめる。
	master := loadTestMaster(t)
	_, err := RenderBaselineMarkdown(master, "nonexistent_player", "bare_hands", 21)
	var notFound raw.KeyNotFoundError
	require.ErrorAs(t, err, &notFound)
	assert.Equal(t, raw.KeyNotFoundError{Key: "nonexistent_player", Collection: "Members"}, notFound)
}

func TestRenderWeaponRestriction_該当武器が無ければ何も書かない(t *testing.T) {
	t.Parallel()
	// day20の危険度に該当しないMinDanger/MaxDangerを持つ敵しかいないテーブルでは
	// WeaponRestrictionValues が空を返し、renderWeaponRestriction は何も書かず早期returnする。
	raws := rawschema.Raws{
		Members:     &[]rawschema.Member{{Id: BaselinePlayer, Name: "Ash"}},
		BodyAttacks: &[]rawschema.BodyAttack{{Id: raw.BareHands, Name: "Bare hands", Melee: rawschema.Melee{Accuracy: 100, Damage: 3}}},
		EnemyTables: &[]rawschema.EnemyTable{{Id: BaselineAreaTable, Entries: []rawschema.EnemyTableEntry{
			{Id: "ghost", MinDanger: 100, MaxDanger: 200, Weight: 1},
		}}},
	}
	var b strings.Builder
	err := renderWeaponRestriction(&b, raws)
	require.NoError(t, err)
	assert.Empty(t, b.String(), "該当武器が無ければ見出しも含め何も書かない")
}

func TestRenderViability_評価武器が無ければ何も書かない(t *testing.T) {
	t.Parallel()
	// 同上の理由でWeaponRestrictionValuesが空になり、WeaponViability の Total が0になるため
	// renderViability は何も書かず早期returnする。
	raws := rawschema.Raws{
		Members:     &[]rawschema.Member{{Id: BaselinePlayer, Name: "Ash"}},
		BodyAttacks: &[]rawschema.BodyAttack{{Id: raw.BareHands, Name: "Bare hands", Melee: rawschema.Melee{Accuracy: 100, Damage: 3}}},
		EnemyTables: &[]rawschema.EnemyTable{{Id: BaselineAreaTable, Entries: []rawschema.EnemyTableEntry{
			{Id: "ghost", MinDanger: 100, MaxDanger: 200, Weight: 1},
		}}},
	}
	var b strings.Builder
	err := renderViability(&b, raws)
	require.NoError(t, err)
	assert.Empty(t, b.String(), "評価対象の武器が無ければ見出しも含め何も書かない")
}
