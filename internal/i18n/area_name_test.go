package i18n_test

import (
	"testing"

	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 地上で場所に入ると、区域の名前と、施設や地形の記号の名前を同じ見出しに出す。
// 区域どうし、または区域と記号が同じ訳だと、どこに入ったのかを見分けられない
func TestTranslate_区域を別の区域や地図の記号と同じ名前に訳さない(t *testing.T) {
	t.Parallel()

	raws, err := raw.LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	catalog := i18n.NewCatalog()
	for _, lang := range i18n.SupportedLangs() {
		owners := map[string][]string{}
		for _, g := range raw.PtrSlice(raws.MapGlyphs) {
			name := catalog.Translate(lang.Code, i18n.Msgid(g.Name))
			owners[name] = append(owners[name], "記号 "+g.Id)
		}
		for _, d := range raw.PtrSlice(raws.Districts) {
			name := catalog.Translate(lang.Code, i18n.Msgid(d.Name))
			assert.Empty(t, owners[name], "%s: 区域 %s の名前 %q が同じ訳", lang.Code, d.Id, name)
			owners[name] = append(owners[name], "区域 "+d.Id)
		}
	}
}
