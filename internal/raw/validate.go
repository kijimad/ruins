package raw

import (
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	gc "github.com/kijimaD/ruins/internal/components"
	"github.com/kijimaD/ruins/internal/consts"
	"github.com/kijimaD/ruins/internal/rawschema"
)

var (
	errZoneNoBaseFacility            = errors.New("zone has no base facility")
	errDoorStepNotDoor               = errors.New("door step prop has no door")
	errDungeonPortalNoTrigger        = errors.New("dungeon portal prop has no warp trigger")
	errVehiclePartWrongKind          = errors.New("vehicle part item is not the required deployable")
	errVehiclePartLocationTaken      = errors.New("vehicle parts on one tile share a location")
	errVehicleBodyOrigin             = errors.New("vehicle body does not start at 0,0")
	errVehicleBodyOverlap            = errors.New("vehicle body tiles overlap")
	errVehicleBodyDisconnected       = errors.New("vehicle body tiles are not connected")
	errDistrictSizeOutOfSlot         = errors.New("district size does not fit in its slot")
	errDistrictTooShort              = errors.New("district is shorter than its layers")
	errDistrictLayers                = errors.New("district layers do not fit its pattern")
	errLakeFacilityNotSingleChunk    = errors.New("facility in a shore district zone is larger than one chunk")
	errDistrictFenceWithGaps         = errors.New("district with a fence has chunks without facilities")
	errLandmarkMinDanger             = errors.New("landmark facility has minDanger")
	errMapGlyphNotSingleRune         = errors.New("map glyph is not a single rune")
	errMapGlyphDuplicate             = errors.New("map glyph is duplicated")
	errMapGlyphMissing               = errors.New("map glyph is missing")
	errPlayerMemberMissing           = errors.New("no member is marked as the player")
	errPlayerMemberDuplicate         = errors.New("more than one member is marked as the player")
	errDisassemblyToolRequiredNoTool = errors.New("disassembly requires a tool but has no tool category")
	errDisassemblyWithoutHP          = errors.New("prop with disassembly has no hp and cannot be broken")
	errBodyPartRowMissing            = errors.New("body part has no raw row")
	errBodyPartUnknown               = errors.New("body part is not defined in code")
	errConditionPartWholeBody        = errors.New("condition parts include whole body")
	errInjuryWithoutParts            = errors.New("injury condition has no parts")
	errConditionNoHitPart            = errors.New("condition has no body part that can be hit")
	errAttackRangeParams             = errors.New("only ranged attack types must have all range params")
	errWeaponProficiencyOwner        = errors.New("weapon proficiency is owned by another skill")
	errSpellMinutesReversed          = errors.New("weather spell minutes min exceeds max")
	errNeedStageNoZero               = errors.New("need stages have no stage from zero")
	errWetnessDryCount               = errors.New("wetness stages must have exactly one dry stage")
	errTableMissing                  = errors.New("table required by code is missing")
	errGroundNotEarth                = errors.New("scatter zone ground is not an earth tile")
	errBareHandsMissing              = errors.New("bare hands body attack is missing")
	errRemedyTooWeak                 = errors.New("remedy potency is too low to speed recovery")
	errRemedyNotTendable             = errors.New("remedy treats a condition that does not recover after tending")
	errRegionStageGap                = errors.New("region stages are not contiguous from danger 1")
	errRegionStageOpen               = errors.New("only the northmost region stage may omit maxDanger")
	errDistrictWithoutRegion         = errors.New("district is in no region")
	errOnceDistrict                  = errors.New("once district is misplaced")
	errBiomeElevationWithRange       = errors.New("biome with minElevation has a temperature or precipitation range")
	errBiomeRangeReversed            = errors.New("biome range min is not below max")
	errBiomeRangeGap                 = errors.New("no biome covers the temperature and precipitation")
	errBiomeRangeOverlap             = errors.New("biome ranges overlap")
	errBiomeNoVariant                = errors.New("biome has no variant")
	errBiomeElevationDuplicate       = errors.New("biomes share the same minElevation")
)

