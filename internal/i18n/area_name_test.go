package i18n_test

import (
	"testing"

	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/loader"
	"github.com/kijimaD/ruins/internal/raw"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// 地上で場所に入ると、区域の名前と、施設や地形の記号の名前を同じ見出しに出す。俯瞰地図の凡例にも記号の名前が並ぶ。
// 区域と記号のどれか2つが同じ訳だと、どこに入ったのか、凡例のどれが地図のどれかを見分けられない
func TestTranslate_区域と地図の記号をそれぞれ別の名前に訳す(t *testing.T) {
	t.Parallel()

	raws, err := loader.LoadRaws()
	require.NoError(t, err)
	catalog := i18n.NewCatalog()
	for _, lang := range i18n.SupportedLangs() {
		owners := map[string][]string{}
		add := func(owner string, msgid string) {
			name := catalog.Translate(lang.Code, i18n.Msgid(msgid))
			assert.Empty(t, owners[name], "%s: %s の名前 %q が同じ訳", lang.Code, owner, name)
			owners[name] = append(owners[name], owner)
		}
		for _, g := range raw.PtrSlice(raws.MapGlyphs) {
			add("記号 "+string(g.Id), g.Name)
		}
		for _, d := range raw.PtrSlice(raws.Districts) {
			add("区域 "+string(d.Id), d.Name)
		}
	}
}
