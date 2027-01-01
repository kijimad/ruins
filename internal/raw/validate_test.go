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
		{Zones: []rawschema.ZoneId{"residential", "industrial"}},
		{Zones: []rawschema.ZoneId{"downtown"}},
	}
	rowsLayers = []rawschema.DistrictLayer{
		{Zones: []rawschema.ZoneId{"campus_gate"}, Rows: new(1)},
		{Zones: []rawschema.ZoneId{"campus_inner"}},
		{Zones: []rawschema.ZoneId{"campus_quarantine"}, Rows: new(1)},
	}
)

func TestRealData_HasRegions(t *testing.T) {
	t.Parallel()

	master, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	require.NotEmpty(t, PtrSlice(master.Regions), "区域・目印・散布を決めるので実 raw.toml は regions を持つべき")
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
			missing = append(missing, string(m.Id))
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
			missing = append(missing, string(p.Id))
		}
	}
	assert.Equal(t, []string{"warp_next", "warp_prev", "warp_escape", "dungeon_entrance"}, missing,
		"壊れない階段や入口のほかは、壊したときに跡が出るよう remainsId を持つ")
}

func TestRealData_プレイヤーの行は全ての欲求を持つ(t *testing.T) {
	t.Parallel()

	master, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	player, err := playerMember(master)
	require.NoError(t, err)
	assert.ElementsMatch(t, rawschema.MemberNeedValues(), PtrSlice(player.Needs))
}

