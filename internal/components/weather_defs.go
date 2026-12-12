package components

import (
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/i18n"
	"github.com/kijimaD/ruins/internal/rawschema"
)

// WeatherDef は天候1種の定義。raw の weathers の1行から組み立てる
type WeatherDef struct {
	Name          i18n.Msgid // 表示名
	Effect        WeatherEffect
	Severity      int                // 天候の厳しさ。奥地ほど出やすくし、冬と奥地でスペルを長引かせる抽選の重み。気温や体の冷え方には使わない
	SpellTurnsMin consts.Turn        // スペルの基準長の下限
	SpellTurnsMax consts.Turn        // スペルの基準長の上限
	SeasonWeights [NumSeason]float64 // Season の並びごとの出やすさ
	Fall          WeatherFall        // 画面に降る粒
	Flash         WeatherFlash       // 画面が白く光る稲光
	Humidity      float64            // 屋外の相対湿度
	Precipitation float64            // 1時間に降る水の量。mm。雪は解かした水の量
	WindSpeed     float64            // 地上の吹きさらしの風速。m/s
}

// WeatherFall は天候で画面に降る粒。Count が0なら降らない
type WeatherFall struct {
	Shape rawschema.FallShape
	Count int
	Speed float64 // Update 1回に下へ進む画素
	Drift float64 // Update 1回に横へ進む画素。正で右
	Veil  float64 // 画面全体を白くかすませる濃さ
}

// WeatherDefs は天候の種類ごとの定義の表。読み込み時に raw から1度だけ組み立て、以後は変えない
type WeatherDefs struct {
	Kinds [NumWeatherKind]WeatherDef
}

// WeatherFlash は天候で画面が一瞬白く光る稲光。Interval が0なら光らない
type WeatherFlash struct {
	Interval int     // Update のこの回数ごとに1度光る
	Strength float64 // 画面を白くする濃さ
}
