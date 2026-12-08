package i18n_test

import (
	"testing"

	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 地上で場所に入ると、区域の名前と、施設や地形の記号の名前を同じ見出しに出す。
// 同じ訳だと、区域に入ったのか施設に入ったのかを見分けられない
func TestTranslate_区域と地図の記号を同じ名前に訳さない(t *testing.T) {
	t.Parallel()

	raws, err := raw.LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	catalog := i18n.NewCatalog()
	for _, lang := range i18n.SupportedLangs() {
		glyphs := map[string]string{}
		for _, g := range raw.PtrSlice(raws.MapGlyphs) {
			glyphs[catalog.Translate(lang.Code, i18n.Msgid(g.Name))] = g.Id
		}
		for _, d := range raw.PtrSlice(raws.Districts) {
			name := catalog.Translate(lang.Code, i18n.Msgid(d.Name))
			_, dup := glyphs[name]
			assert.False(t, dup, "%s: 区域 %s の名前 %q が地図の記号 %s と同じ", lang.Code, d.Id, name, glyphs[name])
		}
	}
}
