package raw

import (
	"testing"

	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/rawschema/rawcheck"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// ringsLayers と rowsLayers は、今の町と研究所の敷地と同じ層
var (
	ringsLayers = []rawschema.DistrictLayer{
		{Zones: &[]rawschema.ZoneId{"residential", "industrial"}},
		{Zones: &[]rawschema.ZoneId{"downtown"}},
	}
	rowsLayers = []rawschema.DistrictLayer{
		{Zones: &[]rawschema.ZoneId{"campus_gate"}, Rows: new(1)},
		{Zones: &[]rawschema.ZoneId{"campus_inner"}},
		{Zones: &[]rawschema.ZoneId{"campus_quarantine"}, Rows: new(1)},
	}
)

func TestRealData_HasLandmarks(t *testing.T) {
	t.Parallel()

	master, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	require.NotEmpty(t, PtrSlice(master.Landmarks), "overworld 生成が要求するので実 raw.toml は landmarks を持つべき")
}

func TestRealData_HasCrashSites(t *testing.T) {
	t.Parallel()

	master, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	require.NotEmpty(t, PtrSlice(master.CrashSites), "開始チャンクに墜落現場を必ず置くので実 raw.toml は crashSites を持つべき")
}

func TestRealData_プレイヤー以外の全てのmemberの行が跡を持つ(t *testing.T) {
	t.Parallel()

	master, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	missing := []string{}
	for _, m := range PtrSlice(master.Members) {
		if isPlayer := m.Player != nil && *m.Player; !isPlayer && m.RemainsId == nil {
			missing = append(missing, m.Id)
		}
	}
	assert.Equal(t, []string{}, missing, "倒したときに跡が出るよう、敵と NPC の行は remainsId を持つ")
}

func TestRealData_壊せる置物の行は構造物を除いて跡を持つ(t *testing.T) {
	t.Parallel()

	master, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	missing := []string{}
	for _, p := range PtrSlice(master.Props) {
		if p.Hp != nil && p.RemainsId == nil {
			missing = append(missing, p.Id)
		}
	}
	assert.Equal(t, []string{"warp_next", "warp_prev", "warp_escape", "dungeon_entrance"}, missing,
		"壊れない階段や入口のほかは、壊したときに跡が出るよう remainsId を持つ")
}

func TestValidateFlatShapes(t *testing.T) {
	t.Parallel()

	prop := func(depth rawschema.SpriteDepth, shape *rawschema.SpriteShape) rawschema.Raws {
		return rawschema.Raws{Props: &[]rawschema.Prop{{Id: "p", SpriteRender: rawschema.SpriteRender{Depth: depth, Shape: shape}}}}
	}
	tests := []struct {
		name    string
		raws    rawschema.Raws
		wantErr error
	}{
		{"床の模様の段を寝かせる", prop(rawschema.SpriteDepthDecal, new(rawschema.Flat)), nil},
		{"床の段を立てる", prop(rawschema.SpriteDepthFloor, nil), nil},
		{"床の模様の段を立てるとエラー", prop(rawschema.SpriteDepthDecal, nil), errFlatDepthMismatch},
		{"高さのある段を寝かせるとエラー", prop(rawschema.SpriteDepthTaller, new(rawschema.Flat)), errFlatDepthMismatch},
		{"床の模様の段の飾りを立てるとエラー", rawschema.Raws{Decors: &[]rawschema.Decor{{Id: "d", SpriteRender: rawschema.SpriteRender{Depth: rawschema.SpriteDepthDecal}}}}, errFlatDepthMismatch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.ErrorIs(t, validateFlatShapes(tt.raws), tt.wantErr)
		})
	}
}

func TestSchema_正常なアイテムは通る(t *testing.T) {
	t.Parallel()

	require.NoError(t, rawcheck.Validate(makeItemRaws(func(*rawschema.Item) {})))
}

func TestSchema_空のRawsは通る(t *testing.T) {
	t.Parallel()

	require.NoError(t, rawcheck.Validate(rawschema.Raws{}))
}