// validateRules は行の間の決まりのうち、CUE のスキーマで書かないものを検証する。
func validateRules(raws rawschema.Raws) error {
	validators := []func(rawschema.Raws) error{
		validateDisassemblies,
		validateDistricts,
		validateRegions,
		validateZoneBaseFacilities,
		validateLakeFacilityFootprints,
		validateLandmarkMinDanger,
		validateMapGlyphReferences,
		validateConditions,
		validateRemedies,
		validateWeathers,
		validateGrounds,
		validateNeedStages,
		validateDoorSteps,
		validateDungeonPortals,
		validateVehicles,
		validateBiomes,
	}
	for _, v := range validators {
		if err := v(raws); err != nil {
			return err
		}
	}
	return nil
}

// validateBiomes は、生物群系の範囲の行がどの気温と降水でもちょうど1つ当たることと、標高の行の下限が重ならないことと、
// どの生物群系も違いを持つことを検証する。
// 範囲の端は整数で、当たる行は端と端の間で変わらないので、気温は端の値と最も低い端の1つ下を、降水は端の値と0を調べれば全部を調べたことになる。
// 降水を0から調べるのは、スキーマで minPrecip を0以上に限り、広域の表の降水も負にならないから
func validateBiomes(raws rawschema.Raws) error {
	biomes := PtrSlice(raws.Biomes)
	if len(biomes) == 0 {
		return nil
	}
	variants := map[rawschema.BiomeId]bool{}
	for _, v := range PtrSlice(raws.BiomeVariants) {
		variants[v.Biome] = true
	}
	var ranged []rawschema.Biome
	elevations := map[int]bool{}
	temps, precips := []int{}, []int{0}
	for _, b := range biomes {
		if !variants[b.Id] {
			return fmt.Errorf("biome %q: %w", b.Id, errBiomeNoVariant)
		}
		if b.MinElevation != nil {
			if b.MinTemp != nil || b.MaxTemp != nil || b.MinPrecip != nil || b.MaxPrecip != nil {
				return fmt.Errorf("biome %q: %w", b.Id, errBiomeElevationWithRange)
			}
			if elevations[*b.MinElevation] {
				return fmt.Errorf("biome %q: %w", b.Id, errBiomeElevationDuplicate)
			}
			elevations[*b.MinElevation] = true
			continue
		}
		if (b.MinTemp != nil && b.MaxTemp != nil && *b.MinTemp >= *b.MaxTemp) || (b.MinPrecip != nil && b.MaxPrecip != nil && *b.MinPrecip >= *b.MaxPrecip) {
			return fmt.Errorf("biome %q: %w", b.Id, errBiomeRangeReversed)
		}
		ranged = append(ranged, b)
		for _, t := range []*int{b.MinTemp, b.MaxTemp} {
			if t != nil {
				temps = append(temps, *t)
			}
		}
		for _, p := range []*int{b.MinPrecip, b.MaxPrecip} {
			if p != nil {
				precips = append(precips, *p)
			}
		}
	}
	if len(temps) == 0 {
		temps = append(temps, 0)
	}
	temps = append(temps, slices.Min(temps)-1)
	for _, t := range temps {
		for _, p := range precips {
			n := 0
			for _, b := range ranged {
				if BiomeContains(b, float64(t), float64(p)) {
					n++
				}
			}
			switch {
			case n == 0:
				return fmt.Errorf("temp %d precip %d: %w", t, p, errBiomeRangeGap)
			case n > 1:
				return fmt.Errorf("temp %d precip %d: %w", t, p, errBiomeRangeOverlap)
			}
		}
	}
	return nil
}

// validateDoorSteps は扉を置く段が指す置物が、扉の欄を持つことを検証する
func validateDoorSteps(raws rawschema.Raws) error {
	for _, step := range PtrSlice(raws.DoorSteps) {
		prop, err := GetProp(raws, step.PropId)
		if err != nil {
			return fmt.Errorf("door step %q: %w", step.Id, err)
		}
		if prop.Door == nil {
			return fmt.Errorf("door step %q prop %q: %w", step.Id, step.PropId, errDoorStepNotDoor)
		}
	}
	return nil
}