func TestRealData_欲求を持つのはプレイヤーだけ(t *testing.T) {
	t.Parallel()

	master, err := LoadFromFile("metadata/entities/raw/raw.toml")
	require.NoError(t, err)
	var got []string
	for _, m := range PtrSlice(master.Members) {
		if len(PtrSlice(m.Needs)) > 0 {
			got = append(got, string(m.Id))
		}
	}
	assert.ElementsMatch(t, []string{"ash"}, got, "AI は食べず眠らず暖まらないので、欲求を持たせると弱る一方になる")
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
			prop: rawschema.Prop{Name: "棚", Hp: new(rawschema.HitPoints(10)), Disassembly: &rawschema.Disassembly{ToolCategory: new(rawschema.ToolCategoryId("prying"))}},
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

func TestValidateDoorSteps(t *testing.T) {
	t.Parallel()
	props := &[]rawschema.Prop{
		{Id: "door", Door: &rawschema.DoorRaw{}},
		{Id: "crate"},
	}
	tests := []struct {
		name    string
		propID  string
		wantErr error
	}{
		{name: "扉の欄を持つ置物は通る", propID: "door"},
		{name: "扉の欄を持たない置物はエラー", propID: "crate", wantErr: errDoorStepNotDoor},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateDoorSteps(rawschema.Raws{Props: props, DoorSteps: &[]rawschema.DoorStep{{Id: "doors", PropId: rawschema.PropId(tt.propID)}}})
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestValidateDungeonPortals(t *testing.T) {
	t.Parallel()
	props := &[]rawschema.Prop{
		{Id: "warp_next", WarpNextTrigger: &rawschema.WarpNextTriggerRaw{}},
		{Id: "warp_prev", WarpPrevTrigger: &rawschema.WarpPrevTriggerRaw{}},
	}
	tests := []struct {
		name    string
		next    string
		prev    string
		wantErr error
	}{
		{name: "向きに合うワープを指せば通る", next: "warp_next", prev: "warp_prev"},
		{name: "次の階へ戻るポータルを指すとエラー", next: "warp_prev", prev: "warp_prev", wantErr: errDungeonPortalNoTrigger},
		{name: "上の階へ進むポータルを指すとエラー", next: "warp_next", prev: "warp_next", wantErr: errDungeonPortalNoTrigger},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateDungeonPortals(rawschema.Raws{Props: props, Dungeons: &[]rawschema.Dungeon{{Id: "ruins", NextPortal: rawschema.PropId(tt.next), PrevPortal: rawschema.PropId(tt.prev)}}})
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestValidateVehicles(t *testing.T) {
	t.Parallel()
	items := &[]rawschema.Item{
		{Id: "wheel", Deployable: &rawschema.Deployable{Location: rawschema.PartLocationUnder}},
		{Id: "seat", Deployable: &rawschema.Deployable{Location: rawschema.PartLocationCenter}},
		{Id: "stick"},
	}
	tile := func(dx, dy int, parts ...rawschema.ItemId) rawschema.VehicleBodyTile {
		return rawschema.VehicleBodyTile{Dx: dx, Dy: dy, Parts: &parts}
	}
	tests := []struct {
		name    string
		body    []rawschema.VehicleBodyTile
		wantErr error
	}{
		{name: "位置から上下左右につながるマスに、場所の違う部品を重ねるなら通る", body: []rawschema.VehicleBodyTile{tile(0, 0, "wheel", "seat"), tile(0, 1), tile(-1, 1, "wheel")}},
		{name: "車体に付けられない物を指すとエラー", body: []rawschema.VehicleBodyTile{tile(0, 0), tile(0, 1, "stick")}, wantErr: errVehiclePartWrongKind},
		{name: "1マスに同じ場所の部品を2つ付けるとエラー", body: []rawschema.VehicleBodyTile{tile(0, 0, "wheel", "wheel")}, wantErr: errVehiclePartLocationTaken},
		{name: "先頭のマスが位置に無いとエラー", body: []rawschema.VehicleBodyTile{tile(0, 1), tile(0, 0)}, wantErr: errVehicleBodyOrigin},
		{name: "マスが重なるとエラー", body: []rawschema.VehicleBodyTile{tile(0, 0), tile(0, 0)}, wantErr: errVehicleBodyOverlap},
		{name: "斜めにしか接しないマスがあるとエラー", body: []rawschema.VehicleBodyTile{tile(0, 0), tile(1, 1)}, wantErr: errVehicleBodyDisconnected},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateVehicles(rawschema.Raws{Items: items, Vehicles: &[]rawschema.Vehicle{{Id: "bicycle", Body: tt.body}}})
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
	zone := func(g rawschema.TileId) *[]rawschema.ScatterZone {
		return &[]rawschema.ScatterZone{{Id: "wild", Ground: g}}
	}
	tests := []struct {
		name    string
		raws    rawschema.Raws
		wantErr error
	}{
		{name: "土の地面の下地は通る", raws: rawschema.Raws{Tiles: tiles, ScatterZones: zone("dirt"), Dungeons: &[]rawschema.Dungeon{{Id: "forest", Ground: new(rawschema.TileId("dirt"))}, {Id: "cave"}}}},
		{name: "区分の下地が土でなければエラー", raws: rawschema.Raws{Tiles: tiles, ScatterZones: zone("floor")}, wantErr: errGroundNotEarth},
		{name: "ダンジョンの下地が土でなければエラー", raws: rawschema.Raws{Tiles: tiles, ScatterZones: zone("dirt"), Dungeons: &[]rawschema.Dungeon{{Id: "forest", Ground: new(rawschema.TileId("floor"))}}}, wantErr: errGroundNotEarth},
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
		t.Run("地区 "+string(missing)+" だけ基本施設が無いとエラー", func(t *testing.T) {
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

	campus := &[]rawschema.District{{Id: "lab_campus", Spacing: 30, Separation: 4, Pattern: rawschema.DistrictPatternRows, Layers: rowsLayers, Fence: new(rawschema.PropId("fence")), Sizes: []rawschema.DistrictSize{{W: 7, H: 6, Weight: 1}}}}
	zones := []rawschema.FacilityZone{
		{Zone: "campus_gate", Weight: 1, MinSpan: 1},
		{Zone: "campus_inner", Weight: 1, MinSpan: 1},
	}
	raws := rawschema.Raws{Districts: campus, Facilities: &[]rawschema.Facility{{Id: "lab", Zones: zones}}}
	require.ErrorIs(t, validateZoneBaseFacilities(raws), errZoneNoBaseFacility, "閉鎖区画の施設が無い")

	raws.Facilities = &[]rawschema.Facility{{Id: "lab", Zones: zones}, {Id: "lab_quarantine", Zones: []rawschema.FacilityZone{{Zone: "campus_quarantine", Weight: 1, MinSpan: 1}}}}
	require.NoError(t, validateZoneBaseFacilities(raws))
	landmark := rawschema.FacilityId("lab_quarantine")
	(*raws.Districts)[0].Landmark = &landmark
	require.ErrorIs(t, validateZoneBaseFacilities(raws), errZoneNoBaseFacility, "主の施設は地区の基本施設に数えない")
}

func TestValidateDistricts(t *testing.T) {
	t.Parallel()

	district := func(h int) rawschema.Raws {
		return rawschema.Raws{Districts: &[]rawschema.District{{Id: "town", Spacing: 7, Separation: 2, Pattern: rawschema.DistrictPatternRings, Layers: ringsLayers, Sizes: []rawschema.DistrictSize{{W: 2, H: 2, Weight: 1}, {W: 5, H: h, Weight: 1}}}}}
	}
	require.NoError(t, validateDistricts(district(5)), "高さが spacing - separation ちょうどなら収まる")
	require.ErrorIs(t, validateDistricts(district(6)), errDistrictSizeOutOfSlot)

	campus := func(h int) rawschema.Raws {
		return rawschema.Raws{Districts: &[]rawschema.District{{Id: "lab_campus", Spacing: 30, Separation: 4, Pattern: rawschema.DistrictPatternRows, Layers: rowsLayers, Fence: new(rawschema.PropId("fence")), Sizes: []rawschema.DistrictSize{{W: 7, H: h, Weight: 1}}}}}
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
		{"ringsの層が3つ", rawschema.DistrictPatternRings, []rawschema.DistrictLayer{{Zones: zone}, {Zones: zone}, {Zones: zone}}, errDistrictLayers},
		{"ringsが行の数を書く", rawschema.DistrictPatternRings, []rawschema.DistrictLayer{{Zones: zone, Rows: new(1)}, {Zones: zone}}, errDistrictLayers},
		{"rowsは残りの層が1つ", rawschema.DistrictPatternRows, rowsLayers, nil},
		{"rowsが1層", rawschema.DistrictPatternRows, []rawschema.DistrictLayer{{Zones: zone}}, nil},
		{"rowsに残りの層が無い", rawschema.DistrictPatternRows, []rawschema.DistrictLayer{{Zones: zone, Rows: new(1)}, {Zones: zone, Rows: new(1)}}, errDistrictLayers},
		{"rowsに残りの層が2つ", rawschema.DistrictPatternRows, []rawschema.DistrictLayer{{Zones: zone}, {Zones: zone}}, errDistrictLayers},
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
		{"リージョンの目印の重みが0", func(r *rawschema.Raws) { (*r.Regions)[0].Landmarks[0].Weight = 0 }, "regions.0.landmarks.0.weight"},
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
			wantErr: errDistrictSizeOutOfSlot,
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

	landmark := rawschema.FacilityId("armory")
	layers := []rawschema.DistrictLayer{{Zones: []rawschema.ZoneId{"military_armory"}}}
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

func TestValidateDistrictLayers_塀を巡らせる区域は施設を建てないチャンクを持たない(t *testing.T) {
	t.Parallel()
	zone := []rawschema.ZoneId{"downtown"}
	fence := new(rawschema.PropId("fence"))

	err := validateDistrictLayers(&rawschema.District{Id: "d", Pattern: rawschema.DistrictPatternRings, Fence: fence, Layers: []rawschema.DistrictLayer{{Zones: zone, Lots: new(2)}, {Zones: zone}}})
	require.ErrorIs(t, err, errDistrictFenceWithGaps)
}

func TestValidateLakeFacilityFootprints_湖に接する区域の地区の施設は主の施設のほかは1チャンクだけ(t *testing.T) {
	t.Parallel()
	zone := []rawschema.ZoneId{"lake_shore"}
	districts := []rawschema.District{{Id: "lake", Shore: new(true), Landmark: new(rawschema.FacilityId("dam")), Layers: []rawschema.DistrictLayer{{Zones: zone}}}}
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

	tests := []struct {
		name    string
		raws    rawschema.Raws
		wantErr error
	}{
		{
			name: "地図記号の表が無ければ施設があっても問わない",
			raws: rawschema.Raws{Facilities: &[]rawschema.Facility{{Id: "hospital"}}},
		},
		{
			name: "施設・集落の記号が揃っていれば通る",
			raws: rawschema.Raws{
				MapGlyphs: &[]rawschema.MapGlyph{
					{Id: "hospital", Glyph: "H"},
					{Id: "village", Glyph: "V"},
				},
				Facilities:  &[]rawschema.Facility{{Id: "hospital"}},
				Settlements: &[]rawschema.Settlement{{Id: "village"}},
			},
		},
		{
			name: "マルチバイトの1文字は通る",
			raws: rawschema.Raws{MapGlyphs: &[]rawschema.MapGlyph{{Id: "hospital", Glyph: "病"}}},
		},
		{
			name:    "空の記号はエラー",
			raws:    rawschema.Raws{MapGlyphs: &[]rawschema.MapGlyph{{Id: "hospital", Glyph: ""}}},
			wantErr: errMapGlyphNotSingleRune,
		},
		{
			name: "同じ記号を2つの行が使うとエラー",
			raws: rawschema.Raws{MapGlyphs: &[]rawschema.MapGlyph{
				{Id: "hospital", Glyph: "H"},
				{Id: "harbor", Glyph: "H"},
			}},
			wantErr: errMapGlyphDuplicate,
		},
		{
			name: "施設に記号が無いとエラー",
			raws: rawschema.Raws{
				MapGlyphs:  &[]rawschema.MapGlyph{{Id: "tower", Glyph: "T"}},
				Facilities: &[]rawschema.Facility{{Id: "hospital"}},
			},
			wantErr: errMapGlyphMissing,
		},
		{
			name: "集落に記号が無いとエラー",
			raws: rawschema.Raws{
				MapGlyphs:   &[]rawschema.MapGlyph{{Id: "hospital", Glyph: "H"}},
				Settlements: &[]rawschema.Settlement{{Id: "village"}},
			},
			wantErr: errMapGlyphMissing,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateMapGlyphReferences(tt.raws)
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestValidateRegions(t *testing.T) {
	t.Parallel()

	regions := func(rows ...rawschema.Region) *[]rawschema.Region { return &rows }
	districts := func(ids ...rawschema.DistrictId) *[]rawschema.District {
		out := make([]rawschema.District, len(ids))
		for i, id := range ids {
			out[i] = rawschema.District{Id: id}
		}
		return &out
	}
	once := func(ds *[]rawschema.District) *[]rawschema.District {
		(*ds)[0].Once = new(true)
		return ds
	}
	tests := []struct {
		name    string
		raws    rawschema.Raws
		wantErr error
	}{
		{
			name: "リージョンの表が無ければ問わない",
			raws: rawschema.Raws{Districts: districts("town")},
		},
		{
			name: "段が危険度1から隙間なく続き、一番北の段だけ範囲を省けば通る",
			raws: rawschema.Raws{
				Districts: once(districts("launch", "town", "farm")),
				Regions: regions(
					rawschema.Region{Id: "a", MinDanger: 1, MaxDanger: new(3), Districts: []rawschema.DistrictId{"town"}},
					rawschema.Region{Id: "b", MinDanger: 1, MaxDanger: new(3), Districts: []rawschema.DistrictId{"farm"}},
					rawschema.Region{Id: "c", MinDanger: 4, Districts: []rawschema.DistrictId{"launch"}},
				),
			},
		},
		{
			name: "危険度1から始まらなければエラー",
			raws: rawschema.Raws{
				Districts: districts("town"),
				Regions:   regions(rawschema.Region{Id: "a", MinDanger: 2, Districts: []rawschema.DistrictId{"town"}}),
			},
			wantErr: errRegionStageGap,
		},
		{
			name: "段の間に隙間があればエラー",
			raws: rawschema.Raws{
				Districts: districts("town"),
				Regions: regions(
					rawschema.Region{Id: "a", MinDanger: 1, MaxDanger: new(3), Districts: []rawschema.DistrictId{"town"}},
					rawschema.Region{Id: "b", MinDanger: 5, Districts: []rawschema.DistrictId{"town"}},
				),
			},
			wantErr: errRegionStageGap,
		},
		{
			name: "範囲が重なればエラー",
			raws: rawschema.Raws{
				Districts: districts("town"),
				Regions: regions(
					rawschema.Region{Id: "a", MinDanger: 1, MaxDanger: new(3), Districts: []rawschema.DistrictId{"town"}},
					rawschema.Region{Id: "b", MinDanger: 3, Districts: []rawschema.DistrictId{"town"}},
				),
			},
			wantErr: errRegionStageGap,
		},
		{
			name: "一番北の段が範囲を持てばエラー",
			raws: rawschema.Raws{
				Districts: districts("town"),
				Regions:   regions(rawschema.Region{Id: "a", MinDanger: 1, MaxDanger: new(3), Districts: []rawschema.DistrictId{"town"}}),
			},
			wantErr: errRegionStageOpen,
		},
		{
			name: "どのリージョンにも入らない区域があればエラー",
			raws: rawschema.Raws{
				Districts: districts("town", "farm"),
				Regions:   regions(rawschema.Region{Id: "a", MinDanger: 1, Districts: []rawschema.DistrictId{"town"}}),
			},
			wantErr: errDistrictWithoutRegion,
		},
		{
			name: "一度だけ出る区域が先頭の行に無ければエラー",
			raws: rawschema.Raws{
				Districts: &[]rawschema.District{{Id: "town"}, {Id: "launch", Once: new(true)}},
				Regions:   regions(rawschema.Region{Id: "a", MinDanger: 1, Districts: []rawschema.DistrictId{"town", "launch"}}),
			},
			wantErr: errOnceDistrict,
		},
		{
			name: "一度だけ出る区域が2つあればエラー",
			raws: rawschema.Raws{
				Districts: &[]rawschema.District{{Id: "launch", Once: new(true)}, {Id: "port", Once: new(true)}},
				Regions:   regions(rawschema.Region{Id: "a", MinDanger: 1, Districts: []rawschema.DistrictId{"launch", "port"}}),
			},
			wantErr: errOnceDistrict,
		},
		{
			name: "一度だけ出る区域が一番北でない段にもあればエラー",
			raws: rawschema.Raws{
				Districts: once(districts("launch", "town")),
				Regions: regions(
					rawschema.Region{Id: "a", MinDanger: 1, MaxDanger: new(3), Districts: []rawschema.DistrictId{"town", "launch"}},
					rawschema.Region{Id: "b", MinDanger: 4, Districts: []rawschema.DistrictId{"launch"}},
				),
			},
			wantErr: errOnceDistrict,
		},
		{
			name: "一度だけ出る区域が一番北の段の片方のリージョンに無ければエラー",
			raws: rawschema.Raws{
				Districts: once(districts("launch", "town")),
				Regions: regions(
					rawschema.Region{Id: "a", MinDanger: 1, Districts: []rawschema.DistrictId{"launch"}},
					rawschema.Region{Id: "b", MinDanger: 1, Districts: []rawschema.DistrictId{"town"}},
				),
			},
			wantErr: errOnceDistrict,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := validateRegions(tt.raws)
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestValidateBiomes(t *testing.T) {
	t.Parallel()

	variantsOf := func(bs []rawschema.Biome) *[]rawschema.BiomeVariant {
		out := make([]rawschema.BiomeVariant, len(bs))
		for i, b := range bs {
			out[i] = rawschema.BiomeVariant{Id: rawschema.BiomeVariantId(b.Id), Biome: b.Id, Weight: 1}
		}
		return &out
	}
	tests := []struct {
		name    string
		biomes  []rawschema.Biome
		noVar   bool
		wantErr error
	}{
		{name: "気温と降水の範囲がちょうど覆えば通る", biomes: []rawschema.Biome{
			{Id: "warm_dry", MinTemp: new(0), MaxPrecip: new(300)},
			{Id: "warm_wet", MinTemp: new(0), MinPrecip: new(300)},
			{Id: "cold", MaxTemp: new(0)},
			{Id: "alpine", MinElevation: new(1500)},
		}},
		{name: "気温の間に隙間があるとエラー", biomes: []rawschema.Biome{
			{Id: "warm", MinTemp: new(1)},
			{Id: "cold", MaxTemp: new(0)},
		}, wantErr: errBiomeRangeGap},
		{name: "降水の間に隙間があるとエラー", biomes: []rawschema.Biome{
			{Id: "dry", MaxPrecip: new(300)},
			{Id: "wet", MinPrecip: new(400)},
		}, wantErr: errBiomeRangeGap},
		{name: "範囲が重なるとエラー", biomes: []rawschema.Biome{
			{Id: "warm", MinTemp: new(0)},
			{Id: "cold", MaxTemp: new(1)},
		}, wantErr: errBiomeRangeOverlap},
		{name: "降水の範囲が重なるとエラー", biomes: []rawschema.Biome{
			{Id: "dry", MaxPrecip: new(400)},
			{Id: "wet", MinPrecip: new(300)},
		}, wantErr: errBiomeRangeOverlap},
		{name: "下限が上限より小さくないとエラー", biomes: []rawschema.Biome{
			{Id: "odd", MinTemp: new(5), MaxTemp: new(5)},
		}, wantErr: errBiomeRangeReversed},
		{name: "標高の下限を持つ行が範囲を持つとエラー", biomes: []rawschema.Biome{
			{Id: "alpine", MinElevation: new(1500), MaxTemp: new(0)},
		}, wantErr: errBiomeElevationWithRange},
		{name: "範囲の行が無く標高の行だけならエラー", biomes: []rawschema.Biome{
			{Id: "alpine", MinElevation: new(1500)},
		}, wantErr: errBiomeRangeGap},
		{name: "標高の行の下限が重なるとエラー", biomes: []rawschema.Biome{
			{Id: "all"},
			{Id: "alpine", MinElevation: new(1500)},
			{Id: "glacier", MinElevation: new(1500)},
		}, wantErr: errBiomeElevationDuplicate},
		{name: "表が空なら通る"},
		{name: "違いを持たない生物群系はエラー", biomes: []rawschema.Biome{{Id: "all"}}, noVar: true, wantErr: errBiomeNoVariant},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raws := rawschema.Raws{Biomes: &tt.biomes, BiomeVariants: variantsOf(tt.biomes)}
			if tt.noVar {
				raws.BiomeVariants = nil
			}
			err := validateBiomes(raws)
			if tt.wantErr == nil {
				require.NoError(t, err)
				return
			}
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}