func TestSchema_制約の違反を位置で返す(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		raws     rawschema.Raws
		wantPath string
	}{
		{
			name: "名前が長すぎる",
			raws: makeItemRaws(func(i *rawschema.Item) {
				i.Name = "あいうえおかきくけこさしすせそたちつてとなにぬねのはひふへほまみむめもやゆよらりるれろわをん12345678901234567890"
			}),
			wantPath: "items.0.name",
		},
		{
			name: "命中率が範囲外",
			raws: makeItemRaws(func(i *rawschema.Item) {
				i.Melee.Accuracy = 999
			}),
			wantPath: "items.0.melee.accuracy",
		},
		{
			name: "スプライトキーのパターン不正",
			raws: makeItemRaws(func(i *rawschema.Item) {
				i.SpriteKey = "INVALID-KEY!"
			}),
			wantPath: "items.0.spriteKey",
		},
		{
			name: "不正な攻撃種別",
			raws: makeItemRaws(func(i *rawschema.Item) {
				i.Melee.AttackCategory = "INVALID"
			}),
			wantPath: "items.0.melee.attackCategory",
		},
		{
			name: "不正な属性",
			raws: makeItemRaws(func(i *rawschema.Item) {
				i.Melee.Element = "INVALID_ELEMENT"
			}),
			wantPath: "items.0.melee.element",
		},
		{
			name: "ダメージが負の値",
			raws: makeItemRaws(func(i *rawschema.Item) {
				i.Melee.Damage = -1
			}),
			wantPath: "items.0.melee.damage",
		},
		{
			name: "攻撃回数がゼロ",
			raws: makeItemRaws(func(i *rawschema.Item) {
				i.Melee.AttackCount = 0
			}),
			wantPath: "items.0.melee.attackCount",
		},
		{
			name: "道具が近接の値を持たない",
			raws: func() rawschema.Raws {
				r := makeItemRaws(func(i *rawschema.Item) {
					i.Melee = nil
					i.Tool = &rawschema.Tool{Categories: []rawschema.ToolCategoryId{"chopping"}, Grade: 1}
				})
				r.ToolCategories = &[]rawschema.ToolCategory{{Id: "chopping"}}
				return r
			}(),
			wantPath: "items.0.melee",
		},
		{
			name:     "コレクションの出現確率が0",
			raws:     makeCollectionRaws(0),
			wantPath: "itemCollections.0.entries.0.chance",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var ce *rawcheck.Error
			require.ErrorAs(t, rawcheck.Validate(tt.raws), &ce)
			assert.Equal(t, []string{tt.wantPath}, ce.Paths())
		})
	}
}

// makeCollectionRaws は出現確率 chance の行を1つ持つアイテムコレクションと、その行が指すアイテムの Raws を生成する
func makeCollectionRaws(chance rawschema.ItemCollectionChance) rawschema.Raws {
	raws := makeItemRaws(func(*rawschema.Item) {})
	raws.ItemCollections = &[]rawschema.ItemCollection{{
		Id: "c", Name: "c", Entries: []rawschema.ItemCollectionEntry{{Id: "テスト武器", Chance: chance, Pack: "1d1"}},
	}}
	return raws
}
func TestSchema_コレクションの出現確率が正なら通る(t *testing.T) {
	t.Parallel()
	require.NoError(t, rawcheck.Validate(makeCollectionRaws(0.5)))
}

// makeItemRaws は正常なアイテムを1つ持つRawsを生成し、modifyで値を改変する
func makeItemRaws(modify func(*rawschema.Item)) rawschema.Raws {
	item := rawschema.Item{
		Id:              "テスト武器",
		Name:            "テスト武器",
		Description:     "テスト用の武器",
		SpriteSheetName: "test_sheet",
		SpriteKey:       "test_key",
		Value:           100,
		Melee: &rawschema.Melee{
			Accuracy:       80,
			Damage:         10,
			AttackCount:    1,
			Element:        "NONE",
			AttackCategory: "sword",
			Cost:           5,
			TargetGroup:    "ENEMY",
			TargetNum:      "SINGLE",
		},
		Charge: &rawschema.Charge{Max: 150},
	}
	modify(&item)
	return rawschema.Raws{Items: &[]rawschema.Item{item}}
}