// validateDungeonPortals はダンジョンが指すポータルの置物が、向きに合うワープの欄を持つことを検証する
func validateDungeonPortals(raws rawschema.Raws) error {
	dungeons := PtrSlice(raws.Dungeons)
	for i := range dungeons {
		d := &dungeons[i]
		next, err := GetProp(raws, d.NextPortal)
		if err != nil {
			return fmt.Errorf("dungeon %q next portal: %w", d.Id, err)
		}
		if next.WarpNextTrigger == nil {
			return fmt.Errorf("dungeon %q next portal %q: %w", d.Id, d.NextPortal, errDungeonPortalNoTrigger)
		}
		prev, err := GetProp(raws, d.PrevPortal)
		if err != nil {
			return fmt.Errorf("dungeon %q prev portal: %w", d.Id, err)
		}
		if prev.WarpPrevTrigger == nil {
			return fmt.Errorf("dungeon %q prev portal %q: %w", d.Id, d.PrevPortal, errDungeonPortalNoTrigger)
		}
	}
	return nil
}

// validateVehicles は乗り物の先頭のマスが位置 0,0 にあり、マスが重ならずに上下左右でつながることと、生まれたときに付く部品が
// 車体に付ける物で、同じマスで付く場所が重ならないことを検証する
func validateVehicles(raws rawschema.Raws) error {
	for _, v := range PtrSlice(raws.Vehicles) {
		if v.Body[0].Dx != 0 || v.Body[0].Dy != 0 {
			return fmt.Errorf("vehicle %q: %w", v.Id, errVehicleBodyOrigin)
		}
		tiles := map[[2]int]bool{}
		for _, t := range v.Body {
			locations := map[rawschema.PartLocation]bool{}
			for _, part := range PtrSlice(t.Parts) {
				item, ok := FindByKey(raws.Items, func(i rawschema.Item) rawschema.ItemId { return i.Id }, part)
				if !ok {
					return fmt.Errorf("vehicle %q: %w", v.Id, NewKeyNotFoundError(part, "Items"))
				}
				if item.Deployable == nil {
					return fmt.Errorf("vehicle %q part %q: %w", v.Id, part, errVehiclePartWrongKind)
				}
				if locations[item.Deployable.Location] {
					return fmt.Errorf("vehicle %q tile %d,%d part %q: %w", v.Id, t.Dx, t.Dy, part, errVehiclePartLocationTaken)
				}
				locations[item.Deployable.Location] = true
			}
			key := [2]int{t.Dx, t.Dy}
			if tiles[key] {
				return fmt.Errorf("vehicle %q tile %d,%d: %w", v.Id, t.Dx, t.Dy, errVehicleBodyOverlap)
			}
			tiles[key] = true
		}
		seen := map[[2]int]bool{{0, 0}: true}
		stack := [][2]int{{0, 0}}
		for len(stack) > 0 {
			c := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, d := range [][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
				n := [2]int{c[0] + d[0], c[1] + d[1]}
				if tiles[n] && !seen[n] {
					seen[n] = true
					stack = append(stack, n)
				}
			}
		}
		if len(seen) != len(tiles) {
			return fmt.Errorf("vehicle %q: %w", v.Id, errVehicleBodyDisconnected)
		}
	}
	return nil
}

// validateDistricts は区域の層が並べ方に合い、全ての大きさの候補が自分の枠の縦の範囲 spacing - separation に収まることを検証する。
// 区域が枠からはみ出すと、チャンクを含む区域を1つの枠だけ見て決められなくなる。
// rows の区域は、行の数を書いた層を並べたうえで残りの行を占める層に1行以上を残す
func validateDistricts(raws rawschema.Raws) error {
	districts := PtrSlice(raws.Districts)
	for i := range districts {
		d := &districts[i]
		if err := validateDistrictLayers(d); err != nil {
			return err
		}
		fixed := 0
		for _, l := range d.Layers {
			fixed += deref(l.Rows)
		}
		for _, size := range d.Sizes {
			if size.H > d.Spacing-d.Separation {
				return fmt.Errorf("district %q size %dx%d, spacing %d, separation %d: %w", d.Id, size.W, size.H, d.Spacing, d.Separation, errDistrictSizeOutOfSlot)
			}
			if d.Pattern == rawschema.DistrictPatternRows && size.H < fixed+1 {
				return fmt.Errorf("district %q size %dx%d, layer rows %d: %w", d.Id, size.W, size.H, fixed, errDistrictTooShort)
			}
		}
	}
	return nil
}

