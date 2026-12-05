package components

import (
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// TileEnvironment はタイルの環境属性を持つコンポーネント。囲われ・水・植生・雪の解けやすさ。
// 温度計算と積雪の入力になる。各要因を個別に保持し、ホバー時に内訳を表示できるようにする
type TileEnvironment struct {
	Shelter         rawschema.Shelter
	Water           rawschema.WaterExposure // ゼロ値は水の影響なし
	Foliage         rawschema.FoliageId     // ゼロ値は植生なし
	SnowMeltPercent int                     // 積もる雪を減らす割合。ゼロ値は減らさない
	Immersion       float64                 // 立つと濡れの割合が少なくともこれになる水の深さ。ゼロ値は濡れない
}

// ShelterDef は囲われの度合いごとの、世界温度の受け方と表示名。raw の shelterEffects の1行から組み立てる
type ShelterDef struct {
	Name             i18n.Msgid // 表示名
	AnchorTemp       int        // 世界温度を引き寄せる先の温度
	InfluencePercent int        // 世界温度を受ける割合。100 なら世界温度をそのまま受ける
	Covered          bool       // 屋根に覆われているか。覆われないタイルには雪が積もる
	DaylightPercent  int        // 地上の日照を受ける割合。100 なら屋外と同じ明るさ
	WindPercent      int        // 地上の風を受ける割合。100 なら吹きさらし
}

// TileEnvDefs は囲われの受け方と、水と植生がタイルの気温に足す補正の表。読み込み時に raw から1度だけ組み立て、以後は変えない
type TileEnvDefs struct {
	Shelters map[rawschema.Shelter]ShelterDef
	Water    map[rawschema.WaterExposure]int
	Foliage  map[rawschema.FoliageId]int
}

// ShelteredWorldTemp は囲われに応じて受け方を変えた世界温度を返す。表に無い囲われは世界温度をそのまま受ける
func (d TileEnvDefs) ShelteredWorldTemp(shelter rawschema.Shelter, worldTemp int) int {
	def, ok := d.Shelters[shelter]
	if !ok {
		return worldTemp
	}
	return def.AnchorTemp + (worldTemp-def.AnchorTemp)*def.InfluencePercent/100
}

// Covered は囲われが屋根に覆われているかを返す。表に無い囲われは覆われない
func (d TileEnvDefs) Covered(shelter rawschema.Shelter) bool {
	return d.Shelters[shelter].Covered
}

// WindPercent は囲われが地上の風を受ける割合を返す。表に無い囲われは、Covered が覆われないとみなすのと揃えて吹きさらしの 100 とする
func (d TileEnvDefs) WindPercent(shelter rawschema.Shelter) int {
	def, ok := d.Shelters[shelter]
	if !ok {
		return 100
	}
	return def.WindPercent
}

// ShelterName は囲われの度合いの表示名 msgid を返す。表に無ければ id をそのまま返す
func (d TileEnvDefs) ShelterName(shelter rawschema.Shelter) i18n.Msgid {
	if def, ok := d.Shelters[shelter]; ok {
		return def.Name
	}
	return i18n.Msgid(shelter)
}

// TempModifier は水と植生による加算℃の合計を返す。囲われは加算℃でなく緩和度なので含まない
func (d TileEnvDefs) TempModifier(env TileEnvironment) int {
	return d.Water[env.Water] + d.Foliage[env.Foliage]
}
