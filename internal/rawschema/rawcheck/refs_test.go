package rawcheck_test

import (
	"testing"

	"github.com/kijimaD/ruins/internal/rawschema"
	"github.com/kijimaD/ruins/internal/rawschema/rawcheck"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// makeRefRaws は参照する側とされる側の行を表ごとに持ち、検証を通る raws を作り、mutate で崩す
func makeRefRaws(mutate func(*rawschema.Raws)) rawschema.Raws {
	render := func(key string) rawschema.SpriteRender {
		return rawschema.SpriteRender{SpriteSheetName: "field", SpriteKey: key, Depth: rawschema.SpriteDepthFloor}
	}
	tile := func(id string, spawn *rawschema.TileSpawn) rawschema.Tile {
		return rawschema.Tile{Id: rawschema.TileId(id), Name: id, Description: id, SpriteRender: render(id), Spawn: spawn}
	}
	raws := rawschema.Raws{
		ToolCategories: &[]rawschema.ToolCategory{{Id: "mining", Name: "Mining"}},
		AmmoKinds:      &[]rawschema.AmmoKind{{Id: "9mm"}},
		CrashSites:     &[]rawschema.CrashSite{{Id: "house", Weight: 1, Road: new(rawschema.RoadId("lane"))}},
		Biomes:         &[]rawschema.Biome{{Id: "tundra", Color: rawschema.PaletteColorWhite}},
		BiomeVariants:  &[]rawschema.BiomeVariant{{Id: "tundra", Biome: "tundra", Weight: 1}},
		Zones:          &[]rawschema.Zone{{Id: "residential"}, {Id: "downtown"}},
		FoliageEffects: &[]rawschema.Foliage{{Id: "grass", TempModifier: -1}},
		Materials:      &[]rawschema.Material{{Id: "metal", Name: "Metal", Disassembly: &rawschema.MaterialDisassembly{Item: "iron", PerWeight: "1 kg"}}},
		Recipes:        &[]rawschema.Recipe{{Id: "iron", Name: "Iron", Requires: rawschema.Requirements{Inputs: &[]rawschema.RecipeInput{{Id: "iron", Amount: 1}}}}},
		Items: &[]rawschema.Item{{
			Id: "iron", Name: "Iron", Description: "Iron", SpriteSheetName: "field", SpriteKey: "iron",
			Consumable: &rawschema.Consumable{TargetGroup: rawschema.TargetGroupALLY, TargetNum: rawschema.SINGLE},
			Melee:      &rawschema.Melee{Accuracy: 100, Damage: 1, AttackCount: 1, AttackCategory: rawschema.AttackCategoryFist, Element: rawschema.ElementNONE, TargetGroup: rawschema.TargetGroupENEMY, TargetNum: rawschema.SINGLE},
			Charge:     &rawschema.Charge{Max: 150},
			Remedy:     &rawschema.Remedy{Treats: []rawschema.ConditionTypeName{"fracture"}, Potency: 1},
			Book:       &rawschema.Book{TotalEffort: 1, Skill: &rawschema.SkillBook{TargetSkill: "sword", MaxLevel: 1}},
		}},
		Vehicles: &[]rawschema.Vehicle{{
			Id: "cube", Name: "Cube", Description: "Cube", FrameSpriteKey: "iron", Body: []rawschema.VehicleBodyTile{{Parts: &[]rawschema.ItemId{"iron"}}},
		}},
		Members: &[]rawschema.Member{{
			Id: "slime", Name: "Slime", SpriteSheetName: "field", SpriteKey: "slime",
			CommandTableId: new(rawschema.CommandTableId("fists")),
			DropTableId:    new(rawschema.DropTableId("remains")),
			RemainsId:      new(rawschema.RemainsId("splinters")),
			Dialog:         &rawschema.Dialog{MessageKey: "greeting"},
			StartingEquips: &[]rawschema.ProfessionEquip{{Name: "iron", Slot: rawschema.EquipSlotHAND1}},
			StartingItems:  &[]rawschema.ProfessionItem{{Name: "iron", Count: 1}},
			Stock:          &[]rawschema.ProfessionItem{{Name: "iron", Count: 1}},
		}},
		BodyAttacks:     &[]rawschema.BodyAttack{{Id: "punch", Name: "Punch", Melee: rawschema.Melee{Accuracy: 100, Damage: 1, AttackCount: 1, AttackCategory: rawschema.AttackCategoryFist, Element: rawschema.ElementNONE, TargetGroup: rawschema.TargetGroupENEMY, TargetNum: rawschema.SINGLE}}},
		CommandTables:   &[]rawschema.CommandTable{{Id: "fists", Name: "Fists", Entries: []rawschema.CommandTableEntry{{BodyAttack: new(rawschema.BodyAttackId("punch")), Weight: 1}, {Item: new(rawschema.ItemId("iron")), Weight: 1}}}},
		DropTables:      &[]rawschema.DropTable{{Id: "remains", Name: "Remains", Entries: []rawschema.DropTableEntry{{Id: "iron", Weight: 1}}}},
		ItemGroups:      &[]rawschema.ItemGroup{{Id: "junk", Name: "Junk", Entries: []rawschema.ItemGroupEntry{{Id: "iron", Weight: 1, Pack: "1d1"}}}},
		ItemCollections: &[]rawschema.ItemCollection{{Id: "scraps", Name: "Scraps", Entries: []rawschema.ItemCollectionEntry{{Id: "iron", Chance: 50, Pack: "1d1"}}}},
		ItemTables:      &[]rawschema.ItemTable{{Id: "chest", Name: "Chest", Entries: []rawschema.ItemTableEntry{{Id: "junk"}, {Id: "scraps"}}}},
		EnemyTables:     &[]rawschema.EnemyTable{{Id: "wild", Name: "Wild", Entries: []rawschema.EnemyTableEntry{{Id: "slime", Weight: 1, Pack: "1d1"}}}},
		Facilities: &[]rawschema.Facility{{
			Id: "house", EnemyTable: "wild",
			Zones: []rawschema.FacilityZone{{Zone: "residential", Weight: 1}},
		}},
		Districts: &[]rawschema.District{{
			Id: "town", Name: "Town", Spacing: 7, Separation: 2, Pattern: rawschema.DistrictPatternRings, Layers: []rawschema.DistrictLayer{{Zones: []rawschema.ZoneId{"residential"}}, {Zones: []rawschema.ZoneId{"downtown"}}}, Landmark: new(rawschema.FacilityId("house")),
			Street: new(rawschema.TileId("floor")), Verge: new(rawschema.TileId("floor")), StreetEnemies: "1d2", Road: new(rawschema.RoadId("lane")),
			Sizes: []rawschema.DistrictSize{{W: 2, H: 2, Weight: 1}},
		}},
		Regions: &[]rawschema.Region{{
			Id: "plain", MinDanger: 1, Weight: 1, Districts: []rawschema.DistrictId{"town"},
			Landmarks: []rawschema.RegionLandmark{{Landmark: "house", Weight: 1}}, Wild: "meadow", Roadside: "meadow",
		}},
		Remains: &[]rawschema.Remains{{Id: "splinters", Name: "Splinters", SpriteSheetName: "field", SpriteKeys: []rawschema.SpriteKey{"debris"}}},
		Decors:  &[]rawschema.Decor{{Id: "moss", Name: "Moss", SpriteRender: render("moss")}},
		PointFeatures: &[]rawschema.PointFeature{
			{Id: rawschema.PointFeatureKindSettlement, Spacing: 3, Separation: 1, Salt: 1},
		},
		RoadNetwork: &rawschema.RoadNetwork{Trunk: "lane", SpanRows: 6},
		Roads:       &[]rawschema.Road{{Id: "lane", Tile: "floor", Width: 3, Sidewalk: &rawschema.Sidewalk{Tile: "floor", Width: 1}}},
		ScatterZones: &[]rawschema.ScatterZone{{
			Id: "meadow", Ground: "floor", LootGroup: "junk",
			Entries: []rawschema.ScatterEntry{
				{Ref: "", Weight: 1},
				{Ref: "bed", Weight: 1, Satellites: &[]rawschema.PropSpot{{Name: "bed"}}},
			},
			Grass: []rawschema.GroundCoverEntry{{Ref: "moss", Weight: 1}},
			Soil:  []rawschema.GroundCoverEntry{{Ref: "moss", Weight: 1}},
		}},
		MapGlyphs: &[]rawschema.MapGlyph{{Id: "house", Glyph: "h", Name: "House", Color: rawschema.PaletteColorGray6}},
		Props: &[]rawschema.Prop{{
			Id: "bed", Name: "Bed", Description: "Bed", SpriteRender: render("bed"),
			Hp:           new(rawschema.HitPoints(1)),
			RemainsId:    new(rawschema.RemainsId("splinters")),
			EnemySpawner: &rawschema.EnemySpawnerRaw{EnemyTable: "wild", Facility: "house"},
			Disassembly: &rawschema.Disassembly{
				Yields: []rawschema.DisassemblyYield{{Id: "iron", Count: "1d1"}},
				Bonus:  &[]rawschema.DisassemblyBonus{{Id: "iron", Count: "1d1"}},
			},
		}},
		Conditions: &[]rawschema.Condition{{Id: "fracture", Name: "Fracture", Description: "Fracture", Parts: &[]rawschema.BodyPartId{"arm"}}},
		BodyParts:  &[]rawschema.BodyPart{{Id: "arm", Name: "Arm", HitWeight: 1, BodyFunc: rawschema.BodyFuncManipulation}},
		Skills: &[]rawschema.Skill{{
			Id: "sword", Name: "Sword", Summary: "Sword", GainedBy: "Sword", Effect: "Sword", Ability: rawschema.Str, Category: "combat",
			Proficiencies: &[]rawschema.SkillProficiency{{Id: rawschema.ProficiencyIdSwordDamage}},
		}},
		SkillCategories: &[]rawschema.SkillCategory{{Id: "combat", Name: "Combat"}},
		AttackTypes: &[]rawschema.AttackType{{
			Id: rawschema.AttackCategorySword, Name: "Sword", Range: rawschema.AttackRangeMelee, Injury: "fracture",
			Skill: "sword", Damage: rawschema.ProficiencyIdSwordDamage, Accuracy: rawschema.ProficiencyIdSwordAccuracy,
		}},
		Professions: &[]rawschema.Profession{{
			Id: "soldier", Name: "Soldier", Description: "Soldier",
			Skills: &[]rawschema.ProfessionSkill{{Id: "sword"}},
			Items:  []rawschema.ProfessionItem{}, Equips: []rawschema.ProfessionEquip{},
		}},
		Dungeons: &[]rawschema.Dungeon{{
			Id: "forest", Name: "Forest", Description: "Forest", ImageKey: "forest", EnemyTable: "wild", ItemTable: "chest",
			Planners:   []rawschema.DungeonPlannerWeight{{Id: "cave", Weight: 1}},
			EnemyCount: rawschema.RandInt{Base: 1, Spread: 1}, ItemCount: rawschema.RandInt{Base: 1, Spread: 1},
			NextPortal: "bed", PrevPortal: "bed",
		}},
		Settlements: &[]rawschema.Settlement{{Id: "dwelling", Weight: 1, Facility: "house", Road: new(rawschema.RoadId("lane"))}},
		Dialogues:   &[]rawschema.Dialogue{{Id: "greeting", Pages: []rawschema.DialoguePage{"Hi."}}},
		Tiles:       &[]rawschema.Tile{tile("floor", &rawschema.TileSpawn{Tile: new(rawschema.TileId("wall"))}), tile("wall", nil)},
		Layouts: &[]rawschema.Layout{{
			Id: "cave", Tiles: rawschema.LayoutTiles{Floor: "floor", Wall: "wall", Void: "wall"},
			Start: "noise", Steps: []rawschema.StepId{"widen", "trail"},
		}},
		NoiseStarts:    &[]rawschema.NoiseStart{{Id: "noise", WallChance: 0.3}},
		TemplateStarts: &[]rawschema.TemplateStart{{Id: "town", Template: "town"}},
		WidenSteps:     &[]rawschema.WidenStep{{Id: "widen", Chance: 0.3}},
		DoorSteps:      &[]rawschema.DoorStep{{Id: "doors", Chance: 0.8, PropId: "bed"}},
		TrailSteps:     &[]rawschema.TrailStep{{Id: "trail", Tile: "floor"}},
	}
	mutate(&raws)
	return raws
}

func TestValidate_参照先がそろえば通る(t *testing.T) {
	t.Parallel()
	require.NoError(t, rawcheck.Validate(makeRefRaws(func(*rawschema.Raws) {})))
}

func TestValidate_参照先の表を省いた参照の無い行は通る(t *testing.T) {
	t.Parallel()
	raws := rawschema.Raws{Members: &[]rawschema.Member{{Id: "slime", Name: "Slime", SpriteSheetName: "field", SpriteKey: "slime"}}}
	require.NoError(t, rawcheck.Validate(raws))
}

func TestValidate_参照先が無いと参照の位置で返す(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		mutate   func(*rawschema.Raws)
		wantPath string
	}{
		{"アイテムテーブルのグループ", func(r *rawschema.Raws) { (*r.ItemTables)[0].Entries[0].Id = "none" }, "itemTables.0.entries.0.id_ref"},
		{"アイテムテーブルのコレクション", func(r *rawschema.Raws) { (*r.ItemTables)[0].Entries[1].Id = "none" }, "itemTables.0.entries.1.id_ref"},
		{"アイテムグループのアイテム", func(r *rawschema.Raws) { (*r.ItemGroups)[0].Entries[0].Id = "none" }, "itemGroups.0.entries.0.id_ref"},
		{"アイテムコレクションのアイテム", func(r *rawschema.Raws) { (*r.ItemCollections)[0].Entries[0].Id = "none" }, "itemCollections.0.entries.0.id_ref"},
		{"敵テーブルの敵", func(r *rawschema.Raws) { (*r.EnemyTables)[0].Entries[0].Id = "none" }, "enemyTables.0.entries.0.id_ref"},
		{"コマンドテーブルの体の攻撃", func(r *rawschema.Raws) {
			(*r.CommandTables)[0].Entries[0].BodyAttack = new(rawschema.BodyAttackId("none"))
		}, "commandTables.0.entries.0.bodyAttack_ref"},
		{"コマンドテーブルの武器", func(r *rawschema.Raws) { (*r.CommandTables)[0].Entries[1].Item = new(rawschema.ItemId("none")) }, "commandTables.0.entries.1.item_ref"},
		{"コマンドテーブルの近接攻撃を持たない武器", func(r *rawschema.Raws) { (*r.Items)[0].Melee = nil }, "commandTables.0.entries.1.item_ref"},
		{"コマンドテーブルの体の攻撃と武器の両方", func(r *rawschema.Raws) { (*r.CommandTables)[0].Entries[0].Item = new(rawschema.ItemId("iron")) }, "commandTables.0.entries.0.itemAbsent"},
		{"コマンドテーブルの体の攻撃も武器も無い", func(r *rawschema.Raws) { (*r.CommandTables)[0].Entries[0].BodyAttack = nil }, "commandTables.0.entries.0.item"},
		{"ドロップテーブルの素材", func(r *rawschema.Raws) { (*r.DropTables)[0].Entries[0].Id = "none" }, "dropTables.0.entries.0.id_ref"},
		{"道具の分類", func(r *rawschema.Raws) {
			(*r.Items)[0].Tool = &rawschema.Tool{Categories: []rawschema.ToolCategoryId{"none"}, Grade: 1}
		}, "items.0.tool.categories_ref.0"},
		{"施設の地区", func(r *rawschema.Raws) { (*r.Facilities)[0].Zones[0].Zone = "none" }, "facilities.0.zones.0.zone_ref"},
		{"区域の層の地区", func(r *rawschema.Raws) { (*r.Districts)[0].Layers[1].Zones[0] = "none" }, "districts.0.layers.1.zones_ref.0"},
		{"湖の深い水のタイル", func(r *rawschema.Raws) {
			w := validWater()
			w.Deep = "none"
			(*r.Regions)[0].Lake = &rawschema.TerrainLake{Threshold: 0.5, Water: w}
		}, "regions.0.lake.water.deep_ref"},
		{"森の散布", func(r *rawschema.Raws) {
			(*r.Regions)[0].Forest = &rawschema.TerrainForest{Threshold: 0.5, Scatter: "none"}
		}, "regions.0.forest.scatter_ref"},
		{"層の散布", func(r *rawschema.Raws) {
			(*r.Districts)[0].Layers[0].Scatter = new(rawschema.ScatterZoneId("none"))
			(*r.Districts)[0].Layers[0].Lots = new(1)
		}, "districts.0.layers.0.scatter_ref"},
		{"アイテムの材質", func(r *rawschema.Raws) { (*r.Items)[0].Material = new(rawschema.MaterialId("none")) }, "itemMaterials_ref.iron"},
		{"タイルの植生", func(r *rawschema.Raws) { (*r.Tiles)[1].Foliage = new(rawschema.FoliageId("none")) }, "tiles.1.foliage_ref"},
		{"分解の道具の分類", func(r *rawschema.Raws) {
			(*r.Props)[0].Disassembly.ToolCategory = new(rawschema.ToolCategoryId("none"))
		}, "props.0.disassembly.toolCategory_ref"},
		{"弾の口径", func(r *rawschema.Raws) {
			(*r.Items)[0].Ammo = &rawschema.Ammo{AmmoTag: "none", DamageBonus: 1, AccuracyBonus: 1}
		}, "items.0.ammo.ammoTag_ref"},
		{"弾倉の口径", func(r *rawschema.Raws) {
			(*r.Items)[0].Fire = &rawschema.Fire{Accuracy: 100, Damage: 1, AttackCount: 1, AttackCategory: rawschema.AttackCategoryHandgun, Element: rawschema.ElementNONE, TargetGroup: rawschema.TargetGroupENEMY, TargetNum: rawschema.SINGLE, Cost: 100, Magazine: &rawschema.Magazine{Size: 1, ReloadEffort: 1, AmmoTag: "none"}}
		}, "items.0.fire.magazine.ammoTag_ref"},
		{"施設の敵テーブル", func(r *rawschema.Raws) { (*r.Facilities)[0].EnemyTable = "none" }, "facilities.0.enemyTable_ref"},
		{"リージョンの目印の施設", func(r *rawschema.Raws) { (*r.Regions)[0].Landmarks[0].Landmark = "none" }, "regions.0.landmarks.0.landmark_ref"},
		{"リージョンの区域", func(r *rawschema.Raws) { (*r.Regions)[0].Districts[0] = "none" }, "regions.0.districts_ref.0"},
		{"リージョンの野の散布", func(r *rawschema.Raws) { (*r.Regions)[0].Wild = "none" }, "regions.0.wild_ref"},
		{"リージョンの道沿いの散布", func(r *rawschema.Raws) { (*r.Regions)[0].Roadside = "none" }, "regions.0.roadside_ref"},
		{"区域の塀の家具", func(r *rawschema.Raws) { (*r.Districts)[0].Fence = new(rawschema.PropId("none")) }, "districts.0.fence_ref"},
		{"道のタイル", func(r *rawschema.Raws) { (*r.Roads)[0].Tile = "none" }, "roads.0.tile_ref"},
		{"道の歩道のタイル", func(r *rawschema.Raws) { (*r.Roads)[0].Sidewalk.Tile = "none" }, "roads.0.sidewalk.tile_ref"},
		{"道の両側の歩道が車道を残さない", func(r *rawschema.Raws) { (*r.Roads)[0].Sidewalk.Width = 2 }, "roads.0.sidewalk_fits"},
		{"道の歩道が中央線の列を食う", func(r *rawschema.Raws) {
			(*r.Roads)[0].Width = 4
			(*r.Roads)[0].CenterLine = &rawschema.StreetCenterLine{North: "floor", East: "floor", South: "floor", West: "floor"}
		}, "roads.0.centerLine_onRoadway"},
		{"幹線の道", func(r *rawschema.Raws) { r.RoadNetwork.Trunk = "none" }, "roadNetwork.trunk_ref"},
		{"区域へ向かう道", func(r *rawschema.Raws) { (*r.Districts)[0].Road = new(rawschema.RoadId("none")) }, "districts.0.road_ref"},
		{"集落へ向かう道", func(r *rawschema.Raws) { (*r.Settlements)[0].Road = new(rawschema.RoadId("none")) }, "settlements.0.road_ref"},
		{"スポナーの敵テーブル", func(r *rawschema.Raws) { (*r.Props)[0].EnemySpawner.EnemyTable = "none" }, "props.0.enemySpawner.enemyTable_ref"},
		{"スポナーの巣の施設", func(r *rawschema.Raws) { (*r.Props)[0].EnemySpawner.Facility = "none" }, "props.0.enemySpawner.facility_ref"},
		{"乗り物の部品", func(r *rawschema.Raws) { (*r.Vehicles)[0].Body[0].Parts = &[]rawschema.ItemId{"none"} }, "vehicles.0.body.0.parts_ref.0"},
		{"残骸が置き換わる乗り物", func(r *rawschema.Raws) { (*r.Props)[0].Wreck = &rawschema.Wreck{Vehicle: "none"} }, "props.0.wreck.vehicle_ref"},
		{"部品を付け外しするのに要る知識", func(r *rawschema.Raws) {
			(*r.Items)[0].Deployable = &rawschema.Deployable{Location: rawschema.PartLocationCenter,
				Mount: &rawschema.Requirements{Skills: &[]rawschema.SkillRequirement{{Id: "none", Level: 1}}},
			}
		}, "items.0.deployable.mount.skills.0.id_ref"},
		{"部品の働き", func(r *rawschema.Raws) {
			(*r.Items)[0].Deployable = &rawschema.Deployable{Location: rawschema.PartLocationUnder, Provides: &[]rawschema.PartRoleId{"none"}}
		}, "items.0.deployable.provides_ref.0"},
		{"運転に要る働き", func(r *rawschema.Raws) {
			(*r.Vehicles)[0].Drive = &[]rawschema.DriveRequirement{{Role: "none", Count: 1}}
		}, "vehicles.0.drive.0.role_ref"},
		{"扉を置く段の扉", func(r *rawschema.Raws) { (*r.DoorSteps)[0].PropId = "none" }, "doorSteps.0.propId_ref"},
		{"ダンジョンの次の階へのポータル", func(r *rawschema.Raws) { (*r.Dungeons)[0].NextPortal = "none" }, "dungeons.0.nextPortal_ref"},
		{"ダンジョンの上の階へのポータル", func(r *rawschema.Raws) { (*r.Dungeons)[0].PrevPortal = "none" }, "dungeons.0.prevPortal_ref"},
		{"墜落現場へ向かう道", func(r *rawschema.Raws) { (*r.CrashSites)[0].Road = new(rawschema.RoadId("none")) }, "crashSites.0.road_ref"},
		{"生物群系の違いの大分類", func(r *rawschema.Raws) { (*r.BiomeVariants)[0].Biome = "none" }, "biomeVariants.0.biome_ref"},
		{"計画区間の行数が集落のリージョンの行数で割り切れない", func(r *rawschema.Raws) { r.RoadNetwork.SpanRows = 4 }, "roadSpanRows_divisible.settlement"},
		{"散布ゾーンの下地のタイル", func(r *rawschema.Raws) { (*r.ScatterZones)[0].Ground = "none" }, "scatterZones.0.ground_ref"},
		{"散布ゾーンの戦利品グループ", func(r *rawschema.Raws) { (*r.ScatterZones)[0].LootGroup = "none" }, "scatterZones.0.lootGroup_ref"},
		{"区域の主の施設", func(r *rawschema.Raws) { (*r.Districts)[0].Landmark = new(rawschema.FacilityId("none")) }, "districts.0.landmark_ref"},
		{"区域の街路のタイル", func(r *rawschema.Raws) { (*r.Districts)[0].Street = new(rawschema.TileId("none")) }, "districts.0.street_ref"},
		{"区域の植え込みのタイル", func(r *rawschema.Raws) { (*r.Districts)[0].Verge = new(rawschema.TileId("none")) }, "districts.0.verge_ref"},
		{"区域の歩道のタイル", func(r *rawschema.Raws) { (*r.Districts)[0].Sidewalk = &rawschema.Sidewalk{Tile: "none", Width: 1} }, "districts.0.sidewalk.tile_ref"},
		{"区域の中央線のタイル", func(r *rawschema.Raws) {
			(*r.Districts)[0].CenterLine = &rawschema.StreetCenterLine{North: "none", East: "floor", South: "floor", West: "floor"}
		}, "districts.0.centerLine_ref.0"},
		{"散布の prop", func(r *rawschema.Raws) { (*r.ScatterZones)[0].Entries[1].Ref = "none" }, "scatterZones.0.entries.1.ref_ref"},
		{"散布の衛星の prop", func(r *rawschema.Raws) { (*(*r.ScatterZones)[0].Entries[1].Satellites)[0].Name = "none" }, "scatterZones.0.entries.1.satellites_ref.0"},
		{"草", func(r *rawschema.Raws) { (*r.ScatterZones)[0].Grass[0].Ref = "none" }, "scatterZones.0.grass_ref.0"},
		{"土の飾り", func(r *rawschema.Raws) { (*r.ScatterZones)[0].Soil[0].Ref = "none" }, "scatterZones.0.soil_ref.0"},
		{"member のコマンドテーブル", func(r *rawschema.Raws) { (*r.Members)[0].CommandTableId = new(rawschema.CommandTableId("none")) }, "members.0.commandTableId_ref"},
		{"member のドロップテーブル", func(r *rawschema.Raws) { (*r.Members)[0].DropTableId = new(rawschema.DropTableId("none")) }, "members.0.dropTableId_ref"},
		{"member の会話", func(r *rawschema.Raws) { (*r.Members)[0].Dialog.MessageKey = "none" }, "members.0.dialog.messageKey_ref"},
		{"member の初期装備", func(r *rawschema.Raws) { (*(*r.Members)[0].StartingEquips)[0].Name = "none" }, "members.0.startingEquips_ref.0"},
		{"member の初期アイテム", func(r *rawschema.Raws) { (*(*r.Members)[0].StartingItems)[0].Name = "none" }, "members.0.startingItems_ref.0"},
		{"member の在庫", func(r *rawschema.Raws) { (*(*r.Members)[0].Stock)[0].Name = "none" }, "members.0.stock_ref.0"},
		{"分解の産出", func(r *rawschema.Raws) { (*r.Props)[0].Disassembly.Yields[0].Id = "none" }, "props.0.disassembly.yields.0.id_ref"},
		{"分解のボーナス", func(r *rawschema.Raws) { (*(*r.Props)[0].Disassembly.Bonus)[0].Id = "none" }, "props.0.disassembly.bonus.0.id_ref"},
		{"member の跡", func(r *rawschema.Raws) { (*r.Members)[0].RemainsId = new(rawschema.RemainsId("none")) }, "members.0.remainsId_ref"},
		{"置物の跡", func(r *rawschema.Raws) { (*r.Props)[0].RemainsId = new(rawschema.RemainsId("none")) }, "props.0.remainsId_ref"},
		{"不調の部位", func(r *rawschema.Raws) { (*(*r.Conditions)[0].Parts)[0] = "tail" }, "conditions.0.parts_ref.0"},
		{"治療の対象", func(r *rawschema.Raws) { (*r.Items)[0].Remedy.Treats[0] = "bruise" }, "items.0.remedy.treats_ref.0"},
		{"材質の分解の戻し先", func(r *rawschema.Raws) { (*r.Materials)[0].Disassembly.Item = "none" }, "materials.0.disassembly.item_ref"},
		{"レシピの産物", func(r *rawschema.Raws) { (*r.Recipes)[0].Id = "none" }, "recipes.0.id_ref"},
		{"レシピの素材", func(r *rawschema.Raws) { (*(*r.Recipes)[0].Requires.Inputs)[0].Id = "none" }, "recipes.0.requires.inputs.0.id_ref"},
		{"レシピの道具の分類", func(r *rawschema.Raws) {
			(*r.Recipes)[0].Requires.Tools = &[]rawschema.ToolRequirement{{Category: "none", Grade: 1}}
		}, "recipes.0.requires.tools.0.category_ref"},
		{"置物の道具の分類", func(r *rawschema.Raws) {
			(*r.Props)[0].Tool = &rawschema.Tool{Categories: []rawschema.ToolCategoryId{"none"}, Grade: 1}
		}, "props.0.tool.categories_ref.0"},
		{"攻撃種別の怪我", func(r *rawschema.Raws) { (*r.AttackTypes)[0].Injury = "bruise" }, "attackTypes.0.injury_ref"},
		{"爆風に怪我を付ける", func(r *rawschema.Raws) {
			injury := (*r.AttackTypes)[0].Injury
			(*r.Items)[0].Throw = &rawschema.Throw{Damage: 1, Accuracy: 50, Blast: &rawschema.Blast{Radius: 1, Condition: &injury}}
		}, "items.0.throw.blast.condition_notInjury"},
		{"スキルのカテゴリ", func(r *rawschema.Raws) { (*r.Skills)[0].Category = "magic" }, "skills.0.category_ref"},
		{"本のスキル", func(r *rawschema.Raws) { (*r.Items)[0].Book.Skill.TargetSkill = "spear" }, "items.0.book.skill.targetSkill_ref"},
		{"攻撃の種類のスキル", func(r *rawschema.Raws) { (*r.AttackTypes)[0].Skill = "spear" }, "attackTypes.0.skill_ref"},
		{"道具の分類のスキル", func(r *rawschema.Raws) { (*r.ToolCategories)[0].Skill = new(rawschema.SkillId("spear")) }, "toolCategories.0.skill_ref"},
		{"職業のスキル", func(r *rawschema.Raws) { (*(*r.Professions)[0].Skills)[0].Id = "spear" }, "professions.0.skills.0.id_ref"},
		{"ダンジョンの敵テーブル", func(r *rawschema.Raws) { (*r.Dungeons)[0].EnemyTable = "none" }, "dungeons.0.enemyTable_ref"},
		{"ダンジョンのアイテムテーブル", func(r *rawschema.Raws) { (*r.Dungeons)[0].ItemTable = "none" }, "dungeons.0.itemTable_ref"},
		{"ダンジョンの間取り", func(r *rawschema.Raws) { (*r.Dungeons)[0].Planners[0].Id = "none" }, "dungeons.0.planners.0.id_ref"},
		{"間取りのタイル", func(r *rawschema.Raws) { (*r.Layouts)[0].Tiles.Void = "none" }, "layouts.0.tiles.void_ref"},
		{"間取りの最初の段", func(r *rawschema.Raws) { (*r.Layouts)[0].Start = "none" }, "layouts.0.start_ref"},
		{"間取りの中の段", func(r *rawschema.Raws) { (*r.Layouts)[0].Steps[1] = "none" }, "layouts.0.steps_ref.1"},
		{"小道の段のタイル", func(r *rawschema.Raws) { (*r.TrailSteps)[0].Tile = "none" }, "trailSteps.0.tile_ref"},
		{"集落の施設", func(r *rawschema.Raws) { (*r.Settlements)[0].Facility = "none" }, "settlements.0.facility_ref"},
		{"タイルの生成の仕様", func(r *rawschema.Raws) { (*r.Tiles)[0].Spawn.Tile = new(rawschema.TileId("none")) }, "tileSpawns_ref.floor"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var ce *rawcheck.Error
			require.ErrorAs(t, rawcheck.Validate(makeRefRaws(tt.mutate)), &ce)
			assert.Equal(t, []string{tt.wantPath}, ce.Paths())
		})
	}
}