// RingsCoreLayer は rings の並べ方で中心の層の添字。1つ目の層が外側を、2つ目の層が中心を占める
const RingsCoreLayer = 1

// validateDistrictLayers は区域 d の層の数と行の数の書き方が、並べ方に合うことを検証する。
// rings は外側と中心の2層で行の数を書かず、rows は1層以上で行の数を省いた層がちょうど1つある
func validateDistrictLayers(d *rawschema.District) error {
	for i, l := range d.Layers {
		// 施設を建てないチャンクは塀を描かないので、塀を巡らせる区域には置かない
		if d.Fence != nil && l.Lots != nil {
			return fmt.Errorf("district %q layer %d: %w", d.Id, i, errDistrictFenceWithGaps)
		}
	}
	rest := 0
	for _, l := range d.Layers {
		if l.Rows == nil {
			rest++
		}
	}
	switch d.Pattern {
	case rawschema.DistrictPatternRings:
		if len(d.Layers) != 2 || rest != len(d.Layers) {
			return fmt.Errorf("district %q rings has %d layers, %d with rows: %w", d.Id, len(d.Layers), len(d.Layers)-rest, errDistrictLayers)
		}
	case rawschema.DistrictPatternRows:
		if rest != 1 {
			return fmt.Errorf("district %q rows has %d layers, %d without rows: %w", d.Id, len(d.Layers), rest, errDistrictLayers)
		}
	}
	return nil
}

// DistrictZones は区域 d が割り振る地区を、層の順に重複なく返す
func DistrictZones(d rawschema.District) []rawschema.ZoneId {
	var out []rawschema.ZoneId
	for _, l := range d.Layers {
		for _, z := range l.Zones {
			if !slices.Contains(out, z) {
				out = append(out, z)
			}
		}
	}
	return out
}

// validateZoneBaseFacilities は、どの区域でも一番小さく一番浅いときに、割り振る全ての地区に建てられる施設があることを検証する。
// 施設は区域の長い方の辺が minSpan 以上で、危険度が minDanger 以上のときだけ建つので、一番小さい大きさの辺と危険度1で足切りを越える施設が要る
func validateZoneBaseFacilities(raws rawschema.Raws) error {
	facilities := PtrSlice(raws.Facilities)
	districts := PtrSlice(raws.Districts)
	for i := range districts {
		d := &districts[i]
		baseSpan := 0
		for _, size := range d.Sizes {
			if span := max(size.W, size.H); baseSpan == 0 || span < baseSpan {
				baseSpan = span
			}
		}
		for _, zone := range DistrictZones(*d) {
			hasBase := slices.ContainsFunc(facilities, func(f rawschema.Facility) bool {
				// 主の施設は区域に1つだけで、残りのチャンクの抽選からは外す
				if d.Landmark != nil && f.Id == *d.Landmark {
					return false
				}
				return slices.ContainsFunc(f.Zones, func(z rawschema.FacilityZone) bool {
					return z.Zone == zone && int(z.MinSpan) <= baseSpan && (z.MinDanger == nil || consts.Danger(*z.MinDanger) <= consts.MinDanger)
				})
			})
			if !hasBase {
				return fmt.Errorf("district %q zone %q has no facility with minSpan<=%d and minDanger<=1: %w", d.Id, zone, baseSpan, errZoneNoBaseFacility)
			}
		}
	}
	return nil
}

// validateLakeFacilityFootprints は湖に接する区域が割り振る全ての地区に建つ施設が、主の施設のほかは1チャンクの大きさだけを持つことを検証する。
// 1棟の絵は区画の入口のチャンクが接する湖へ向けて回すので、区画が複数のチャンクにまたがると向きが区画と合わない。主の施設は
// 区画の割り振りとは別に置き、部屋の絵の向きは生成のときに確かめる
func validateLakeFacilityFootprints(raws rawschema.Raws) error {
	facilities := PtrSlice(raws.Facilities)
	districts := PtrSlice(raws.Districts)
	for i := range districts {
		d := &districts[i]
		if d.Shore == nil || !*d.Shore {
			continue
		}
		zones := DistrictZones(*d)
		for _, f := range facilities {
			if d.Landmark != nil && f.Id == *d.Landmark {
				continue
			}
			if !slices.ContainsFunc(f.Zones, func(z rawschema.FacilityZone) bool { return slices.Contains(zones, z.Zone) }) {
				continue
			}
			for _, fp := range PtrSlice(f.Footprints) {
				if fp.W != 1 || fp.H != 1 {
					return fmt.Errorf("district %q facility %q footprint %dx%d: %w", d.Id, f.Id, fp.W, fp.H, errLakeFacilityNotSingleChunk)
				}
			}
		}
	}
	return nil
}