func TestValidateDisassemblies(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		prop    rawschema.Prop
		wantErr error
	}{
		{
			name: "道具の分類と HP を持てば通る",
			prop: rawschema.Prop{Name: "棚", Hp: new(rawschema.HitPoints(10)), Disassembly: &rawschema.Disassembly{ToolCategory: new("prying")}},
		},
		{
			name:    "道具が必須なのに道具の分類が無いとエラー",
			prop:    rawschema.Prop{Name: "木", Hp: new(rawschema.HitPoints(10)), Disassembly: &rawschema.Disassembly{ToolRequired: new(true)}},
			wantErr: errDisassemblyToolRequiredNoTool,
		},
		{
			name:    "HPの無いpropに分解定義があるとエラー",
			prop:    rawschema.Prop{Name: "草", Disassembly: &rawschema.Disassembly{}},
			wantErr: errDisassemblyWithoutHP,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateDisassemblies(rawschema.Raws{Props: &[]rawschema.Prop{tt.prop}})
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestValidateRemedies(t *testing.T) {
	t.Parallel()

	conditions := &[]rawschema.Condition{
		{Id: "laceration", Recovery: new(rawschema.RecoverAfterTend), RecoverPer: new(2)},
		{Id: "food_poisoning", Recovery: new(rawschema.RecoverOverTime), RecoverPer: new(2)},
		{Id: "liver_illness", Recovery: new(rawschema.ProgressUntilTend), RecoverPer: new(1)},
		{Id: "bruise", Recovery: new(rawschema.RecoverAfterTend)},
	}
	tests := []struct {
		name    string
		treats  rawschema.ConditionTypeName
		potency rawschema.Potency
		wantErr error
	}{
		{name: "回復量が1になる質は通る", treats: "laceration", potency: 50},
		{name: "回復量が0に切り捨てられる質はエラー", treats: "laceration", potency: 49, wantErr: errRemedyTooWeak},
		{name: "回復量を持たない不調を治すと回復量0でエラー", treats: "bruise", potency: 100, wantErr: errRemedyTooWeak},
		{name: "時間で治る不調を治すとエラー", treats: "food_poisoning", potency: 100, wantErr: errRemedyNotTendable},
		{name: "治療まで悪化する不調を治すとエラー", treats: "liver_illness", potency: 100, wantErr: errRemedyNotTendable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateRemedies(rawschema.Raws{
				Conditions: conditions,
				Items:      &[]rawschema.Item{{Id: "rag", Remedy: &rawschema.Remedy{Treats: []rawschema.ConditionTypeName{tt.treats}, Potency: tt.potency}}},
			})
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestValidateGrounds(t *testing.T) {
	t.Parallel()

	tiles := &[]rawschema.Tile{{Id: "dirt", Earth: new(true)}, {Id: "floor"}}
	zone := func(g rawschema.EntityID) *[]rawschema.ScatterZone {
		return &[]rawschema.ScatterZone{{Id: "wild", Ground: g}}
	}
	tests := []struct {
		name    string
		raws    rawschema.Raws
		wantErr error
	}{
		{name: "土の地面の下地は通る", raws: rawschema.Raws{Tiles: tiles, ScatterZones: zone("dirt"), Dungeons: &[]rawschema.Dungeon{{Id: "forest", Ground: new(rawschema.EntityID("dirt"))}, {Id: "cave"}}}},
		{name: "区分の下地が土でなければエラー", raws: rawschema.Raws{Tiles: tiles, ScatterZones: zone("floor")}, wantErr: errGroundNotEarth},
		{name: "ダンジョンの下地が土でなければエラー", raws: rawschema.Raws{Tiles: tiles, ScatterZones: zone("dirt"), Dungeons: &[]rawschema.Dungeon{{Id: "forest", Ground: new(rawschema.EntityID("floor"))}}}, wantErr: errGroundNotEarth},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateGrounds(tt.raws)
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestValidateZoneBaseFacilities(t *testing.T) {
	t.Parallel()

	baseZones := []rawschema.FacilityZone{
		{Zone: "residential", Weight: 10, MinSpan: 2},
		{Zone: "downtown", Weight: 10, MinSpan: 2},
		{Zone: "industrial", Weight: 10, MinSpan: 2},
	}

	towns := &[]rawschema.District{{Id: "town", Spacing: 7, Separation: 2, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers, Sizes: []rawschema.DistrictSize{{W: 3, H: 3, Weight: 1}, {W: 2, H: 2, Weight: 1}}}}

	t.Run("全地区に基本施設があれば通る", func(t *testing.T) {
		t.Parallel()
		raws := rawschema.Raws{Districts: towns, Facilities: &[]rawschema.Facility{{Id: "house", Zones: baseZones}}}
		require.NoError(t, validateZoneBaseFacilities(raws))
	})

	t.Run("区域を持たない raw は通る", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, validateZoneBaseFacilities(rawschema.Raws{}))
	})

	for _, missing := range []rawschema.ZoneId{"downtown", "residential", "industrial"} {
		t.Run("地区 "+missing+" だけ基本施設が無いとエラー", func(t *testing.T) {
			t.Parallel()
			zones := make([]rawschema.FacilityZone, 0, len(baseZones))
			for _, z := range baseZones {
				if z.Zone == missing {
					z.MinSpan = 3
				}
				zones = append(zones, z)
			}
			raws := rawschema.Raws{Districts: towns, Facilities: &[]rawschema.Facility{{Id: "clinic", Zones: zones}}}
			require.ErrorIs(t, validateZoneBaseFacilities(raws), errZoneNoBaseFacility)
		})
	}

	t.Run("深い所にしか建たない施設は基本施設に数えない", func(t *testing.T) {
		t.Parallel()
		zones := make([]rawschema.FacilityZone, 0, len(baseZones))
		for _, z := range baseZones {
			if z.Zone == "downtown" {
				z.MinDanger = new(2)
			}
			zones = append(zones, z)
		}
		raws := rawschema.Raws{Districts: towns, Facilities: &[]rawschema.Facility{{Id: "comms", Zones: zones}}}
		require.ErrorIs(t, validateZoneBaseFacilities(raws), errZoneNoBaseFacility)
	})
}

func TestValidateZoneBaseFacilities_研究所の敷地は門と中ほどと奥の地区に施設が要る(t *testing.T) {
	t.Parallel()

	campus := &[]rawschema.District{{Id: "lab_campus", Spacing: 30, Separation: 4, Pattern: rawschema.DistrictPatternRows, Layers: rowsLayers, Fence: new(rawschema.EntityID("fence")), Sizes: []rawschema.DistrictSize{{W: 7, H: 6, Weight: 1}}}}
	zones := []rawschema.FacilityZone{
		{Zone: "campus_gate", Weight: 1, MinSpan: 1},
		{Zone: "campus_inner", Weight: 1, MinSpan: 1},
	}
	raws := rawschema.Raws{Districts: campus, Facilities: &[]rawschema.Facility{{Id: "lab", Zones: zones}}}
	require.ErrorIs(t, validateZoneBaseFacilities(raws), errZoneNoBaseFacility, "閉鎖区画の施設が無い")

	raws.Facilities = &[]rawschema.Facility{{Id: "lab", Zones: zones}, {Id: "lab_quarantine", Zones: []rawschema.FacilityZone{{Zone: "campus_quarantine", Weight: 1, MinSpan: 1}}}}
	require.NoError(t, validateZoneBaseFacilities(raws))
	landmark := rawschema.EntityID("lab_quarantine")
	(*raws.Districts)[0].Landmark = &landmark
	require.ErrorIs(t, validateZoneBaseFacilities(raws), errZoneNoBaseFacility, "主の施設は地区の基本施設に数えない")
}

func TestValidateDistricts(t *testing.T) {
	t.Parallel()

	district := func(h int) rawschema.Raws {
		return rawschema.Raws{Districts: &[]rawschema.District{{Id: "town", Spacing: 7, Separation: 2, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers, Sizes: []rawschema.DistrictSize{{W: 2, H: 2, Weight: 1}, {W: 5, H: h, Weight: 1}}}}}
	}
	require.NoError(t, validateDistricts(district(5)), "高さが spacing - separation ちょうどなら収まる")
	require.ErrorIs(t, validateDistricts(district(6)), errDistrictSizeOutOfRegion)

	campus := func(h int) rawschema.Raws {
		return rawschema.Raws{Districts: &[]rawschema.District{{Id: "lab_campus", Spacing: 30, Separation: 4, Pattern: rawschema.DistrictPatternRows, Layers: rowsLayers, Fence: new(rawschema.EntityID("fence")), Sizes: []rawschema.DistrictSize{{W: 7, H: h, Weight: 1}}}}}
	}
	require.NoError(t, validateDistricts(campus(3)), "門、中ほど、奥が1行ずつ並ぶ")
	require.ErrorIs(t, validateDistricts(campus(2)), errDistrictTooShort, "残りの行を占める層に1行も残らない")
}

func TestValidateDistrictLayers(t *testing.T) {
	t.Parallel()

	zone := []rawschema.ZoneId{"downtown"}
	tests := []struct {
		name    string
		pattern rawschema.DistrictPattern
		layers  []rawschema.DistrictLayer
		wantErr error
	}{
		{"ringsは2層", rawschema.DistrictPatternRings, ringsLayers, nil},
		{"ringsの層が3つ", rawschema.DistrictPatternRings, []rawschema.DistrictLayer{{Zones: &zone}, {Zones: &zone}, {Zones: &zone}}, errDistrictLayers},
		{"ringsが行の数を書く", rawschema.DistrictPatternRings, []rawschema.DistrictLayer{{Zones: &zone, Rows: new(1)}, {Zones: &zone}}, errDistrictLayers},
		{"rowsは残りの層が1つ", rawschema.DistrictPatternRows, rowsLayers, nil},
		{"rowsが1層", rawschema.DistrictPatternRows, []rawschema.DistrictLayer{{Zones: &zone}}, errDistrictLayers},
		{"rowsに残りの層が無い", rawschema.DistrictPatternRows, []rawschema.DistrictLayer{{Zones: &zone, Rows: new(1)}, {Zones: &zone, Rows: new(1)}}, errDistrictLayers},
		{"rowsに残りの層が2つ", rawschema.DistrictPatternRows, []rawschema.DistrictLayer{{Zones: &zone}, {Zones: &zone}}, errDistrictLayers},
		{"ringsの中心を水にする", rawschema.DistrictPatternRings, []rawschema.DistrictLayer{{Zones: &zone}, {Water: &rawschema.DistrictWater{}}}, nil},
		{"ringsの外側を水にする", rawschema.DistrictPatternRings, []rawschema.DistrictLayer{{Water: &rawschema.DistrictWater{}}, {Zones: &zone}}, errDistrictWaterLayer},
		{"層が地区も水も持たない", rawschema.DistrictPatternRings, []rawschema.DistrictLayer{{Zones: &zone}, {}}, errDistrictLayerEmpty},
		{"rowsの層を水にする", rawschema.DistrictPatternRows, []rawschema.DistrictLayer{{Zones: &zone, Rows: new(1)}, {Water: &rawschema.DistrictWater{}}}, errDistrictWaterLayer},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateDistrictLayers(&rawschema.District{Id: "d", Pattern: tt.pattern, Layers: tt.layers})
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestSchema_抽選重みは1以上(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		mutate   func(*rawschema.Raws)
		wantPath string
	}{
		{"施設の地区重みが0", func(r *rawschema.Raws) { (*r.Facilities)[0].Zones[0].Weight = 0 }, "facilities.0.zones.0.weight"},
		{"ランドマークの重みが0", func(r *rawschema.Raws) { (*r.Landmarks)[0].Weight = 0 }, "landmarks.0.weight"},
		{"散布 prop の重みが0", func(r *rawschema.Raws) { (*r.ScatterZones)[0].Entries[0].Weight = 0 }, "scatterZones.0.entries.0.weight"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
			require.NoError(t, err)
			c.mutate(&raws)
			var ce *rawcheck.Error
			require.ErrorAs(t, rawcheck.Validate(raws), &ce)
			assert.Equal(t, []string{c.wantPath}, ce.Paths())
		})
	}
}

func TestSchema_地物の空きは間隔より小さい(t *testing.T) {
	t.Parallel()

	raws, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	f := &(*raws.PointFeatures)[0]
	f.Separation = f.Spacing
	var ce *rawcheck.Error
	require.ErrorAs(t, rawcheck.Validate(raws), &ce)
	assert.Equal(t, []string{"pointFeatures.0.separation"}, ce.Paths())
}

func TestValidateRules_各検証の失敗を伝播する(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		raws    rawschema.Raws
		wantErr error
	}{
		{
			name:    "地区の基本施設が無い",
			raws:    rawschema.Raws{Districts: &[]rawschema.District{{Id: "town", Spacing: 7, Separation: 2, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers, Sizes: []rawschema.DistrictSize{{W: 2, H: 2, Weight: 1}}}}, Facilities: &[]rawschema.Facility{{Id: "f1", Zones: []rawschema.FacilityZone{{Zone: "downtown", Weight: 1, MinSpan: 3}}}}},
			wantErr: errZoneNoBaseFacility,
		},
		{
			name:    "区域の大きさがリージョンに収まらない",
			raws:    rawschema.Raws{Districts: &[]rawschema.District{{Id: "town", Spacing: 3, Separation: 2, Sizes: []rawschema.DistrictSize{{W: 2, H: 2, Weight: 1}}}}},
			wantErr: errDistrictSizeOutOfRegion,
		},
		{
			name:    "地図記号が1文字でない",
			raws:    rawschema.Raws{MapGlyphs: &[]rawschema.MapGlyph{{Id: "g1", Glyph: "ab"}}},
			wantErr: errMapGlyphNotSingleRune,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			require.ErrorIs(t, validateRules(c.raws), c.wantErr)
		})
	}
}

func TestValidateRules_空のRawsは通る(t *testing.T) {
	t.Parallel()
	require.NoError(t, validateRules(rawschema.Raws{}))
}

func TestValidateLandmarkMinDanger_主の施設に深さの下限を書くとエラー(t *testing.T) {
	t.Parallel()

	landmark := rawschema.EntityID("armory")
	layers := []rawschema.DistrictLayer{{Zones: &[]rawschema.ZoneId{"military_armory"}}}
	raws := func(zone rawschema.ZoneId, minDanger *int) rawschema.Raws {
		return rawschema.Raws{
			Districts:  &[]rawschema.District{{Id: "base", Landmark: &landmark, Layers: layers}},
			Facilities: &[]rawschema.Facility{{Id: "armory", Zones: []rawschema.FacilityZone{{Zone: zone, Weight: 1, MinSpan: 1, MinDanger: minDanger}}}},
		}
	}
	require.NoError(t, validateLandmarkMinDanger(raws("military_armory", nil)))
	require.ErrorIs(t, validateLandmarkMinDanger(raws("military_armory", new(3))), errLandmarkMinDanger)
	require.NoError(t, validateLandmarkMinDanger(raws("downtown", new(3))), "区域が割り振らない地区の行は抽選を通るので深さの下限を書ける")
}

func TestValidateDistrictLayers_湖を描く区域は正方形だけ(t *testing.T) {
	t.Parallel()
	zone := []rawschema.ZoneId{"downtown"}
	layers := []rawschema.DistrictLayer{{Zones: &zone}, {Water: &rawschema.DistrictWater{}}}

	require.NoError(t, validateDistrictLayers(&rawschema.District{Id: "d", Pattern: rawschema.DistrictPatternRings, Layers: layers, Sizes: []rawschema.DistrictSize{{W: 7, H: 7, Weight: 1}}}))
	err := validateDistrictLayers(&rawschema.District{Id: "d", Pattern: rawschema.DistrictPatternRings, Layers: layers, Sizes: []rawschema.DistrictSize{{W: 7, H: 7, Weight: 1}, {W: 7, H: 6, Weight: 1}}})
	require.ErrorIs(t, err, errDistrictWaterNotSquare)
}

func TestValidateDistrictLayers_塀を巡らせる区域は施設を建てないチャンクを持たない(t *testing.T) {
	t.Parallel()
	zone := []rawschema.ZoneId{"downtown"}
	fence := new(rawschema.EntityID("fence"))

	err := validateDistrictLayers(&rawschema.District{Id: "d", Pattern: rawschema.DistrictPatternRings, Fence: fence, Layers: []rawschema.DistrictLayer{{Zones: &zone, Lots: new(2)}, {Zones: &zone}}})
	require.ErrorIs(t, err, errDistrictFenceWithGaps)
}

func TestValidateLakeFacilityFootprints_湖の区域の地区の施設は主の施設のほかは1チャンクだけ(t *testing.T) {
	t.Parallel()
	zone := []rawschema.ZoneId{"lake_shore"}
	districts := []rawschema.District{{Id: "lake", Landmark: new(rawschema.EntityID("dam")), Layers: []rawschema.DistrictLayer{{Zones: &zone}, {Water: &rawschema.DistrictWater{}}}}}
	single := []rawschema.FacilityFootprint{{W: 1, H: 1, Weight: 1}}
	wide := []rawschema.FacilityFootprint{{W: 1, H: 1, Weight: 1}, {W: 2, H: 1, Weight: 1}}

	require.NoError(t, validateLakeFacilityFootprints(rawschema.Raws{Districts: &districts, Facilities: &[]rawschema.Facility{
		{Id: "hut", Zones: []rawschema.FacilityZone{{Zone: "lake_shore"}}, Footprints: &single},
		{Id: "plaza", Zones: []rawschema.FacilityZone{{Zone: "lake_shore"}}},
		{Id: "mall", Zones: []rawschema.FacilityZone{{Zone: "downtown"}}, Footprints: &wide},
		{Id: "dam", Zones: []rawschema.FacilityZone{{Zone: "lake_shore"}}, Footprints: &wide},
	}}))
	err := validateLakeFacilityFootprints(rawschema.Raws{Districts: &districts, Facilities: &[]rawschema.Facility{
		{Id: "hall", Zones: []rawschema.FacilityZone{{Zone: "lake_shore"}}, Footprints: &wide},
	}})
	require.ErrorIs(t, err, errLakeFacilityNotSingleChunk)
}

func TestValidateMapGlyphReferences(t *testing.T) {
	t.Parallel()

	t.Run("地図記号が無ければ何もしない", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, validateMapGlyphReferences(rawschema.Raws{}))
	})

	t.Run("施設・ランドマーク・集落の記号が揃っていれば通る", func(t *testing.T) {
		t.Parallel()
		raws := rawschema.Raws{
			MapGlyphs: &[]rawschema.MapGlyph{
				{Id: "hospital", Glyph: "H"},
				{Id: "tower", Glyph: "T"},
				{Id: "village", Glyph: "V"},
			},
			Facilities:  &[]rawschema.Facility{{Id: "hospital"}},
			Landmarks:   &[]rawschema.Landmark{{Id: "tower"}},
			Settlements: &[]rawschema.Settlement{{Id: "village"}},
		}
		require.NoError(t, validateMapGlyphReferences(raws))
	})

	t.Run("記号が2文字以上はエラー", func(t *testing.T) {
		t.Parallel()
		raws := rawschema.Raws{MapGlyphs: &[]rawschema.MapGlyph{{Id: "hospital", Glyph: "HH"}}}
		require.ErrorIs(t, validateMapGlyphReferences(raws), errMapGlyphNotSingleRune)
	})

	t.Run("同じ記号を2つの行が使うとエラー", func(t *testing.T) {
		t.Parallel()
		raws := rawschema.Raws{MapGlyphs: &[]rawschema.MapGlyph{
			{Id: "hospital", Glyph: "H"},
			{Id: "harbor", Glyph: "H"},
		}}
		require.ErrorIs(t, validateMapGlyphReferences(raws), errMapGlyphDuplicate)
	})

	t.Run("施設に記号が無いとエラー", func(t *testing.T) {
		t.Parallel()
		raws := rawschema.Raws{
			MapGlyphs:  &[]rawschema.MapGlyph{{Id: "tower", Glyph: "T"}},
			Facilities: &[]rawschema.Facility{{Id: "hospital"}},
		}
		require.ErrorIs(t, validateMapGlyphReferences(raws), errMapGlyphMissing)
	})

	t.Run("ランドマークに記号が無いとエラー", func(t *testing.T) {
		t.Parallel()
		raws := rawschema.Raws{
			MapGlyphs: &[]rawschema.MapGlyph{{Id: "hospital", Glyph: "H"}},
			Landmarks: &[]rawschema.Landmark{{Id: "tower"}},
		}
		require.ErrorIs(t, validateMapGlyphReferences(raws), errMapGlyphMissing)
	})

	t.Run("集落に記号が無いとエラー", func(t *testing.T) {
		t.Parallel()
		raws := rawschema.Raws{
			MapGlyphs:   &[]rawschema.MapGlyph{{Id: "hospital", Glyph: "H"}},
			Settlements: &[]rawschema.Settlement{{Id: "village"}},
		}
		require.ErrorIs(t, validateMapGlyphReferences(raws), errMapGlyphMissing)
	})
}

func TestValidateNeedStages(t *testing.T) {
	t.Parallel()

	t.Run("生理値の段階が無ければ何もしない", func(t *testing.T) {
		t.Parallel()
		require.NoError(t, validateNeedStages(rawschema.Raws{}))
	})

	t.Run("空腹は0から始まる段階があれば通る", func(t *testing.T) {
		t.Parallel()
		raws := rawschema.Raws{HungerStages: &[]rawschema.HungerStage{{From: 0}, {From: 50}}}
		require.NoError(t, validateNeedStages(raws))
	})

	t.Run("空腹に0から始まる段階が無ければエラー", func(t *testing.T) {
		t.Parallel()
		raws := rawschema.Raws{HungerStages: &[]rawschema.HungerStage{{From: 25}, {From: 50}}}
		require.ErrorIs(t, validateNeedStages(raws), errNeedStageNoZero)
	})

	t.Run("疲労に0から始まる段階が無ければエラー", func(t *testing.T) {
		t.Parallel()
		raws := rawschema.Raws{FatigueStages: &[]rawschema.FatigueStage{{From: 30}}}
		require.ErrorIs(t, validateNeedStages(raws), errNeedStageNoZero)
	})

	t.Run("鮮度に0から始まる段階が無ければエラー", func(t *testing.T) {
		t.Parallel()
		raws := rawschema.Raws{FreshnessStages: &[]rawschema.FreshnessStage{{From: 1}}}
		require.ErrorIs(t, validateNeedStages(raws), errNeedStageNoZero)
	})
}