func TestValidate_idが重複すると重複のidの位置で返す(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		mutate   func(*rawschema.Raws)
		wantPath string
	}{
		{"体の攻撃", func(r *rawschema.Raws) { *r.BodyAttacks = append(*r.BodyAttacks, (*r.BodyAttacks)[0]) }, "bodyAttackIds_unique.punch"},
		{"アイテム", func(r *rawschema.Raws) { *r.Items = append(*r.Items, (*r.Items)[0]) }, "itemIds_unique.iron"},
		{"道", func(r *rawschema.Raws) { *r.Roads = append(*r.Roads, (*r.Roads)[0]) }, "roadIds_unique.lane"},
		{"レシピ", func(r *rawschema.Raws) { *r.Recipes = append(*r.Recipes, (*r.Recipes)[0]) }, "recipeIds_unique.iron"},
		{"メンバー", func(r *rawschema.Raws) { *r.Members = append(*r.Members, (*r.Members)[0]) }, "memberIds_unique.slime"},
		{"コマンドテーブル", func(r *rawschema.Raws) { *r.CommandTables = append(*r.CommandTables, (*r.CommandTables)[0]) }, "commandTableIds_unique.fists"},
		{"ドロップテーブル", func(r *rawschema.Raws) { *r.DropTables = append(*r.DropTables, (*r.DropTables)[0]) }, "dropTableIds_unique.remains"},
		{"アイテムテーブル", func(r *rawschema.Raws) { *r.ItemTables = append(*r.ItemTables, (*r.ItemTables)[0]) }, "itemTableIds_unique.chest"},
		{"敵テーブル", func(r *rawschema.Raws) { *r.EnemyTables = append(*r.EnemyTables, (*r.EnemyTables)[0]) }, "enemyTableIds_unique.wild"},
		{"墜落現場", func(r *rawschema.Raws) { *r.CrashSites = append(*r.CrashSites, (*r.CrashSites)[0]) }, "crashSiteIds_unique.house"},
		{"生物群系", func(r *rawschema.Raws) { *r.Biomes = append(*r.Biomes, (*r.Biomes)[0]) }, "biomeIds_unique.tundra"},
		{"生物群系の違い", func(r *rawschema.Raws) { *r.BiomeVariants = append(*r.BiomeVariants, (*r.BiomeVariants)[0]) }, "biomeVariantIds_unique.tundra"},
		{"職業", func(r *rawschema.Raws) { *r.Professions = append(*r.Professions, (*r.Professions)[0]) }, "professionIds_unique.soldier"},
		{"タイル", func(r *rawschema.Raws) { *r.Tiles = append(*r.Tiles, (*r.Tiles)[0]) }, "tileIds_unique.floor"},
		{"置物", func(r *rawschema.Raws) { *r.Props = append(*r.Props, (*r.Props)[0]) }, "propIds_unique.bed"},
		{"施設", func(r *rawschema.Raws) { *r.Facilities = append(*r.Facilities, (*r.Facilities)[0]) }, "facilityIds_unique.house"},
		{"リージョン", func(r *rawschema.Raws) { *r.Regions = append(*r.Regions, (*r.Regions)[0]) }, "regionIds_unique.plain"},
		{"跡", func(r *rawschema.Raws) { *r.Remains = append(*r.Remains, (*r.Remains)[0]) }, "remainsIds_unique.splinters"},
		{"地面の飾り", func(r *rawschema.Raws) { *r.Decors = append(*r.Decors, (*r.Decors)[0]) }, "decorIds_unique.moss"},
		{"散布ゾーン", func(r *rawschema.Raws) { *r.ScatterZones = append(*r.ScatterZones, (*r.ScatterZones)[0]) }, "scatterZoneIds_unique.meadow"},
		{"地図記号", func(r *rawschema.Raws) { *r.MapGlyphs = append(*r.MapGlyphs, (*r.MapGlyphs)[0]) }, "mapGlyphIds_unique.house"},
		{"地区", func(r *rawschema.Raws) { *r.Zones = append(*r.Zones, (*r.Zones)[0]) }, "zoneIds_unique.residential"},
		{"材質", func(r *rawschema.Raws) { *r.Materials = append(*r.Materials, (*r.Materials)[0]) }, "materialIds_unique.metal"},
		{"植生", func(r *rawschema.Raws) { *r.FoliageEffects = append(*r.FoliageEffects, (*r.FoliageEffects)[0]) }, "foliageEffectIds_unique.grass"},
		{"道具の分類", func(r *rawschema.Raws) { *r.ToolCategories = append(*r.ToolCategories, (*r.ToolCategories)[0]) }, "toolCategoryIds_unique.mining"},
		{"弾の口径", func(r *rawschema.Raws) { *r.AmmoKinds = append(*r.AmmoKinds, (*r.AmmoKinds)[0]) }, `ammoKindIds_unique."9mm"`},
		{"集落", func(r *rawschema.Raws) { *r.Settlements = append(*r.Settlements, (*r.Settlements)[0]) }, "settlementIds_unique.dwelling"},
		{"部位", func(r *rawschema.Raws) { *r.BodyParts = append(*r.BodyParts, (*r.BodyParts)[0]) }, "bodyPartIds_unique.arm"},
		{"不調", func(r *rawschema.Raws) { *r.Conditions = append(*r.Conditions, (*r.Conditions)[0]) }, "conditionIds_unique.fracture"},
		{"攻撃種別", func(r *rawschema.Raws) { *r.AttackTypes = append(*r.AttackTypes, (*r.AttackTypes)[0]) }, "attackTypeIds_unique.sword"},
		{"スキル", func(r *rawschema.Raws) {
			s := (*r.Skills)[0]
			s.Proficiencies = nil
			*r.Skills = append(*r.Skills, s)
		}, "skillIds_unique.sword"},
		{"スキルのカテゴリ", func(r *rawschema.Raws) { *r.SkillCategories = append(*r.SkillCategories, (*r.SkillCategories)[0]) }, "skillCategoryIds_unique.combat"},
		{"熟練の効果倍率がスキルをまたぐ", func(r *rawschema.Raws) {
			s := (*r.Skills)[0]
			s.Id = "spear"
			*r.Skills = append(*r.Skills, s)
		}, "proficiencyIds_unique.sword_damage"},
		{"会話", func(r *rawschema.Raws) { *r.Dialogues = append(*r.Dialogues, (*r.Dialogues)[0]) }, "dialogueIds_unique.greeting"},
		{"ダンジョン", func(r *rawschema.Raws) { *r.Dungeons = append(*r.Dungeons, (*r.Dungeons)[0]) }, "dungeonIds_unique.forest"},
		{"アイテムグループとアイテムコレクション", func(r *rawschema.Raws) {
			c := (*r.ItemCollections)[0]
			c.Id = "junk"
			*r.ItemCollections = append(*r.ItemCollections, c)
		}, "itemGroupIds_unique.junk"},
		{"間取り", func(r *rawschema.Raws) { *r.Layouts = append(*r.Layouts, (*r.Layouts)[0]) }, "layoutIds_unique.cave"},
		{"最初の段が表をまたぐ", func(r *rawschema.Raws) { (*r.TemplateStarts)[0].Id = "noise" }, "startIds_unique.noise"},
		{"中の段が表をまたぐ", func(r *rawschema.Raws) {
			s := (*r.TrailSteps)[0]
			s.Id = "widen"
			*r.TrailSteps = append(*r.TrailSteps, s)
		}, "stepIds_unique.widen"},
		{"実体を生む表をまたぐ", func(r *rawschema.Raws) {
			d := (*r.Decors)[0]
			d.Id = "iron"
			*r.Decors = append(*r.Decors, d)
		}, "entitySourceIds_unique.iron"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var ce *rawcheck.Error
			require.ErrorAs(t, rawcheck.Validate(makeRefRaws(tt.mutate)), &ce)
			assert.Equal(t, []string{tt.wantPath}, ce.Paths())
		})
	}
}

// validWater は makeRefRaws の行だけを引く、検証を通る水面
func validWater() rawschema.LakeWater {
	return rawschema.LakeWater{Deep: "floor", Shallow: "floor", Beach: "floor", Pier: "floor", PierLength: 1, BeachWidth: 1, ShallowWidth: 2, ShoreWobble: 1, ShoreCell: 8}
}