// validateLandmarkMinDanger は区域の主の施設が、その区域が割り振る地区の行に深さの下限を持たないことを検証する。
// 主の施設は抽選を通らず区域に必ず1つ建つので、深さの下限を書いても効かない。区域の外の地区の行は抽選を通るので見ない
func validateLandmarkMinDanger(raws rawschema.Raws) error {
	districts := PtrSlice(raws.Districts)
	for i := range districts {
		d := &districts[i]
		if d.Landmark == nil {
			continue
		}
		f, ok := GetFacility(raws, *d.Landmark)
		if !ok {
			continue
		}
		zones := DistrictZones(*d)
		for _, z := range f.Zones {
			if z.MinDanger != nil && slices.Contains(zones, z.Zone) {
				return fmt.Errorf("district %q landmark %q zone %q: %w", d.Id, f.Id, z.Zone, errLandmarkMinDanger)
			}
		}
	}
	return nil
}

// validateDisassemblies は prop の分解定義が、道具が必須なら分類を持ち、prop が HP を持つことを検証する
func validateDisassemblies(raws rawschema.Raws) error {
	props := PtrSlice(raws.Props)
	for i := range props {
		def := props[i].Disassembly
		if def == nil {
			continue
		}
		if ToolRequired(def) && def.ToolCategory == nil {
			return fmt.Errorf("prop %q: %w", props[i].Name, errDisassemblyToolRequiredNoTool)
		}
		if props[i].Hp == nil {
			return fmt.Errorf("prop %q: %w", props[i].Name, errDisassemblyWithoutHP)
		}
	}
	return nil
}

// validateRemedies は、治療する物が治す不調が治療で回復に向かう種類で、治療の質を掛けた1ターンの回復量が1以上あることを検証する
func validateRemedies(raws rawschema.Raws) error {
	recoverPer := map[rawschema.ConditionTypeName]int{}
	conditions := PtrSlice(raws.Conditions)
	for i := range conditions {
		c := &conditions[i]
		if c.Recovery == nil || *c.Recovery != rawschema.RecoverAfterTend {
			continue
		}
		recoverPer[c.Id] = 0
		if c.RecoverPer != nil {
			recoverPer[c.Id] = *c.RecoverPer
		}
	}
	items := PtrSlice(raws.Items)
	for i := range items {
		it := &items[i]
		if it.Remedy == nil {
			continue
		}
		for _, t := range it.Remedy.Treats {
			per, ok := recoverPer[t]
			if !ok {
				return fmt.Errorf("item %q treats %q: %w", it.Id, t, errRemedyNotTendable)
			}
			if consts.Percent(it.Remedy.Potency).ApplyInt(per) < 1 {
				return fmt.Errorf("item %q treats %q: %w", it.Id, t, errRemedyTooWeak)
			}
		}
	}
	return nil
}

