package rawschema

// 行の間の参照を引く id の索引。参照する側の定義は <フィールド>_ref で索引を引き、無い id は undefined field になる。
// 索引は隠しフィールドに置き、Go の型にもデータにも出さない。

// 索引が表を名前で引けるよう、#Raws の表をパッケージの最上位にも置く。rawcheck は省いた表を空の配列にして
// 渡すので、索引は表の有無を確かめずに回す。有無を != _|_ で確かめると、行の違反で偽になり索引が空になる
items?:            _
bodyAttacks?:      _
members?:          _
commandTables?:    _
dropTables?:       _
itemGroups?:       _
itemCollections?:  _
itemTables?:       _
enemyTables?:      _
facilities?:       _
districts?:        _
roads?:            _
tiles?:            _
props?:            _
vehicles?:         _
remains?:          _
decors?:           _
conditions?:       _
attackTypes?:      _
bodyParts?:        _
toolCategories?:   _
vehicleStats?:     _
ammoKinds?:        _
zones?:            _
mapGlyphs?:        _
scatterZones?:     _
biomes?:           _
materials?:        _
foliageEffects?:   _
skills?:           _
skillCategories?:  _
dialogues?:        _
layouts?:          _
rectRoomStarts?:   _
noiseStarts?:      _
buildingStarts?:   _
clearingStarts?:   _
templateStarts?:   _
simpleStarts?:     _
corridorSteps?:    _
doorSteps?:        _
bigRoomSteps?:     _
automataSteps?:    _
widenSteps?:       _
scatterWallSteps?: _
ruinedWallSteps?:  _
ruinedPathSteps?:  _
treeSteps?:        _
trailSteps?:       _
gladeSteps?:       _
simpleSteps?:      _

_itemIDs:         {for x in items {(x.id): true}}
_bodyAttackIDs:   {for x in bodyAttacks {(x.id): true}}
_meleeItemIDs:    {for x in items if x.melee != _|_ {(x.id): true}}
_toolCategoryIDs: {for x in toolCategories {(x.id): true}}
_vehicleStatIDs:  {for x in vehicleStats {(x.id): true}}
_ammoKindIDs:     {for x in ammoKinds {(x.id): true}}
_zoneIDs:         {for x in zones {(x.id): true}}
_mapGlyphIDs:     {for x in mapGlyphs {(x.id): true}}
_scatterZoneIDs:  {for x in scatterZones {(x.id): true}}
_biomeIDs:        {for x in biomes {(x.id): true}}
_materialIDs:     {for x in materials {(x.id): true}}
_foliageIDs:      {for x in foliageEffects {(x.id): true}}
_memberIDs:       {for x in members {(x.id): true}}
_commandTableIDs: {for x in commandTables {(x.id): true}}
_dropTableIDs:    {for x in dropTables {(x.id): true}}
_itemTableIDs:    {for x in itemTables {(x.id): true}}
_enemyTableIDs:   {for x in enemyTables {(x.id): true}}
_facilityIDs:     {for x in facilities {(x.id): true}}
_districtIDs:     {for x in districts {(x.id): true}}
_roadIDs:         {for x in roads {(x.id): true}}
_tileIDs:         {for x in tiles {(x.id): true}}
_propIDs:         {for x in props {(x.id): true}}
_vehicleIDs:      {for x in vehicles {(x.id): true}}
_remainsIDs:      {for x in remains {(x.id): true}}
_decorIDs:        {for x in decors {(x.id): true}}
_conditionIDs:    {for x in conditions {(x.id): true}}

// 攻撃種別が命中で負わせる怪我
_injuryIDs:        {for x in attackTypes {(x.injury): true}}
_bodyPartIDs:      {for x in bodyParts {(x.id): true}}
_skillIDs:         {for x in skills {(x.id): true}}
_skillCategoryIDs: {for x in skillCategories {(x.id): true}}
_dialogueIDs:      {for x in dialogues {(x.id): true}}

_layoutIDs: {for x in layouts {(x.id): true}}

// タイルに ground を書き、ダンジョンの行の下地を使う間取り
_groundLayoutIDs: {
	for x in layouts if x.tiles.floor == "ground" || x.tiles.wall == "ground" || x.tiles.void == "ground" {(x.id): true}
}

// 最初の段の表はどれも同じ id の空間で参照される
_startIDs: {
	for x in rectRoomStarts {(x.id): true}
	for x in noiseStarts {(x.id): true}
	for x in buildingStarts {(x.id): true}
	for x in clearingStarts {(x.id): true}
	for x in templateStarts {(x.id): true}
	for x in simpleStarts {(x.id): true}
}

// 中の段の表はどれも同じ id の空間で参照される
_stepIDs: {
	for x in corridorSteps {(x.id): true}
	for x in doorSteps {(x.id): true}
	for x in bigRoomSteps {(x.id): true}
	for x in automataSteps {(x.id): true}
	for x in widenSteps {(x.id): true}
	for x in scatterWallSteps {(x.id): true}
	for x in ruinedWallSteps {(x.id): true}
	for x in ruinedPathSteps {(x.id): true}
	for x in treeSteps {(x.id): true}
	for x in trailSteps {(x.id): true}
	for x in gladeSteps {(x.id): true}
	for x in simpleSteps {(x.id): true}
}

// アイテムグループとアイテムコレクションは同じ id の空間で参照される
_itemGroupIDs: {
	for x in itemGroups {(x.id): true}
	for x in itemCollections {(x.id): true}
}

// 置物の解体が使う道具の分類。この分類の道具は構えて殴る
_disassemblyToolCategoryIDs: {for x in props if x.disassembly != _|_ if x.disassembly.toolCategory != _|_ {(x.disassembly.toolCategory): true}}
