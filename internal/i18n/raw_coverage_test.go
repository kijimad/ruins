package i18n_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/kijimaD/ruins/internal/loader"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/stretchr/testify/require"
)

// TestRawTranslationCoverage は raw.toml の表示される name/description が英語原文の msgid で ja.po に
// 訳を持つことを検証する完全性ゲート。既定言語が ja のため、日本語のまま残す、または英語化しても
// ja.po へ訳を入れ忘れると日本語プレイヤーへ英語が漏れる。それを fail-closed で止める。
func TestRawTranslationCoverage(t *testing.T) {
	t.Parallel()

	defined := parsePoMsgids(t)
	raws, err := loader.LoadRaws()
	require.NoError(t, err)

	// プレイヤーに表示される文字列だけを収集する。Prop/Tile の Description は spawn 時に
	// コンポーネントへ入るが読み出す表示経路が無いので対象外。ダンジョンの description も表示経路が無いので対象外。
	// テーブル名も内部キーで非表示。
	items, bodyAttacks, members, props := raw.PtrSlice(raws.Items), raw.PtrSlice(raws.BodyAttacks), raw.PtrSlice(raws.Members), raw.PtrSlice(raws.Props)
	tiles, profs, glyphs := raw.PtrSlice(raws.Tiles), raw.PtrSlice(raws.Professions), raw.PtrSlice(raws.MapGlyphs)
	conds, parts := raw.PtrSlice(raws.Conditions), raw.PtrSlice(raws.BodyParts)
	skills, skillCats := raw.PtrSlice(raws.Skills), raw.PtrSlice(raws.SkillCategories)
	hungers, fatigues := raw.PtrSlice(raws.HungerStages), raw.PtrSlice(raws.FatigueStages)
	shelters, weathers, attacks := raw.PtrSlice(raws.ShelterEffects), raw.PtrSlice(raws.Weathers), raw.PtrSlice(raws.AttackTypes)
	freshness, materials := raw.PtrSlice(raws.FreshnessStages), raw.PtrSlice(raws.Materials)
	timesOfDay, seasons, dungeons := raw.PtrSlice(raws.TimesOfDay), raw.PtrSlice(raws.Seasons), raw.PtrSlice(raws.Dungeons)
	dialogues, remains, decors := raw.PtrSlice(raws.Dialogues), raw.PtrSlice(raws.Remains), raw.PtrSlice(raws.Decors)
	districts := raw.PtrSlice(raws.Districts)
	texts := make([]string, 0, len(items)*2+len(bodyAttacks)+len(members)+len(props)+len(tiles)+len(profs)*2+len(glyphs)+len(districts)+len(conds)*2+len(parts)+len(skills)*4+len(skillCats)+len(hungers)+len(fatigues)+len(shelters)+len(weathers)+len(attacks)+len(freshness)+len(materials)+len(timesOfDay)+len(seasons)+len(dungeons)+len(dialogues)*2)
	for _, it := range items {
		texts = append(texts, it.Name, it.Description)
	}
	for _, a := range bodyAttacks {
		texts = append(texts, a.Name)
	}
	for _, m := range members {
		texts = append(texts, m.Name)
	}
	for _, p := range props {
		texts = append(texts, p.Name)
	}
	for _, r := range remains {
		texts = append(texts, r.Name)
	}
	for _, d := range decors {
		texts = append(texts, d.Name)
	}
	for _, tl := range tiles {
		texts = append(texts, tl.Name)
	}
	for _, pr := range profs {
		texts = append(texts, pr.Name, pr.Description)
	}
	texts = append(texts, rowNames(glyphs, func(g rawschema.MapGlyph) string { return g.Name })...)
	texts = append(texts, rowNames(districts, func(d rawschema.District) string { return d.Name })...)
	for _, c := range conds {
		texts = append(texts, c.Name, c.Description)
	}
	for _, bp := range parts {
		texts = append(texts, bp.Name)
	}
	for i := range skills {
		texts = append(texts, skills[i].Name, skills[i].Summary, skills[i].GainedBy, skills[i].Effect)
	}
	for _, c := range skillCats {
		texts = append(texts, c.Name)
	}
	for _, h := range hungers {
		texts = append(texts, h.Name)
		if h.ReachedLog != nil {
			texts = append(texts, *h.ReachedLog)
		}
	}
	for _, f := range fatigues {
		texts = append(texts, f.Name)
	}
	for _, s := range shelters {
		texts = append(texts, s.Name)
	}
	for _, w := range weathers {
		texts = append(texts, w.Name)
	}
	for _, a := range attacks {
		texts = append(texts, a.Name)
	}
	for _, f := range freshness {
		texts = append(texts, f.Name, f.EatLog)
	}
	for _, m := range materials {
		texts = append(texts, m.Name)
	}
	for _, td := range timesOfDay {
		texts = append(texts, td.Name)
	}
	for _, s := range seasons {
		texts = append(texts, s.Name)
	}
	for i := range dungeons {
		texts = append(texts, dungeons[i].Name)
	}
	for _, d := range dialogues {
		texts = append(texts, d.Pages...)
	}

	// 表示される文字列は全て英語原文の msgid で ja.po に訳を持たねばならない。日本語のままの name は
	// msgid にならず ja.po に無いのでここで落ちる。英語化して訳を入れ忘れた場合も同様に落ちる。
	seen := map[string]bool{}
	var missing []string
	for _, s := range texts {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		if !defined[s] {
			missing = append(missing, s)
		}
	}
	slices.Sort(missing)

	require.Empty(t, missing,
		"表示される raw の name/description は英語原文で ja.po に訳を持つこと。未英語化か訳漏れ:\n%s",
		strings.Join(missing, "\n"))
}

// rowNames は raw の表の行から、name で取り出した表示する文字列を集める
func rowNames[T any](rows []T, name func(T) string) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, name(r))
	}
	return out
}