// validateMapGlyphReferences は地図記号が1文字で重複せず、全施設とランドマークと集落が記号を持つことを検証する。
func validateMapGlyphReferences(raws rawschema.Raws) error {
	glyphs := PtrSlice(raws.MapGlyphs)
	if len(glyphs) == 0 {
		return nil
	}

	ids := make(map[rawschema.MapGlyphId]struct{}, len(glyphs))
	seen := make(map[string]rawschema.MapGlyphId, len(glyphs))
	for _, g := range glyphs {
		if utf8.RuneCountInString(g.Glyph) != 1 {
			return fmt.Errorf("map glyph %q has glyph %q: %w", g.Id, g.Glyph, errMapGlyphNotSingleRune)
		}
		if other, ok := seen[g.Glyph]; ok {
			return fmt.Errorf("map glyph %q shares glyph %q with %q: %w", g.Id, g.Glyph, other, errMapGlyphDuplicate)
		}
		seen[g.Glyph] = g.Id
		ids[g.Id] = struct{}{}
	}

	owners := []struct {
		kind string
		ids  []string
	}{
		{"facility", rowIDs(PtrSlice(raws.Facilities), func(f rawschema.Facility) rawschema.FacilityId { return f.Id })},
		{"settlement", rowIDs(PtrSlice(raws.Settlements), func(s rawschema.Settlement) rawschema.SettlementId { return s.Id })},
	}
	for _, o := range owners {
		for _, id := range o.ids {
			if _, ok := ids[rawschema.MapGlyphId(id)]; !ok {
				return fmt.Errorf("%s %q: %w", o.kind, id, errMapGlyphMissing)
			}
		}
	}
	return nil
}

// validateConditions は部位の行が Go の部位にあり、不調の部位が全身を含まず、怪我の抽選の対象が空にならないことを検証する
func validateConditions(raws rawschema.Raws) error {
	bodyParts := PtrSlice(raws.BodyParts)
	hitWeights := make(map[rawschema.BodyPartId]float64, len(bodyParts))
	for _, b := range bodyParts {
		if _, ok := gc.BodyPartByID(b.Id); !ok {
			return fmt.Errorf("body part %q: %w", b.Id, errBodyPartUnknown)
		}
		hitWeights[b.Id] = b.HitWeight
	}
	injuries := map[rawschema.ConditionTypeName]bool{}
	attackTypes := PtrSlice(raws.AttackTypes)
	for i := range attackTypes {
		injuries[attackTypes[i].Injury] = true
	}
	conditions := PtrSlice(raws.Conditions)
	for i := range conditions {
		c := &conditions[i]
		if injuries[c.Id] && len(PtrSlice(c.Parts)) == 0 {
			return fmt.Errorf("condition %q: %w", c.Id, errInjuryWithoutParts)
		}
		if err := validateConditionParts(c, hitWeights); err != nil {
			return err
		}
	}
	return nil
}

// validateConditionParts は不調の起こりうる部位が全身を含まず、命中の重みが正の部位を1つ以上持つことを検証する。
// parts を省いた不調は全身性なので検証しない
func validateConditionParts(c *rawschema.Condition, hitWeights map[rawschema.BodyPartId]float64) error {
	parts := PtrSlice(c.Parts)
	if len(parts) == 0 {
		return nil
	}
	if slices.Contains(parts, gc.BodyPartWholeBody.ID()) {
		return fmt.Errorf("condition %q: %w", c.Id, errConditionPartWholeBody)
	}
	for _, id := range parts {
		if hitWeights[id] > 0 {
			return nil
		}
	}
	return fmt.Errorf("condition %q: %w", c.Id, errConditionNoHitPart)
}

// validateCodeRows は Go が名前で参照する行と、読み込みに要る表が raw にあることを検証する。
// 一部だけの raws を組むテストを妨げないよう、LoadFromFile だけが呼ぶ
func validateCodeRows(raws rawschema.Raws) error {
	players := 0
	members := PtrSlice(raws.Members)
	for i := range members {
		if members[i].Player != nil && *members[i].Player {
			players++
		}
	}
	switch {
	case players == 0:
		return errPlayerMemberMissing
	case players > 1:
		return errPlayerMemberDuplicate
	}

	bodyPartIDs := make(map[rawschema.BodyPartId]struct{})
	for _, b := range PtrSlice(raws.BodyParts) {
		bodyPartIDs[b.Id] = struct{}{}
	}
	for bp := range gc.BodyPartCount {
		if _, ok := bodyPartIDs[bp.ID()]; !ok {
			return fmt.Errorf("body part %q: %w", bp.ID(), errBodyPartRowMissing)
		}
	}

	attackTypes := PtrSlice(raws.AttackTypes)
	for i := range attackTypes {
		a := &attackTypes[i]
		hasAll := a.OptimalRange != nil && a.MaxRange != nil && a.PenaltyPerTile != nil
		hasAny := a.OptimalRange != nil || a.MaxRange != nil || a.PenaltyPerTile != nil
		if a.Range == rawschema.AttackRangeRanged && !hasAll || a.Range != rawschema.AttackRangeRanged && hasAny {
			return fmt.Errorf("attack type %q: %w", a.Id, errAttackRangeParams)
		}
	}
	if err := validateSkillCodeRows(raws); err != nil {
		return err
	}
	if _, err := FindBodyAttack(raws, BareHands); err != nil {
		return fmt.Errorf("%w: %w", errBareHandsMissing, err)
	}
	required := []struct {
		name    string
		present bool
	}{
		{"dungeons", len(PtrSlice(raws.Dungeons)) > 0},
		{"settlements", len(PtrSlice(raws.Settlements)) > 0},
	}
	for _, r := range required {
		if !r.present {
			return fmt.Errorf("%s: %w", r.name, errTableMissing)
		}
	}
	return nil
}

// validateSkillCodeRows は攻撃の種類のダメージと命中の効果倍率を、その攻撃の種類のスキルの行が持つことを検証する
func validateSkillCodeRows(raws rawschema.Raws) error {
	skills := PtrSlice(raws.Skills)
	owners := make(map[rawschema.ProficiencyId]rawschema.SkillId)
	for i := range skills {
		for _, p := range PtrSlice(skills[i].Proficiencies) {
			owners[p.Id] = skills[i].Id
		}
	}
	attackTypes := PtrSlice(raws.AttackTypes)
	for i := range attackTypes {
		at := &attackTypes[i]
		for _, key := range []rawschema.ProficiencyId{at.Damage, at.Accuracy} {
			if owners[key] != at.Skill {
				return fmt.Errorf("attack type %q proficiency %q owned by %q: %w", at.Id, key, owners[key], errWeaponProficiencyOwner)
			}
		}
	}
	return nil
}

// rowIDs は行それぞれの id を文字列にして返す
func rowIDs[R any, ID ~string](rows []R, id func(R) ID) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, string(id(r)))
	}
	return out
}

// validateWeathers は天候の行のスペルの下限が上限以下であることを検証する
func validateWeathers(raws rawschema.Raws) error {
	weathers := PtrSlice(raws.Weathers)
	for i := range weathers {
		w := &weathers[i]
		if w.SpellMinutesMin > w.SpellMinutesMax {
			return fmt.Errorf("weather %q: %w", w.Id, errSpellMinutesReversed)
		}
	}
	return nil
}

// validateGrounds は区分とダンジョンの下地が土の地面のタイルを指すことを検証する。
// 道と散布は土の地面の上にしか置かないので、土でない下地では黙って何も置かれなくなる
func validateGrounds(raws rawschema.Raws) error {
	earth := map[rawschema.TileId]bool{}
	tiles := PtrSlice(raws.Tiles)
	for i := range tiles {
		earth[tiles[i].Id] = tiles[i].Earth != nil && *tiles[i].Earth
	}
	zones := PtrSlice(raws.ScatterZones)
	for i := range zones {
		if !earth[zones[i].Ground] {
			return fmt.Errorf("scatter zone %q ground %q: %w", zones[i].Id, zones[i].Ground, errGroundNotEarth)
		}
	}
	dungeons := PtrSlice(raws.Dungeons)
	for i := range dungeons {
		d := &dungeons[i]
		if d.Ground != nil && !earth[*d.Ground] {
			return fmt.Errorf("dungeon %q ground %q: %w", d.Id, *d.Ground, errGroundNotEarth)
		}
	}
	return nil
}

// validateNeedStages は空腹と疲労と鮮度の段階が0から始まる段階を持つことを検証する。
// 0の段階が無いと、どの段階にも当たらない割合や劣化量が生まれる
func validateNeedStages(raws rawschema.Raws) error {
	if hunger := PtrSlice(raws.HungerStages); len(hunger) > 0 {
		if !slices.ContainsFunc(hunger, func(h rawschema.HungerStage) bool { return h.From == 0 }) {
			return fmt.Errorf("hunger: %w", errNeedStageNoZero)
		}
	}
	if fatigue := PtrSlice(raws.FatigueStages); len(fatigue) > 0 {
		if !slices.ContainsFunc(fatigue, func(f rawschema.FatigueStage) bool { return f.From == 0 }) {
			return fmt.Errorf("fatigue: %w", errNeedStageNoZero)
		}
	}
	if err := validateWetnessStages(PtrSlice(raws.WetnessStages)); err != nil {
		return err
	}
	if freshness := PtrSlice(raws.FreshnessStages); len(freshness) > 0 {
		if !slices.ContainsFunc(freshness, func(f rawschema.FreshnessStage) bool { return f.From == 0 }) {
			return fmt.Errorf("freshness: %w", errNeedStageNoZero)
		}
	}
	return nil
}

// validateWetnessStages は濡れの段階を検証する。乾いた段階の行がちょうど1つあり、乾いた段階を除いた行に from 0 の行があることを確かめる。
// 無いと割合の小さい所がどの濡れた段階にも当たらず、「乾いた段階なら冷えは無い」が崩れる
func validateWetnessStages(stages []rawschema.WetnessStage) error {
	if len(stages) == 0 {
		return nil
	}
	dry := 0
	wetFromZero := false
	for _, s := range stages {
		if deref(s.Dry) {
			dry++
			continue
		}
		if s.From == 0 {
			wetFromZero = true
		}
	}
	if dry != 1 {
		return fmt.Errorf("wetness: %w", errWetnessDryCount)
	}
	if !wetFromZero {
		return fmt.Errorf("wetness: %w", errNeedStageNoZero)
	}
	return nil
}

// validateRegions はリージョンの段が危険度1から隙間なく続き、範囲を省いた段が一番北の1つだけで、どの区域もどれかの
// リージョンに入ることを検証する。一度だけ出る区域は0か1つで、区域の行の先頭にあり、一番北の段の全てのリージョンに
// 入り、ほかの段には入らない。先頭でないと先にある種類に消され、一番北の段の片方にしか無いと脱出の区域が無い挑戦が起きる
func validateRegions(raws rawschema.Raws) error {
	stages := RegionStages(raws)
	if len(stages) == 0 {
		return nil
	}
	next := consts.MinDanger
	for i, st := range stages {
		if st.MinDanger != next {
			return fmt.Errorf("region stage from danger %d, want %d: %w", st.MinDanger, next, errRegionStageGap)
		}
		if st.MaxDanger == nil {
			if i != len(stages)-1 {
				return fmt.Errorf("region stage from danger %d: %w", st.MinDanger, errRegionStageOpen)
			}
			break
		}
		next = *st.MaxDanger + 1
	}
	if stages[len(stages)-1].MaxDanger != nil {
		return fmt.Errorf("northmost region stage ends at danger %d: %w", *stages[len(stages)-1].MaxDanger, errRegionStageOpen)
	}

	districts := PtrSlice(raws.Districts)
	onces := 0
	for i := range districts {
		if districts[i].Once != nil && *districts[i].Once {
			onces++
		}
	}
	if onces > 1 {
		return fmt.Errorf("%d once districts, want at most 1: %w", onces, errOnceDistrict)
	}
	for i := range districts {
		d := &districts[i]
		inStage := make([]bool, len(stages))
		for si, st := range stages {
			for _, r := range st.Regions {
				if slices.Contains(r.Districts, d.Id) {
					inStage[si] = true
				}
			}
		}
		if !slices.Contains(inStage, true) {
			return fmt.Errorf("district %q: %w", d.Id, errDistrictWithoutRegion)
		}
		if d.Once == nil || !*d.Once {
			continue
		}
		if i != 0 {
			return fmt.Errorf("district %q is at row %d, want the first row: %w", d.Id, i, errOnceDistrict)
		}
		last := len(stages) - 1
		if slices.Contains(inStage[:last], true) {
			return fmt.Errorf("district %q is in a stage other than the northmost: %w", d.Id, errOnceDistrict)
		}
		for _, r := range stages[last].Regions {
			if !slices.Contains(r.Districts, d.Id) {
				return fmt.Errorf("district %q is not in northmost region %q: %w", d.Id, r.Id, errOnceDistrict)
			}
		}
	}
	return nil
}
