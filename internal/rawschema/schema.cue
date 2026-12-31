// Package rawschema は raw のデータの形、値の制約、行の間の参照を持つ。
package rawschema

import (
	"strings"
)

// 能力値
#Abilities: {
	vitality!:  #Vitality
	strength!:  #Strength
	sensation!: #Sensation
	dexterity!: #Dexterity
	agility!:   #Agility
	defense!:   #Defense
}

// 能力値。スキルの成長の速さと熟練の効果倍率に効く
#AbilityId: "str" | "sen" | "dex" | "agi" | "vit" | "def"

// 命中率。0で必中なし、100で必中
#Accuracy: int & >=0 & <=100

// 命中率補正値
#AccuracyBonus: int & >=-100 & <=100

// 行動コスト
#ActionCost: int & >=0 & <=100

// 敏捷性。行動順に影響する
#Agility: int & >=-100 & <=100

// 弾薬設定
#Ammo: {
	ammoTag!:       #AmmoKindId
	ammoTag_ref:    _ammoKindIDs[ammoTag] @rawgen(-)
	damageBonus!:   #DamageBonus
	accuracyBonus!: #AccuracyBonus
}

// 弾の口径の表。銃が撃てる口径と弾の口径を、この表の id で引き合わせる。口径を足すときは raw にこの表の行を1つ足す
#AmmoKind: {
	id!: #AmmoKindId
}

// 弾の口径の id
#AmmoKindId: #TableId @rawgen(defined)

// 防具の防御力
#ArmorDefense: int & >=0 & <=999

#AttackCategory: "fist" | "sword" | "spear" | "handgun" | "rifle" | "cannon" | "bow" | "throw" @rawgen(prefix)

// 1ターンあたりの攻撃回数
#AttackCount: int & >=1 & <=10

// 攻撃種別。武器の攻撃種別は同じ名前の武器スキルで上達する攻撃の射程の区分
#AttackRange: "melee" | "ranged" @rawgen(prefix)

// 攻撃種別。射程などの計算は Go が持ち、raw は命中で負わせる怪我を持つ
#AttackType: {
	id!:    #AttackCategory
	name!:  #EntityName
	range!: #AttackRange

	// 遠距離だけが持つ。この距離までは命中が落ちない
	optimalRange?: #RangeTiles

	// 遠距離だけが持つ。この距離を超えると撃てない
	maxRange?: #RangeTiles

	// 遠距離だけが持つ。最適射程を1タイル超えるごとに下がる命中。百分率
	penaltyPerTile?: #RangePenaltyPercent
	injury!:         #ConditionTypeName
	injury_ref:      _conditionIDs[injury] @rawgen(-)

	// 攻撃で上達するスキル
	skill!:    #SkillId
	skill_ref: _skillIDs[skill] @rawgen(-)

	// ダメージを決める熟練の効果倍率。skill の行が持つ
	damage!: #ProficiencyId

	// 命中を決める熟練の効果倍率。skill の行が持つ
	accuracy!: #ProficiencyId
}

// 基本ダメージ
#BaseDamage: int & >=0 & <=9999

// 寝具設定。眠るときの睡眠効率を決める
#Bedding: {
	quality!: #BeddingQuality
}

// 寝具の睡眠効率。100が基準で、高いほど短く深く眠れる
#BeddingQuality: int & >=0

// 部位。部位の集合と身体機能との対応は Go が持ち、raw は表示名と命中の重みを持つ
#BodyPart: {
	id!:   #BodyPartId
	name!: #EntityName

	// 戦闘の命中抽選の重み。0 は命中先にならない
	hitWeight!: #EntryWeight
	// この部位の不調が下げる身体機能
	bodyFunc!: #BodyFunc
}

// 部位の不調が下げる身体機能
#BodyFunc: "consciousness" | "manipulation" | "moving" | "sight" @rawgen(prefix)

// 部位の id
#BodyPartId: #TableId @rawgen(defined)

// 本の設定
#Book: {
	totalEffort!: #ReadingEffort
	skill?:       #SkillBook
}

// 戦闘ポリシー。エンティティの戦闘時の行動方針を定義する。ignore は殴られると attack へ移り、passive は殴られても戦わない
#CombatPolicyType: "attack" | "evade" | "ignore" | "passive"

// 体の攻撃 bodyAttacks の行の id
#BodyAttackId: #EntityID @rawgen(defined)

// 体の攻撃。体に備わり、拾えない攻撃
#BodyAttack: {
	id!:    #BodyAttackId
	name!:  #EntityName
	melee!: #Melee
}

// コマンド表 commandTables の行の id
#CommandTableId: #EntityID @rawgen(defined)

// コマンドテーブル
#CommandTable: {
	id!:      #CommandTableId
	name!:    #EntityName
	entries!: [...#CommandTableEntry]
}

// コマンドテーブルエントリ
#CommandTableEntry: {
	// 使う体の攻撃の id。bodyAttack と item のどちらか1つだけを書く
	bodyAttack?: #BodyAttackId
	if bodyAttack != _|_ {
		bodyAttack_ref: _bodyAttackIDs[bodyAttack] @rawgen(-)
		itemAbsent:     true & item == _|_         @rawgen(-)
	}

	// 使う武器のアイテムの id。近接攻撃を持つアイテムに限る
	item?: #ItemId
	if bodyAttack == _|_ {
		item!: _ @rawgen(-)
	}
	if item != _|_ {
		item_ref: _meleeItemIDs[item] @rawgen(-)
	}
	weight!: #EntryWeight
}

// 不調。痛みと身体機能の低下、回復の仕方、出血を持つ
#Condition: {
	id!:                      #ConditionTypeName
	name!:                    #EntityName
	description!:             #EntityDescription
	painPerSeverity!:         #ConditionAmountPerSeverity
	bodyFuncDropPerSeverity!: #ConditionAmountPerSeverity

	// 省くと ConditionSystem の管轄外になる
	recovery?: #RecoveryMode

	// progress_until_tend で未治療のとき1ターンに進行度を増やす量
	worsenPer?: #ConditionTimerRate

	// 治療済みで1ターンに進行度を減らす基準量
	recoverPer?:           #ConditionTimerRate
	bloodDropPerSeverity?: #ConditionAmountPerSeverity
	cause?:                #ConditionDeathCause

	// 起こりうる部位。省くと全身性の不調で、全身に付く
	parts?: [...#BodyPartId]
	if parts != _|_ {
		parts_ref: [for x in parts {_bodyPartIDs[x]}] @rawgen(-)
	}

	// 不調を起こす仕組み。攻撃で負う怪我と、きっかけの無い不調は省く
	onset?: #ConditionOnset
}

// 不調の重症度1段あたりの量。痛み、身体機能の低下、血液量の低下に使う
#ConditionAmountPerSeverity: int & >=0 & <=100

// 不調が血液量を尽きさせて倒したときの死因
#ConditionDeathCause: "hypothermia" | "illness" | "blood_loss"

// 不調を起こす仕組み。仕組みごとにちょうど1つの不調が持つ
#ConditionOnset: "cold" | "eating" | "fatigue" | "hunger"

// 不調の重症度
#ConditionSeverity: "minor" | "medium" | "severe" @rawgen(prefix)

// 不調の1ターンあたりの進行度の増減量
#ConditionTimerRate: int & >=1 & <=100

// 不調の id。Go の ConditionType 定数の値と同じ
#ConditionTypeName: string & strings.MinRunes(1) & strings.MaxRunes(50) & =~"^[a-z][a-z0-9_]*$"

// 消費可能アイテムの設定
#Consumable: {
	targetGroup!: #TargetGroup
	targetNum!:   #TargetNum
}

// 乗り物モジュール設定。装着すると燃料タンクの容量を広げる
#VehicleModule: {
	fuelCapacityBonus!: #FuelCapacityBonus
}

// ダメージ補正値
#DamageBonus: int & >=-100 & <=100

// 危険度。何日目かと北進度から決まる
#DangerLevel: int & >=0 & <=100

// 防御力。被ダメージを軽減する
#Defense: int & >=-100 & <=100

// 装着設定。乗り物の車体へ装着するとフィールドで設備として働くアイテムであることを表す
#Deployable: {
	// 車体のマスのどこに付くか。同じマスでは場所ごとに1つまで付く
	location!: #PartLocation
	// 付いていると乗り物が持つ働き。乗り物の行の drive がこの数を求める
	provides?: [...#PartRoleId]
	if provides != _|_ {
		provides_ref: [for x in provides {_partRoleIDs[x]}] @rawgen(-)
	}

	// 車体から外すのにも付けるのにも要る物。省くと何も要らない
	mount?: #Requirements
	// 耐久を満たすのに要る物。省くと溶接で直せない
	weld?:    #Requirements
	storage?: #StorageRaw
	// 点けている間に照らす
	lightSource?: #LightSource
	// 点けている間に暖める
	heatSource?: #HeatSource
}

// 部品の付く場所。下は車輪、真ん中は座席や収納や灯り、動力はペダルのような動かす仕組み
#PartLocation: "under" | "center" | "engine" @rawgen(prefix)

// 部品の働き。raw の partRoles の行で、乗り物の行の drive が数を求める
#PartRole: {
	id!:   #PartRoleId
	name!: #EntityName
}

// 部品の働きの行の id
#PartRoleId: #TableId @rawgen(defined)

// 運転に要る働き1つと、その数
#DriveRequirement: {
	role!:    #PartRoleId
	role_ref: _partRoleIDs[role] @rawgen(-)
	count!:   int & >=1
}

// 器用さ。クリティカル率に影響する
#Dexterity: int & >=-100 & <=100

// 会話データ
#Dialog: {
	messageKey!:    #MessageKey
	messageKey_ref: _dialogueIDs[messageKey] @rawgen(-)
}

// NPC の会話。member の dialog の messageKey が id を指す。ページの順に1ページずつ見せる
#Dialogue: {
	id!:    #MessageKey
	pages!: [...#DialoguePage] & [_, ...]
}

// 会話の1ページ。英語の msgid で、表示のとき query.T で訳す。<keyword> などのマークアップを含められる
#DialoguePage: string & strings.MinRunes(1)

// ダイス表記の個数指定。固定値も 1d1 のように書く。random.ParseDice でパースする
#Dice: string & =~"^[1-9][0-9]*d[1-9][0-9]*([+-][0-9]+)?$"

// 分解定義。これを持つ prop は殴って壊すと産出を落とす。toolCategory の道具を構えて壊すと多く得る
#Disassembly: {
	toolCategory?: #ToolCategoryId
	if toolCategory != _|_ {
		toolCategory_ref: _toolCategoryIDs[toolCategory] @rawgen(-)
	}
	toolRequired?: #DisassemblyToolRequired
	yields!:       [...#DisassemblyYield]
	bonus?:        [...#DisassemblyBonus]
}

// 分解のボーナス産出。minSkill か minGrade の少なくとも一方を指定する。両方指定した場合は両方を満たす必要がある
#DisassemblyBonus: {
	id!:    #ItemId
	id_ref: _itemIDs[id] @rawgen(-)

	// 産出個数のダイス表記
	count!: #Dice

	// 機械スキルがこの値以上で産出に加わる
	minSkill?: #SkillLevel

	// 工具グレードがこの値以上で産出に加わる
	minGrade?: #ToolGrade
}

// 分解産出の確率。百分率
#DisassemblyChance: int & >=1 & <=100

// 分解定義の道具が無いと殴っても削れないか
#DisassemblyToolRequired: bool

// 分解の産出エントリ。chance 省略は確定枠
#DisassemblyYield: {
	id!:    #ItemId
	id_ref: _itemIDs[id] @rawgen(-)

	// 産出個数のダイス表記
	count!:  #Dice
	chance?: #DisassemblyChance
}

// 扉ローデータ
#DoorRaw: {
	horizontalOpen!:   #SpriteKey
	horizontalClosed!: #SpriteKey
	verticalOpen!:     #SpriteKey
	verticalClosed!:   #SpriteKey
}

// ドロップ表 dropTables の行の id
#DropTableId: #EntityID @rawgen(defined)

// ドロップテーブル
#DropTable: {
	id!:   #DropTableId
	name!: #EntityName

	// 何も落とさない重み。省略すると0で、必ずどれかを落とす
	nothing?: #EntryWeight
	entries!: [...#DropTableEntry]
}

// ドロップテーブルエントリ
#DropTableEntry: {
	// ドロップする素材の id
	id!:     #ItemId
	id_ref:  _itemIDs[id] @rawgen(-)
	weight!: #EntryWeight
}

// 区域の中の街路の並べ方。grid は全てのチャンクの北と西に街路を引く。
// connected は区画を先に置き、門から区画の入口の前までを最短でつなぐ街路だけを引く
#StreetLayout: "grid" | "connected" @rawgen(prefix)

// 区域 districts の行の id
#DistrictId: #EntityID @rawgen(defined)

// 区域の種類。複数のチャンクにまたがる施設の集まり。枠ごとに大きさを重みで1つ選び、
// 余った縦の範囲から位置を選ぶ。区域は枠の縦の範囲 spacing - separation からはみ出さない
#District: {
	// 区域の種類の id。行の順が優先で、重なった後の種類の区域は出さない
	id!: #DistrictId
	// 区域に入ったときと現在地に出す名前
	name!: #EntityName
	// 当選の間隔。チャンク数
	spacing!: int & >=1
	// 隣の枠の区域との最小の空き。チャンク数。同じ種類の区域どうしも南北に接しないよう1以上にし、区域の外をひと続きに保つ
	separation!: int & >=1
	// 大きさの候補。区域ごとに重みで1つ選ぶ
	sizes!: [...#DistrictSize] & [_, ...]
	// 区域の高さは枠の縦の範囲 spacing - separation に収まる。収まらないと位置を引く範囲が空になる
	sizes_fit: [for s in sizes {s.h & <=(spacing - separation)}] @rawgen(-)
	// 地区の並べ方
	pattern!: #DistrictPattern
	// 地区の層。プレイヤーが入ってくる側から順に並べる。rings は外から内へ、rows は南から北へ
	layers!: [...#DistrictLayer] & [_, ...]
	// 外周に巡らせる塀の家具。北と南に門を開け、道は門を通って区域を抜ける。省けば塀を巡らせない
	fence?: #PropId
	if fence != _|_ {
		fence_ref: _propIDs[fence] @rawgen(-)
	}

	// 施設を建てるチャンクごとに湧かせる敵の数
	streetEnemies!: #Dice
	// 街路のタイル。省くと街路の格子を引かない
	street?: #TileId
	if street != _|_ {
		street_ref: _tileIDs[street] @rawgen(-)
	}

	// 街路の両端に置く植え込みのタイル。省くと植え込みを置かず、建物と道の間を空けない
	verge?: #TileId
	if verge != _|_ {
		verge_ref: _tileIDs[verge] @rawgen(-)
	}

	// 街路の両側の歩道。省くと歩道を描かず、街路の幅を全て street で塗る
	sidewalk?: #Sidewalk

	// 車道の中央線のタイル。省くと線を引かない
	centerLine?: #StreetCenterLine
	if centerLine != _|_ {
		centerLine_ref: [for t in [centerLine.north, centerLine.east, centerLine.south, centerLine.west] {_tileIDs[t]}] @rawgen(-)
	}

	// 街路の並べ方。省くと grid にする
	streetLayout?: #StreetLayout

	// 幹線から門へ向かう道の種類。省くと幹線と同じ道にする
	road?: #RoadId
	if road != _|_ {
		road_ref: _roadIDs[road] @rawgen(-)
	}

	// 区域に1つだけ建てる主の施設。区画を割り振る前に、その地区の真ん中か、だめなら真ん中に一番近い建てられる所へ一番大きく置き、残りの抽選からは外す
	landmark?: #FacilityId
	if landmark != _|_ {
		landmark_ref: _facilityIDs[landmark] @rawgen(-)
	}

	// 区域を挑戦の中で一度だけ出す。区域を出すリージョンを引いた一番南の段の始まりの行を含む枠か、その1つ北の枠の当選だけを置く
	once?: bool
	// 北の辺のすぐ外が全て下地の湖になる所にだけ置く。湖に接する区画は湖へ向き、桟橋を湖へ伸ばす。
	// 回せない部屋の絵の施設も北の湖へは向けられる
	shore?: bool
}

// 区域でない地物の置き方。南北に spacing チャンクの枠ごとに1つの当選を置き、隣の枠の当選と separation チャンク以上離す。
// 集落は spacing を枠の行数にだけ使い、置く所は道の計画が決める
#PointFeature: {
	// 地物の種類
	id!: #PointFeatureKind
	// 当選の間隔。チャンク数
	spacing!: int & >=2
	// 隣の枠の当選との最小の空き。チャンク数。集落では使わない
	separation!: int & >=0 & <spacing
	// 乱数の種を地物ごとにずらす値。行ごとに違う値にする。変えると同じ run の seed でも別の世界になる
	salt!: int & >=1
}

// 区域でない地物の種類
#PointFeatureKind: "settlement" | "landmark" @rawgen(prefix)

// 地上の道の網。全体に1つ。地上を南北に spanRows 行ずつの計画区間に分け、計画区間ごとに幹線から区域・集落・墜落現場へ道をつなぐ。
// 集落は道に接するチャンクに置く
#RoadNetwork: {
	// 帯を南から北まで貫く幹線の道の種類
	trunk!:    #RoadId
	trunk_ref: _roadIDs[trunk] @rawgen(-)
	// 計画区間の行数。チャンク数。集落の枠の行数で割り切れる値にし、集落の枠が計画区間の境目をまたがないようにする
	spanRows!: int & >=1
}

// 地上の生成の調整値。全体に1つ。新規開始で帯に写す
#OverworldGen: {
	wideArea!: #WideAreaGen
	facility!: #FacilityGen
}

// 広域の生成の調整値
#WideAreaGen: {
	// 屋外に撒く物を置くタイルの数に掛ける倍率
	lootMultiplier!: #GenAmountMultiplier
	// 市街地の街路に湧かせる敵の数に掛ける倍率
	enemyMultiplier!: #GenAmountMultiplier
	// 道沿いの散布にする半径。道・集落のチャンクと区域からこのチャンク数以内を道沿いにする
	roadsideRange!: int & >=0
	// 大物を乗せる位相の法。大物は候補タイルの 1/bigPhaseMod にだけ乗る
	bigPhaseMod!: int & >=1
	// 森のノイズの格子の間隔。チャンク数。塊の大きさの目安になる
	forestCell!: #NoiseCell
	// 湖のノイズの格子の間隔。チャンク数。塊の大きさの目安になる
	lakeCell!: #NoiseCell
	// 集落・名所・区域が出る枠の高さに掛ける倍率
	spacingMultiplier!: number & >0
}

// 施設の生成の調整値
#FacilityGen: {
	// 収納から引く回数と、床に置く物の山の数に掛ける倍率
	lootMultiplier!: #GenAmountMultiplier
	// 絵の敵のマスに敵を置く確率。1マスに1体までなので、1以上はすべてのマスに置く
	enemyMultiplier!: #GenAmountMultiplier
}

// 生成で置く量に掛ける倍率。0で何も置かない
#GenAmountMultiplier: number & >=0

// ノイズの格子の間隔。チャンク数
#NoiseCell: number & >0

// 道 roads の行の id
#RoadId: #EntityID @rawgen(defined)

// 道の種類。網の幹線と、区域・集落・墜落現場の行が id で指す。1つのチャンクで種類の違う道が交われば、幅の広い道を先に敷き、
// 交わる所は先の道のまま残す
#Road: {
	id!: #RoadId
	// 道のタイル
	tile!:    #TileId
	tile_ref: _tileIDs[tile] @rawgen(-)
	// 道の幅。タイル数
	width!: int & >=1
	// 道の両側の歩道。省くと歩道を描かず、道の幅を全て tile で塗る。両側の歩道の間に車道を残す
	sidewalk?: #Sidewalk
	if sidewalk != _|_ {
		sidewalk_fits: true & 2*sidewalk.width < width @rawgen(-)
	}

	// 車道の中央線のタイル。省くと線を引かない
	centerLine?: #StreetCenterLine
	if centerLine != _|_ {
		centerLine_ref: [for t in [centerLine.north, centerLine.east, centerLine.south, centerLine.west] {_tileIDs[t]}] @rawgen(-)
	}

	// 中央線は真ん中の境を挟む2列に引くので、歩道がその2列を食わないようにする。食うと線を書いても描かれない
	if centerLine != _|_ && sidewalk != _|_ {
		centerLine_onRoadway: true & sidewalk.width < div(width, 2)-1 @rawgen(-)
	}
}

// 道や街路の両側の歩道
#Sidewalk: {
	// 歩道のタイル
	tile!:    #TileId
	tile_ref: _tileIDs[tile] @rawgen(-)
	// 片側の幅。タイル数
	width!: int & >=1
}

// 区域の大きさの候補。w が帯の列数を超えるときは帯の全幅に詰める
#DistrictSize: {
	// 東西の幅。チャンク数
	w!: int & >=1
	// 南北の高さ。チャンク数
	h!: int & >=1
	// 抽選の重み
	weight!: int & >=1
}

// 地区の並べ方。rings は層を2つ持ち、1つ目を外側、2つ目を中心にする。
// rows は層を行で分け、rows を省いた層がちょうど1つあって残りの行を占める
#DistrictPattern: "rings" | "rows" @rawgen(prefix)

// 地区の層。候補の地区から区域の seed で1つ選ぶ
#DistrictLayer: {
	// 候補の地区
	zones!:    [...#ZoneId] & [_, ...]
	zones_ref: [for x in zones {_zoneIDs[x]}] @rawgen(-)

	// rows の並べ方で、この層が占める行の数
	rows?: int & >=1
	// 施設を建てるチャンクの数。省くと全てに建てる
	lots?: int & >=1
	// 施設を建てないチャンクの地面に撒く散布の種類
	scatter?: #ScatterZoneId
	if scatter != _|_ {
		scatter_ref: _scatterZoneIDs[scatter] @rawgen(-)
	}

	// 全てのチャンクに施設を建てる層は散布を撒く所が無い
	if lots == _|_ {
		scatterAbsent: true & scatter == _|_ @rawgen(-)
	}
}

// 湖の水面。湖のチャンクの外の陸からの距離を値ノイズで出入りさせ、岸から内へ浜、浅瀬、深い水と並べる
#LakeWater: {
	// 深い水のタイル
	deep!:    #TileId
	deep_ref: _tileIDs[deep] @rawgen(-)
	// 浅瀬のタイル
	shallow!:    #TileId
	shallow_ref: _tileIDs[shallow] @rawgen(-)
	// 浜のタイル
	beach!:    #TileId
	beach_ref: _tileIDs[beach] @rawgen(-)
	// 桟橋の板のタイル
	pier!:    #TileId
	pier_ref: _tileIDs[pier] @rawgen(-)
	// 桟橋が浅瀬を越えて深い水へ伸びる長さ。タイル数
	pierLength!: int & >=1
	// 浜の幅。タイル数
	beachWidth!: int & >=1
	// 浅瀬の幅。タイル数
	shallowWidth!: int & >=1
	// 岸を陸の側へ出入りさせる量。タイル数
	shoreWobble!: int & >=0
	// 岸の出入りの格子の間隔。タイル数
	shoreCell!: int & >=1
}

// ダンジョン dungeons の行の id
#DungeonId: #EntityID @rawgen(defined)

// フロアを生成して潜るダンジョン。id はステージの識別名で、遺跡の入口が指す
#Dungeon: {
	id!:          #DungeonId
	name!:        #EntityName
	description!: #EntityDescription

	// 背景画像のスプライトキー
	imageKey!: #EntityID

	// 敵を引く enemyTables の id
	enemyTable!:    #EnemyTableId
	enemyTable_ref: _enemyTableIDs[enemyTable] @rawgen(-)

	// アイテムを引く itemTables の id
	itemTable!:    #ItemTableId
	itemTable_ref: _itemTableIDs[itemTable] @rawgen(-)
	baseTemp!:     #StageBaseTemp

	// 次の階へ進むポータルの置物。warpNextTrigger を持つ行を指す
	nextPortal!:    #PropId
	nextPortal_ref: _propIDs[nextPortal] @rawgen(-)
	// 1つ上の階へ戻るポータルの置物。warpPrevTrigger を持つ行を指す
	prevPortal!:    #PropId
	prevPortal_ref: _propIDs[prevPortal] @rawgen(-)

	// フロアの間取りの抽選表。行の順に重みを積む
	planners!: [...#DungeonPlannerWeight] & [_, ...]
	// 遺跡の入口がこのダンジョンを引く重み。0 はデバッグで名前を指して入るだけの行で、一覧と試算に出さない
	entranceWeight!: int & >=0
	// フロアに置く敵の数
	enemyCount!: #RandInt
	// フロアに置くアイテムの数
	itemCount!: #RandInt

	// タイルに ground を書いた間取りが使う下地のタイル。そうした間取りを持つなら必須
	ground?: #TileId
	if len([for p in planners if _groundLayoutIDs[p.id] != _|_ {p}]) > 0 {
		ground!: _ @rawgen(-)
	}
	if ground != _|_ {
		ground_ref: _tileIDs[ground] @rawgen(-)
	}
}

// 乱数で決める数。base に 0 以上 spread 未満の乱数を足す
#RandInt: {
	base!:   int & >=0
	spread!: int & >=1
}

// 武器と道具の耐久。使うと減り、0で尽きる
#Charge: {
	// 耐久の上限。使える回数
	max!: #ChargeAmount
}

// 耐久の量
#ChargeAmount: int & >=1

// ためて使う物の種別。熱は燃やせる物を何でも受け、油と電気は同じ種別どうしで移し合う
#EnergyKind: "heat" | "oil" | "electric" @rawgen(prefix)

// ためる物の種別ごとの決まり。raw の energyKinds の行で、種別1つに行1つ
#EnergyKindRow: {
	id!: #EnergyKind
	// 燃やせる物をくべてためる。くべた量はほかの入れ物へ移せず、抜けない。偽なら同じ種別の入れ物どうしで移し、抜ける
	burnsFuel!: bool
}

// ためる量
#EnergyAmount: int & >=0

// ためる物。種別ごとに単位が違い、熱は熱量、油と電気は灯りが1分に使う量
#EnergyStore: {
	kind!: #EnergyKind
	// 上限。省くと上限が無い
	max?: #EnergyAmount & >=1
	// 生成時の量。省くと上限まで、上限も無ければ0
	initial?: #EnergyAmount
	if max != _|_ if initial != _|_ {
		initial_le_max: true & initial <= max @rawgen(-)
	}
}

// 働いている間、毎分使う
#EnergyConsumer: {
	kind!:      #EnergyKind
	perMinute!: #EnergyAmount & >=1
	// 点けるのに火種が要る
	ignite?: bool
}

// 確率
#Chance: number & >=0 & <=1

// 間取りが置くタイル。ground と書けば、ダンジョンの行の下地 ground を置く。欄の型は TileId だが、行の無い予約語 ground も入る
#LayoutTiles: {
	floor!: #TileId
	if floor != "ground" {
		floor_ref: _tileIDs[floor] @rawgen(-)
	}
	wall!: #TileId
	if wall != "ground" {
		wall_ref: _tileIDs[wall] @rawgen(-)
	}

	// 床に接しない壁を置き換えるタイル
	void!: #TileId
	if void != "ground" {
		void_ref: _tileIDs[void] @rawgen(-)
	}
}

// 間取り layouts の行の id
#LayoutId: #EntityID @rawgen(defined)

// ダンジョンのフロアの間取り。最初の段で部屋を決め、中の段を並びの順に走らせる
#Layout: {
	id!: #LayoutId
	// 中の段が置くタイル。絵の最初の段は絵のタイルを置き、これを使うのは絵の上に重ねる中の段だけである
	tiles!: #LayoutTiles
	// 最初の段の表の行の id
	start!:    #StartId
	start_ref: _startIDs[start] @rawgen(-)
	// 中の段の表の行の id
	steps!:    [...#StepId]
	steps_ref: [for x in steps {_stepIDs[x]}] @rawgen(-)
}

// 最初の段の表の行の id。最初の段の表はどれも1つの id の空間を共有する
#StartId: #EntityID @rawgen(defined)

// 矩形の部屋を、上端と下端に1つずつと rooms の数だけ置く最初の段
#RectRoomStart: {
	id!:    #StartId
	rooms!: #RandInt
	// 部屋の幅と高さ。それぞれ引く
	roomSize!: #RandInt
}

// 全面に壁を置く確率で撒く最初の段。部屋は後の段が決める
#NoiseStart: {
	id!:         #StartId
	wallChance!: #Chance
}

// 崩れた建物の矩形を部屋として置く最初の段
#BuildingStart: {
	id!:             #StartId
	buildings!:      #RandInt
	buildingWidth!:  #RandInt
	buildingHeight!: #RandInt
}

// 円に近い空き地を部屋として置く最初の段
#ClearingStart: {
	id!:        #StartId
	clearings!: #RandInt
	// 空き地の幅と高さ。それぞれ引く
	clearingSize!: #RandInt
}

// 施設の絵をそのまま置く最初の段。地図の大きさは絵が決める
#TemplateStart: {
	id!: #StartId
	// levels の絵の名前
	template!: #EntityID
}

// 欄を持たない最初の段
#SimpleStart: {
	id!:   #StartId
	kind!: #SimpleStartKind
}

// 欄を持たない最初の段の種類。full_room は全面を1つの部屋にする
#SimpleStartKind: "full_room" @rawgen(prefix)

// 中の段の表の行の id。中の段の表はどれも1つの id の空間を共有する
#StepId: #EntityID @rawgen(defined)

// 部屋どうしを直線の廊下で結ぶ段
#CorridorStep: {
	id!:    #StepId
	width!: int & >=1
}

// 部屋の入口に扉を置く段
#DoorStep: {
	id!:     #StepId
	chance!: #Chance
	// 置く扉の置物。扉の欄を持つ行を指す
	propId!:    #PropId
	propId_ref: _propIDs[propId] @rawgen(-)
}

// 1つの部屋を描き、柱・障害物・迷路・台座のどれかを足す段
#BigRoomStep: {
	id!:            #StepId
	pillarSpacing!: #RandInt
	// 障害物1つあたりの部屋の面積
	obstacleArea!: int & >=1
	// 迷路の壁に穴が開く確率
	mazeGapChance!:  #Chance
	platformRadius!: #RandInt
}

// セルラーオートマトンで壁を均し、床の連結を部屋にする段
#AutomataStep: {
	id!:         #StepId
	iterations!: int & >=1
	// 周囲9マスの壁がこの数以上なら壁にする
	wallNeighbors!: int & >=1 & <=9
	// 部屋とみなす床の連結の最小のマス数
	minRoomTiles!: int & >=1
}

// 床に2マス以上接する壁を床にして通路を広げる段
#WidenStep: {
	id!:     #StepId
	chance!: #Chance
}

// 床に壁を撒く段
#ScatterWallStep: {
	id!:     #StepId
	chance!: #Chance
}

// 全面を床にし、部屋の矩形に崩れた外壁と仕切りを描く段
#RuinedWallStep: {
	id!: #StepId
	// 外壁に穴が開く確率
	wallGapChance!: #Chance
	// 仕切りの壁に穴が開く確率
	partitionGapChance!: #Chance
}

// 2つの部屋を崩れた通路で結ぶ段
#RuinedPathStep: {
	id!: #StepId
	// 2つの部屋を通路で結ぶ確率
	chance!: #Chance
}

// 部屋から遠い床ほど木を置く段
#TreeStep: {
	id!: #StepId
	// 部屋から遠い床に木を置く確率
	density!: #Chance
	// 木の周りにも木を足す確率
	largeTreeChance!: #Chance
}

// 上端から下端への小道と、部屋どうしの小道を引く段
#TrailStep: {
	id!:      #StepId
	tile!:    #TileId
	tile_ref: _tileIDs[tile] @rawgen(-)
}

// 小さな円形の床を撒く段
#GladeStep: {
	id!:    #StepId
	spots!: #RandInt
}

// 欄を持たない中の段
#SimpleStep: {
	id!:   #StepId
	kind!: #SimpleStepKind
}

// 欄を持たない中の段の種類
// fill_wall は全面を壁で埋める。draw_rooms は部屋を床で描く。connect_rooms は並びの隣の部屋を太いL字の通路で結ぶ。
// debris は部屋に近い床ほど壁を撒く。forest_floor は全面を床にし部屋を円く描く。isolated_walls は床に接しない壁を void にする
#SimpleStepKind: "fill_wall" | "draw_rooms" | "connect_rooms" | "debris" | "forest_floor" | "isolated_walls" @rawgen(prefix)

// ダンジョンの間取りと、フロアごとに選ばれる重み
#DungeonPlannerWeight: {
	// 間取りの表の行の id
	id!:     #LayoutId
	id_ref:  _layoutIDs[id] @rawgen(-)
	weight!: #EntryWeight
}

// 攻撃属性
#Element: "NONE" | "FIRE" | "THUNDER" | "CHILL" | "PHOTON" @rawgen(prefix)

// 巣の敵を呼び続けるスポナー
#EnemySpawnerRaw: {
	// 湧かせる敵を引く enemyTables の id
	enemyTable!:    #EnemyTableId
	enemyTable_ref: _enemyTableIDs[enemyTable] @rawgen(-)
	// 巣として建てる施設。絵はこのスポナーを含む。俯瞰図には施設の記号を出す
	facility!:    #FacilityId
	facility_ref: _facilityIDs[facility] @rawgen(-)
	// 予告付きの災厄で拠点の北に現れるときの重み。災厄はこの欄を持つスポナーから重みで1つ引く。省くと災厄では現れない
	calamityWeight?: #EntryWeight
}

// 敵の表 enemyTables の行の id
#EnemyTableId: #EntityID @rawgen(defined)

// 敵テーブル
#EnemyTable: {
	id!:      #EnemyTableId
	name!:    #EntityName
	entries!: [...#EnemyTableEntry]
}

// 敵テーブルエントリ
#EnemyTableEntry: {
	id!:        #MemberId
	id_ref:     _memberIDs[id] @rawgen(-)
	weight!:    #EntryWeight
	minDanger!: #DangerLevel
	// 下限より小さいと、どの危険度でも抽選されない
	maxDanger!: #DangerLevel & >=minDanger

	// 1群あたりの敵数のダイス表記
	pack!: #Dice
}

// 説明文
#EntityDescription: string & strings.MinRunes(1) & strings.MaxRunes(200)

// 行の id の書式。表ごとの id の型は `#PropId: #EntityID @rawgen(defined)` のようにこれを参照し、別の Go の型にする
#EntityID: string & strings.MinRunes(1) & strings.MaxRunes(50)

// エンティティ名
#EntityName: string & strings.MinRunes(1) & strings.MaxRunes(50)

// テーブルエントリの重み。大きいほど選ばれやすい
#EntryWeight: number & >=0

// 装備ボーナス
#EquipBonus: {
	vitality!:  #Vitality
	strength!:  #Strength
	sensation!: #Sensation
	dexterity!: #Dexterity
	agility!:   #Agility
}

// 装備スロット。防具部位 + 手持ち欄
#EquipSlot: "HEAD" | "TORSO" | "ARMS" | "HANDS" | "LEGS" | "FEET" | "HAND1" | "HAND2" | "HAND3" | "HAND4" | "HAND5" @rawgen(prefix)

// 装備部位
#EquipmentCategory: "HEAD" | "TORSO" | "ARMS" | "HANDS" | "LEGS" | "FEET" | "JEWELRY" @rawgen(prefix)

// 施設 facilities の行の id
#FacilityId: #EntityID @rawgen(defined)

// 施設1種。区域の建物、集落、点在ランドマーク、墜落現場が、施設の絵をこの id で引く
#Facility: {
	// 施設の id。施設の絵の facility が指す
	id!: #FacilityId
	// 施設に湧く敵の表
	enemyTable!:    #EnemyTableId
	enemyTable_ref: _enemyTableIDs[enemyTable] @rawgen(-)
	// 施設が建つ地区と抽選の重み
	zones!: [...#FacilityZone]

	// 収納家具が荒らされて空になっている確率。0から100の百分率で、省略は0
	lootedChance?: int32 & >=0 & <=100

	// 建物の大きさの候補。チャンク数で、区画に収まらなければ小さくする。省けば 1×1
	footprints?: [...#FacilityFootprint]

	// 2チャンク以上の建物の中の繋がり。省けば rooms
	interior?: #FacilityInterior
}

// 建物の大きさの候補
#FacilityFootprint: {
	// 東西の幅。チャンク数
	w!: int & >=1
	// 南北の高さ。チャンク数
	h!: int & >=1
	// 抽選の重み
	weight!: int & >=1
}

// 2チャンク以上の建物の中の繋がり。rooms は部屋を扉で繋ぐ迷路、hall はチャンクの境に壁の無い広い空間
#FacilityInterior: "rooms" | "hall" @rawgen(prefix)

// 施設が出現する地区と抽選重み。市街地の一辺が minSpan 以上のときだけ抽選対象になる
#FacilityZone: {
	// 施設が建つ地区
	zone!:    #ZoneId
	zone_ref: _zoneIDs[zone] @rawgen(-)
	// 地区の中での抽選の重み
	weight!: int32 & >=1
	// 区域の長い方の辺がこのチャンク数以上のときだけ抽選する
	minSpan!: int32
	// 区域の北の端の危険度がこの値以上のときだけ抽選する。省けば1で、どの深さでも抽選する
	minDanger?: #DangerLevel & >=1
}

// 派閥タイプ
#FactionMemberType: "FactionNeutral"

// 疲労の段階。疲労の割合が from 以上の段階のうち from が最大のものになる
#FatigueStage: {
	id!:   #FatigueStageId
	name!: #EntityName
	from!: #NeedRatio

	// この段階で眠れるか。疲れが足りない段階は眠れない
	canSleep!: bool

	// HUD に出すバッジの色。省くとバッジを出さない
	badgeColor?: #PaletteColor

	// この段階で立つ過労の重症度。省くと立たない
	severity?: #ConditionSeverity
}

// 疲労の段階
#FatigueStageId: "rested" | "normal" | "tired" | "exhausted" @rawgen(prefix)

// 濡れの段階。濡れの量が0なら dry の段階、0より大きければ dry でない段階のうち割合が from 以上で from が最大のものになる
#WetnessStage: {
	id!:   #WetnessStageId
	name!: #EntityName
	from!: #NeedRatio

	// 乾いた段階か。量がちょうど0のときだけこの段階になる。省くと濡れた段階
	dry?: bool
	if dry != _|_ if dry {
		// 乾いた段階は量で選ぶので、from は意味を持たない
		dry_from: from & 0 @rawgen(-)
	}

	// この段階に移ったときのログの msgid。%s は濡れた者。省くと出さない
	reachedLog?: #EntityDescription

	// HUD に出すバッジの色。省くとバッジを出さない
	badgeColor?: #PaletteColor
}

// 濡れの段階
#WetnessStageId: "dry" | "damp" | "wet" | "soaked" @rawgen(prefix)

// 遠距離攻撃設定
#Fire: {
	accuracy!:       #Accuracy
	damage!:         #BaseDamage
	attackCount!:    #AttackCount
	element!:        #Element
	attackCategory!: #AttackCategory
	cost!:           #ActionCost
	targetGroup!:    #TargetGroup
	targetNum!:      #TargetNum
	// 弾を込めて撃つ武器だけが書く。省くと弾が要らず、撃つたびに残量だけが減る
	magazine?: #Magazine
}

// 弾倉。込める弾の種類と数、込める手間
#Magazine: {
	size!:         #MagazineSize
	reloadEffort!: #ReloadEffort
	ammoTag!:      #AmmoKindId
	ammoTag_ref:   _ammoKindIDs[ammoTag] @rawgen(-)
}

// 投げたときの値。投げ向きの物だけが書き、ほかの物は重さから導く
#Throw: {
	damage!:   #BaseDamage
	accuracy!: #Accuracy

	// 爆ぜる物の爆風。持つ物は命中の判定をせず、狙ったマスで爆ぜる
	blast?: #Blast
}

// 爆風。爆ぜたマスから radius マスまでの者すべてに効く
#Blast: {
	radius!: #BlastRadius

	// 爆風の属性。省くと無属性
	element?: #Element

	// 爆風に入った者に付ける不調。怪我は攻撃で部位に負うものなので付けない
	condition?: #ConditionTypeName
	if condition != _|_ {
		condition_ref:       _conditionIDs[condition]              @rawgen(-)
		condition_notInjury: true & (_injuryIDs[condition] == _|_) @rawgen(-)
	}
}

// 爆風の半径。マス数
#BlastRadius: int & >=1 & <=3

// 火種設定。持っていると、火種の要る物を点けられる道具を表す
#FireStarter: {}

// スイッチ。持ち物は「使う」で、置いてある物は隣に立って点け消しでき、オフで生まれる
#Switch: {}

// 脱出の装置。使うと惑星を脱出してクリアになる
#EscapeDevice: {}

// 乗り物 vehicles の行の id
#VehicleId: #EntityID @rawgen(defined)

// 乗って運転する物。車体は行の形のマスに部品を1つずつ付けたもので、体のどのマスに立っても運転できる。燃料タンクを持たない乗り物は燃料を使わない
#Vehicle: {
	id!:          #VehicleId
	name!:        #EntityName
	description!: #EntityDescription
	// 車体のマス。形はこの行で決まり、遊びの中で変えない。マスにはいつもフレームがあり、部品はその上に付ける。
	// 先頭のマスが位置で 0,0 に置き、ほかは前を北にしたその位置からの差で書く。帯の形の条件を守るため30マスを超えない
	body!:     [...#VehicleBodyTile] & [_, ...]
	body_fits: true & len(body) <= 30 @rawgen(-)
	// 車体のどのマスにも敷くフレームの絵。シートは field
	frameSpriteKey!: #SpriteKey
	// 運転に要る働きと数。付いた部品の provides を数えて足りれば走れる。省くといつでも走れる
	drive?: [...#DriveRequirement]
	// 燃料タンク。燃料のゲージと給油が容量を読むので、上限を書く
	energyStore?: #EnergyStore & {max!: _}
}

// 車体の1マス。parts は生まれたときに付いている部品で、車体に付ける物の行を並べる
#VehicleBodyTile: {
	dx!:    int
	dy!:    int
	parts?: [...#ItemId]
	if parts != _|_ {
		parts_ref: [for x in parts {_itemIDs[x]}] @rawgen(-)
	}
}

// タイルの植生の表。raw の foliageEffects の行で、植生がタイルの気温に足す補正を持つ。植生を足すときは raw にこの表の行を1つ足す
#Foliage: {
	id!:           #FoliageId
	tempModifier!: #TileTempModifier
}

// 植生の id
#FoliageId: #TableId @rawgen(defined)

// 鮮度の段階の境目と表示名と、食べたとき得る栄養の割合
#FreshnessStage: {
	id!:   #FreshnessStageId
	name!: #EntityName

	// この段階が始まる劣化量。食料の stageLength の何倍かで表す。経過した段階数以下で from が最大の段階になり、from の小さい順が新しいものからの並び順になる
	from!:             #FreshnessStageFrom
	nutritionPercent!: #NutritionPercent

	// 食べたときのログの msgid。%s は食べた者と食べ物
	eatLog!: #EntityDescription

	// メニューの行に鮮度を添えるか
	marker!: bool

	// 食べたとき食中毒を起こす確率。百分率。省くと起こさない
	illnessChancePercent?: #IllnessChancePercent
}

// 鮮度の段階が始まる劣化量。食料の stageLength の何倍か
#FreshnessStageFrom: int & >=0

// 鮮度の段階
#FreshnessStageId: "fresh" | "stale" | "rotten"

// 乗り物モジュールの燃料容量ボーナス。装着すると乗り物の燃料ポイントの上限がこの量だけ増える
#FuelCapacityBonus: int & >=0

// 持ち主の行を持たないチャンクの種類。地図記号の行がどの種類を表すかを指す
#GlyphChunk: "wasteland" | "forest" | "lake" @rawgen(prefix)

// 地面を覆う草や土の飾りの prop 1種と、選ばれる重み
#GroundCoverEntry: {
	ref!:    #DecorId
	weight!: int32 & >=1
}

// 回復固定量
#HealAmount: int & >=0 & <=9999

// 回復割合。0.0〜1.0
#HealRatio: number & >=0 & <=1

// 回復量の計算方式
#HealingValueType: "PERCENTAGE" | "ABSOLUTE" | "NUMERAL"

// 材質のkgあたり燃焼熱量。0 なら不燃で燃料にならない
#HeatPerKg: int & >=0 & <=10000

// 熱の到達半径。チェビシェフ距離、タイル単位
#HeatRadius: int & >=1 & <=100

// 熱源設定。近接する冷えたキャラの体温を上げる
#HeatSource: {
	radius!: #HeatRadius
	warmth!: #HeatWarmth
}

// 熱源がゲーム内の1分に上げる体温の量
#HeatWarmth: number & >=0

// 耐久値。削り切られると壊れる
#HitPoints: int & >=1 & <=9999

// 置物の硬さ。合う道具の倍率を掛けたあとのダメージから引く
#Hardness: int & >=1 & <=9999

// 空腹の段階。満腹度の割合が from 以上の段階のうち from が最大のものになる
#HungerStage: {
	id!:   #HungerStageId
	name!: #EntityName
	from!: #NeedRatio

	// 食べてこの段階に達したときのログの msgid。%s は食べた者。省くと出さない
	reachedLog?: #EntityDescription

	// 寝ている者を起こす段階か
	wakesSleeper?: bool

	// HUD に出すバッジの色。省くとバッジを出さない
	badgeColor?: #PaletteColor

	// この段階で立つ栄養失調の重症度。省くと立たない
	severity?: #ConditionSeverity
}

// 空腹の段階
#HungerStageId: "satiated" | "normal" | "hungry" | "starving" @rawgen(prefix)

// 病気を起こす確率。百分率
#IllnessChancePercent: int & >=0 & <=100

// 画像ファイルパス
#ImagePath: string & strings.MinRunes(1) & strings.MaxRunes(200) & =~"^[a-zA-Z0-9_/\\-]+\\.[a-zA-Z0-9]+$"

// 耐寒性能
#InsulationCold: int & >=-100 & <=100

// 耐暑性能
#InsulationHeat: int & >=-100 & <=100

// プレイヤーキャラクターかどうか
#IsPlayer: bool

// アイテム items の行の id
#ItemId: #EntityID @rawgen(defined)

// アイテム
#Item: {
	id!:              #ItemId
	name!:            #EntityName
	description!:     #EntityDescription
	spriteSheetName!: #SpriteSheetName
	spriteKey!:       #SpriteKey
	value!:           #ItemValue

	// アイテム重量
	weight?:            #Weight
	providesNutrition?: #NutritionAmount
	stageLength?:       #StageLengthMinutes
	consumable?:        #Consumable
	providesHealing?:   #ProvidesHealing
	remedy?:            #Remedy
	wearable?:          #Wearable
	equipBonus?:        #EquipBonus
	ammo?:              #Ammo
	vehicleModule?:     #VehicleModule
	deployable?:        #Deployable
	melee?:             #Melee
	fire?:              #Fire
	book?:              #Book

	// 食べたとき食中毒を起こす確率の下限。鮮度の段階の確率と大きい方で引く
	eatIllnessChancePercent?: #IllnessChancePercent

	// 道具の性質。合う物を殴って壊すと速く多く得て、手の届く範囲にあればクラフトの要求を満たす
	tool?: #Tool

	// 携行光源。装備すると owner を照らす
	lightSource?: #LightSource

	// 耐久。近接攻撃か射撃を持つ行は必ず持つ。持たないと尽きずに使い続けられる
	charge?: #Charge
	if melee != _|_ || fire != _|_ {
		charge!: _ @rawgen(-)
	}

	// 車体に付ける物は耐久を持つ。ためる物は耐久と同じ残りの表示を使うので持たない
	if deployable != _|_ if energyStore == _|_ {
		charge!: _ @rawgen(-)
	}

	// 耐久とためた量は同じ残りとして束ねと表示に出るので、1つの行は片方だけを持つ
	if charge != _|_ {
		energyStore_absent: true & energyStore == _|_ @rawgen(-)
	}

	// ためる物と、働いている間に使う物
	energyStore?:    #EnergyStore
	energyConsumer?: #EnergyConsumer
	// 使う物は点け消しする。自分にためないで使う物は、載せた乗り物から引く車載の設備に限る。両方を持つ行は同じ種別をためて使う
	if energyConsumer != _|_ {
		switch!: _ @rawgen(-)
	}
	if energyConsumer != _|_ if energyStore == _|_ {
		deployable!: _ @rawgen(-)
	}
	if energyConsumer != _|_ if energyStore != _|_ {
		energyKind_match: true & energyStore.kind == energyConsumer.kind @rawgen(-)
	}

	// 照らすか暖める設備は、点け消しして使う
	if deployable != _|_ if deployable.lightSource != _|_ || deployable.heatSource != _|_ {
		energyConsumer!: _ @rawgen(-)
	}

	// 材質。可燃性と燃焼熱量を導く。可燃な材質のアイテムは地面に置いて着火したり火にくべて燃やせる
	material?: #MaterialId

	// 火種。持っていると、火種の要る物を点けられる
	fireStarter?: #FireStarter
	switch?:      #Switch
	// スイッチを持つ物は使うメニューで点け消しする。使うメニューはバックパックの物だけを並べるので、手持ち欄に入らないよう近接攻撃も射撃も持たない
	if switch != _|_ {
		meleeAbsent: true & melee == _|_ @rawgen(-)
		fireAbsent:  true & fire == _|_  @rawgen(-)
	}

	// 装着する物は車体に装着して働くので、携行光源を持たない
	if deployable != _|_ {
		lightSourceAbsent: true & lightSource == _|_ @rawgen(-)
	}

	// 脱出の装置。使うとクリアになる
	escapeDevice?: #EscapeDevice

	// 投げたときの値。書かない物は重さから導く
	throw?: #Throw

	// 食べたときにだけ働くので、栄養を持つ行にだけ書ける
	if eatIllnessChancePercent != _|_ {
		providesNutrition!: _ @rawgen(-)
	}

	// 食べる・使うの効果を持つ物は、食べたり使ったりすると無くなる消費物にする
	for f in [providesNutrition, providesHealing, remedy, escapeDevice] if f != _|_ {
		consumable!: _ @rawgen(-)
	}

	// 解体に使う分類の道具は手に構えて殴ったときに効くので、近接の値を持たせる
	if tool != _|_ for c in tool.categories if _disassemblyToolCategoryIDs[c] != _|_ {
		melee!: _ @rawgen(-)
	}
}

// アイテムコレクション。各エントリを chance の確率で独立に判定する。複数当選することもありうる
#ItemCollection: {
	id!:      #ItemGroupId
	name!:    #EntityName
	entries!: [...#ItemCollectionEntry]
}

// アイテムコレクションのエントリの出現確率。百分率。書き忘れて0になった行を弾くため0は許さない
#ItemCollectionChance: number & <=100 & >0

// アイテムコレクションエントリ
#ItemCollectionEntry: {
	id!:     #ItemId
	id_ref:  _itemIDs[id] @rawgen(-)
	chance!: #ItemCollectionChance

	// 1山あたりの個数のダイス表記
	pack!: #Dice
}

// アイテム所持数
#ItemCount: int & >=1 & <=9999

// アイテムグループの行の id。itemGroups と itemCollections は1つの id の空間を共有する
#ItemGroupId: #EntityID @rawgen(defined)

// アイテムグループ。エントリ群から weight の比で1つだけ選ぶ
#ItemGroup: {
	id!:      #ItemGroupId
	name!:    #EntityName
	entries!: [...#ItemGroupEntry]
}

// アイテムグループエントリ
#ItemGroupEntry: {
	id!:     #ItemId
	id_ref:  _itemIDs[id] @rawgen(-)
	weight!: #EntryWeight

	// 1山あたりの個数のダイス表記
	pack!: #Dice
}

// アイテムの表 itemTables の行の id
#ItemTableId: #EntityID @rawgen(defined)

// アイテムテーブル
#ItemTable: {
	id!:      #ItemTableId
	name!:    #EntityName
	entries!: [...#ItemTableEntry]
}

// アイテムテーブルエントリ。アイテムグループかアイテムコレクションを参照する
#ItemTableEntry: {
	// 参照するアイテムグループかアイテムコレクションの id
	id!:        #ItemGroupId
	id_ref:     _itemGroupIDs[id] @rawgen(-)
	weight!:    #EntryWeight
	minDanger!: #DangerLevel
	// 下限より小さいと、どの危険度でも抽選されない
	maxDanger!: #DangerLevel & >=minDanger
}

// 売買価格
#ItemValue: int & >=0 & <=99999

// 開始チャンクに置く墜落現場の候補1種
#CrashSite: {
	// 施設の id。施設の絵の facility が指す
	id!:    #FacilityId
	id_ref: _facilityIDs[id] @rawgen(-)
	// 開始チャンクでこの墜落現場を引く重み
	weight!: int32 & >=1
	// 墜落現場へ向かう道の種類。省くと幹線と同じ道にする
	road?: #RoadId
	if road != _|_ {
		road_ref: _roadIDs[road] @rawgen(-)
	}
}

// 生物群系 biomes の行の id
#BiomeId: #TableId @rawgen(defined)

// 生物群系の大分類。広域の表のマスを、年平均の気温と年降水量の範囲で引く。範囲は下限を含み上限を含まず、省いた側は果てまで続く。
// 標高の下限を持つ行は、その標高以上の陸のマスで範囲の行より先に引き、気温と降水の範囲を持たない。
// 範囲の行どうしの重なりと隙間と、範囲の向きは raw の検証が弾く
#Biome: {
	id!: #BiomeId
	// 年平均の気温の下限。℃
	minTemp?: int
	// 年平均の気温の上限。℃
	maxTemp?: int
	// 年降水量の下限。mm
	minPrecip?: int & >=0
	// 年降水量の上限。mm
	maxPrecip?: int & >0
	// 標高の下限。m
	minElevation?: int & >0
	// 広域の表の絵で塗る色
	color!: #PaletteColor
}

// 生物群系の違い biomeVariants の行の id
#BiomeVariantId: #TableId @rawgen(defined)

// 生物群系の大分類の下の違い。マスの大分類に属する行から、大分類と別のノイズで重みを付けて1つを引く。値は大分類から受け継がない
#BiomeVariant: {
	id!:       #BiomeVariantId
	biome!:    #BiomeId
	biome_ref: _biomeIDs[biome] @rawgen(-)
	weight!:   int32 & >=1
}

// リージョン regions の行の id
#RegionId: #EntityID @rawgen(defined)

// 北への旅を危険度で区切った土地。出す区域・目印・散布・寒さを決める。危険度の範囲が同じ行は1つの段で、
// 挑戦ごとに段から1つを重みで引く
#Region: {
	id!: #RegionId
	// 受け持つ危険度の下端。区域の北の端とチャンクの北の端の危険度で比べる
	minDanger!: #DangerLevel & >=1
	// 受け持つ危険度の上端。省けば果てまで受け持つ
	maxDanger?: #DangerLevel & >=minDanger
	// 同じ段の行から1つを引くときの重み
	weight!: int32 & >=1
	// 出してよい区域。ここに無い区域は、このリージョンでは出ない
	districts!:    [...#DistrictId] & [_, ...]
	districts_ref: [for d in districts {_districtIDs[d]}] @rawgen(-)
	// 原野の目印と重み
	landmarks!: [...#RegionLandmark] & [_, ...]
	// 道から離れた野と道沿いの散布
	wild!:        #ScatterZoneId
	wild_ref:     _scatterZoneIDs[wild]     @rawgen(-)
	roadside!:    #ScatterZoneId
	roadside_ref: _scatterZoneIDs[roadside] @rawgen(-)
	// 緯度の寒さに足す℃。同じ段の候補どうしで寒さに差をつけるときだけ使う。段どうしの北ほど寒い順は緯度の寒さが受け持つ
	coldOffset?: int32 & <=0
	// 下地の森。省けば森を出さない
	forest?: #TerrainForest
	// 下地の湖。省けば湖を出さない
	lake?: #TerrainLake
}

// 下地の地形がチャンクに出るかを決めるノイズの閾値。ノイズがこの値を超えるチャンクに出る。大きいほど少ない
#TerrainThreshold: number & >0 & <1

// リージョンの下地の森。チャンクの単位で塊になって広がり、木を濃く撒く。道は森を避けるが、回り込む方が遠ければ突っ切る
#TerrainForest: {
	threshold!: #TerrainThreshold
	// 森のチャンクに撒く散布の種類
	scatter!:    #ScatterZoneId
	scatter_ref: _scatterZoneIDs[scatter] @rawgen(-)
}

// リージョンの下地の湖。チャンクの単位で塊になり、道と区域は湖のチャンクを避ける
#TerrainLake: {
	threshold!: #TerrainThreshold
	water!:     #LakeWater
}

// リージョンの原野に置く目印1種。施設の絵で描く施設を、目印の当選チャンクに置く
#RegionLandmark: {
	// 置く施設の id。地図の記号もこの id で引く
	landmark!:    #FacilityId
	landmark_ref: _facilityIDs[landmark] @rawgen(-)
	// 目印の当選チャンクで、この施設を引く重み
	weight!: int32 & >=1
}

// 光の強さ。0 が真っ暗、1 が最大
#LightLevel: number & >=0 & <=1

// 光の到達半径（タイル単位）
#LightRadius: int & >=1 & <=100

// 光源設定
#LightSource: {
	radius!: #LightRadius
	color!:  #PaletteColor
}

// マガジン容量
#MagazineSize: int & >=1 & <=100

// 地図の記号 mapGlyphs の行の id
#MapGlyphId: #EntityID @rawgen(defined)

// 俯瞰地図の記号1種。id は地物・施設の種別 id
#MapGlyph: {
	id!:    #MapGlyphId
	glyph!: string
	name!:  string
	color!: #PaletteColor
	order!: int32

	// この記号で描く、持ち主の行を持たないチャンクの種類。施設と集落とランドマークの記号は持ち主の行の id で引くので省く
	chunk?: #GlyphChunk
}

// 材質の表。表示名と燃焼の熱量を持つ。燃料熱量は材質のkgあたり熱量へ重量を掛けて導き、
// 不燃の材質は係数0で燃料にならない。材質を足すときは raw にこの表の行を1つ足す
#Material: {
	id!:        #MaterialId
	name!:      #EntityName
	heatPerKg!: #HeatPerKg

	// 分解で戻る素材。無い材質のアイテムは分解できない
	disassembly?: #MaterialDisassembly
}

// member の体が持つ欲求
#MemberNeed: "hunger" | "fatigue" | "wetness" | "body_temp" @rawgen(prefix)

// 材質の id
#MaterialId: #TableId @rawgen(defined)

// 素材必要数
#MaterialAmount: int & >=1 & <=99

// 材質のアイテムを分解したときに戻る素材
#MaterialDisassembly: {
	item!:    #ItemId
	item_ref: _itemIDs[item] @rawgen(-)

	// 素材1個に要るアイテムの重さ
	perWeight!: #Weight
}

// 近接攻撃設定
#Melee: {
	accuracy!:       #Accuracy
	damage!:         #BaseDamage
	attackCount!:    #AttackCount
	element!:        #Element
	attackCategory!: #AttackCategory
	cost!:           #ActionCost
	targetGroup!:    #TargetGroup
	targetNum!:      #TargetNum
}

// member の行の id
#MemberId: #EntityID @rawgen(defined)

// メンバー
#Member: {
	id!:     #MemberId
	name!:   #EntityName
	player?: #IsPlayer
	// 体が持つ欲求。持つ欲求だけが進み、体の訴えになる。食べる・眠る・暖まる道を持つ者だけに書く。AI はその道を持たないので、AI で動く者には書かない
	needs?:           [...#MemberNeed]
	abilities!:       #Abilities
	spriteSheetName!: #SpriteSheetName
	spriteKey!:       #SpriteKey
	lightSource?:     #LightSource
	factionType?:     #FactionMemberType
	combatPolicy?:    #CombatPolicyType
	movementPattern?: #MovementPatternType
	dialog?:          #Dialog

	// プレイヤーキャラクターでは省略可能
	commandTableId?: #CommandTableId
	if commandTableId != _|_ {
		commandTableId_ref: _commandTableIDs[commandTableId] @rawgen(-)
	}

	// プレイヤーキャラクターでは省略可能
	dropTableId?: #DropTableId
	if dropTableId != _|_ {
		dropTableId_ref: _dropTableIDs[dropTableId] @rawgen(-)
	}

	// 死んだときに足元へ残す跡。省くと何も残さない
	remainsId?: #RemainsId
	if remainsId != _|_ {
		remainsId_ref: _remainsIDs[remainsId] @rawgen(-)
	}

	// 生成時に装備して持たせるアイテム。startingItems より先に持たせる
	startingEquips?: [...#ProfessionEquip]
	if startingEquips != _|_ {
		startingEquips_ref: [for x in startingEquips {_itemIDs[x.name]}] @rawgen(-)
	}

	// 生成時にバックパックへ持たせるアイテム
	startingItems?: [...#ProfessionItem]
	if startingItems != _|_ {
		startingItems_ref: [for x in startingItems {_itemIDs[x.name]}] @rawgen(-)
	}

	// 店の在庫。持つ member は店を開く
	stock?: [...#ProfessionItem]
	if stock != _|_ {
		stock_ref: [for x in stock {_itemIDs[x.name]}] @rawgen(-)
	}
}

// メッセージリソースのキー
#MessageKey: string & strings.MinRunes(1) & strings.MaxRunes(100) & =~"^[a-z][a-z0-9_]*$"

// 非戦闘時の移動パターン。converge は距離の地図を下って的へ寄り集まる動きで、戦闘の状態遷移より先に効く
#MovementPatternType: "random" | "patrol" | "wallHug" | "stationary" | "wander" | "territorial" | "swarm" | "converge"

// 最大値に対する割合
#NeedRatio: number & >=0 & <=1

// 栄養価
#NutritionAmount: int & >=0 & <=9999

// 食料から得る栄養の満額に対する割合。百分率
#NutritionPercent: int & >=0 & <=100

// 上へ移るときに標準の移動に足す移動コスト
#PassCost: int & >=1 & <=9999

// 通り方。持たない地形と置物は通れない
#Passable: {
	// 省くと素通り。0 と省略で同じ意味を2通りに書けないよう1以上にする
	cost?: #PassCost
}

// 治療の質。基準100の倍率。100が標準、150で回復1.5倍
#Potency: int & >=1 & <=9999

// 職業
#Profession: {
	id!:          #ProfessionId
	name!:        #EntityName
	description!: #EntityDescription
	abilities!:   #Abilities
	skills?:      [...#ProfessionSkill]
	items!:       [...#ProfessionItem]
	equips!:      [...#ProfessionEquip]

	// 開発用の職業か。立てると Debug の設定のときだけ選べる
	debug?: bool
}

// 職業初期装備
#ProfessionEquip: {
	name!: #ItemId
	slot!: #EquipSlot
}

// 職業ID
#ProfessionId: #TableId @rawgen(defined)

// 職業初期所持アイテム
#ProfessionItem: {
	name!:  #ItemId
	count!: #ItemCount
}

// 職業スキル初期値
#ProfessionSkill: {
	id!:    #SkillId
	id_ref: _skillIDs[id] @rawgen(-)
	value!: #SkillLevel
}

// 熟練の効果倍率の id。技能と能力値から導く行動ごとの倍率を指す。怪我・病気・疲労・空腹による身体機能の低下は別に扱う
#ProficiencyId: "fire_resist" | "thunder_resist" | "chill_resist" | "photon_resist" | "cold_progress" | "hunger_progress" | "healing_effect" | "max_weight" | "exploration" | "enemy_vision" | "night_vision" | "move_cost" | "craft_cost" | "smith_quality" | "buy_price" | "sell_price" | "heavy_armor" | "sword_damage" | "spear_damage" | "fist_damage" | "bow_damage" | "handgun_damage" | "rifle_damage" | "cannon_damage" | "sword_accuracy" | "spear_accuracy" | "fist_accuracy" | "bow_accuracy" | "handgun_accuracy" | "rifle_accuracy" | "cannon_accuracy" | "throw_damage" | "throw_accuracy" @rawgen(prefix)

// 熟練の効果倍率のスキルLv1あたりの変化量。百分率
#ProficiencyPerLevel: int & >=-100 & <=100

// 置物 props の行の id
#PropId: #EntityID @rawgen(defined)

// 置物
#Prop: {
	id!:           #PropId
	name!:         #EntityName
	description!:  #EntityDescription
	spriteRender!: #SpriteRender
	animKeys?:     [...#SpriteKey]
	// 省くと通れない
	passable?: #Passable

	// 偽か書き忘れだと見通せない
	seeThrough!: bool

	// 耐久。省略した prop は殴れない
	hp?: #HitPoints
	// 1撃のダメージからこの値を引く。省くと引かない
	hardness?: #Hardness
	if hardness != _|_ {
		hp!: _ @rawgen(-)
	}
	lightSource?:     #LightSource
	heatSource?:      #HeatSource
	bedding?:         #Bedding
	door?:            #DoorRaw
	enemySpawner?:    #EnemySpawnerRaw
	warpNextTrigger?: #WarpNextTriggerRaw
	warpPrevTrigger?: #WarpPrevTriggerRaw
	dungeonEntrance?: #DungeonEntranceRaw
	storage?:         #StorageRaw
	disassembly?:     #Disassembly
	wreck?:           #Wreck
	// 道具の性質。働いていて手の届く範囲にあればクラフトの要求を満たす
	tool?: #Tool

	// 点け消しと、ためて使う物。持ち物と同じ決まりで働く。置物は自分にためて使う
	switch?:         #Switch
	energyStore?:    #EnergyStore
	energyConsumer?: #EnergyConsumer
	if energyConsumer != _|_ {
		switch!:          _                                              @rawgen(-)
		energyStore!:     _                                              @rawgen(-)
		energyKind_match: true & energyStore.kind == energyConsumer.kind @rawgen(-)
	}

	// 働いている間に、いつもの絵の代わりに描く絵。2つ以上並べるとコマ送りする。点け消しする置物だけが持つ
	switchSpriteKeys?: [...#SpriteKey]
	if switchSpriteKeys != _|_ {
		switch!:                   _                                @rawgen(-)
		switchSpriteKeys_nonEmpty: true & len(switchSpriteKeys) > 0 @rawgen(-)
	}

	// 壊れたときに足元へ残す跡。省くと何も残さない
	remainsId?: #RemainsId
	if remainsId != _|_ {
		remainsId_ref: _remainsIDs[remainsId] @rawgen(-)
	}
}

// 基準点から相対の位置に置くエンティティ1個
#PropSpot: {
	name!: #PropId
	dx!:   int32
	dy!:   int32
}

// 回復効果
#ProvidesHealing: {
	valueType!: #HealingValueType
	amount!:    #HealAmount
	ratio!:     #HealRatio
}

// 地面の飾り decors の行の id
#DecorId: #EntityID @rawgen(defined)

// 草や土の模様のような地面の飾り。置物でもアイテムでもなく、通行・操作・拾得・積み込みのどれにも関わらない
#Decor: {
	id!:           #DecorId
	name!:         #EntityName
	spriteRender!: #SpriteRender
}

// 跡 remains の行の id
#RemainsId: #EntityID @rawgen(defined)

// 敵や物が消えた跡に床へ残す装飾。描画順は跡の段に決まっているので行に持たない
#Remains: {
	id!:              #RemainsId
	name!:            #EntityName
	spriteSheetName!: #SpriteSheetName
	// 跡の形の候補。置くマスの座標から1つを選ぶ
	spriteKeys!: [...#SpriteKey] & [_, ...]
}

// パレットの色の名前。色の値は Go の widgets/theme が持つ
#PaletteColor: "black" | "gray1" | "gray2" | "gray3" | "gray4" | "gray5" | "gray6" | "gray7" | "gray8" | "gray9" | "white" | "slate1" | "slate2" | "slate3" | "slate4" | "slate5" | "red1" | "red2" | "red3" | "red4" | "orange2" | "orange3" | "orange4" | "orange5" | "amber2" | "amber3" | "yellow3" | "yellow5" | "olive2" | "olive3" | "olive4" | "green1" | "green2" | "green3" | "green4" | "teal3" | "cyan3" | "blue2" | "blue3" | "blue4" | "blue5" | "indigo3" | "indigo4" | "violet3" | "purple2" | "purple3" | "magenta3" | "pink2" | "pink3" | "peach5" | "brown1" | "brown2" | "tan3" | "tan4" @rawgen(prefix)

// 射程の超過1タイルあたりの命中の低下。百分率
#RangePenaltyPercent: int & >=0 & <=100

// 射程。タイル
#RangeTiles: int & >=1 & <=50

// ローデータ全体。TOMLファイルのルート構造を定義する
#Raws: {
	items?:            [...#Item]
	bodyAttacks?:      [...#BodyAttack]
	recipes?:          [...#Recipe]
	members?:          [...#Member]
	commandTables?:    [...#CommandTable]
	dropTables?:       [...#DropTable]
	itemGroups?:       [...#ItemGroup]
	itemCollections?:  [...#ItemCollection]
	itemTables?:       [...#ItemTable]
	enemyTables?:      [...#EnemyTable]
	facilities?:       [...#Facility]
	districts?:        [...#District]
	pointFeatures?:    [...#PointFeature]
	regions?:          [...#Region]
	remains?:          [...#Remains]
	decors?:           [...#Decor]
	crashSites?:       [...#CrashSite]
	biomes?:           [...#Biome]
	biomeVariants?:    [...#BiomeVariant]
	scatterZones?:     [...#ScatterZone]
	mapGlyphs?:        [...#MapGlyph]
	spriteSheets?:     [...#SpriteSheet]
	tiles?:            [...#Tile]
	props?:            [...#Prop]
	vehicles?:         [...#Vehicle]
	professions?:      [...#Profession]
	conditions?:       [...#Condition]
	bodyParts?:        [...#BodyPart]
	skills?:           [...#Skill]
	skillCategories?:  [...#SkillCategory]
	attackTypes?:      [...#AttackType]
	weathers?:         [...#Weather]
	shelterEffects?:   [...#ShelterEffect]
	energyKinds?:      [...#EnergyKindRow]
	waterEffects?:     [...#WaterEffect]
	foliageEffects?:   [...#Foliage]
	hungerStages?:     [...#HungerStage]
	fatigueStages?:    [...#FatigueStage]
	wetnessStages?:    [...#WetnessStage]
	freshnessStages?:  [...#FreshnessStage]
	materials?:        [...#Material]
	toolCategories?:   [...#ToolCategory]
	partRoles?:        [...#PartRole]
	ammoKinds?:        [...#AmmoKind]
	zones?:            [...#Zone]
	timesOfDay?:       [...#TimeOfDay]
	seasons?:          [...#Season]
	dungeons?:         [...#Dungeon]
	layouts?:          [...#Layout]
	rectRoomStarts?:   [...#RectRoomStart]
	noiseStarts?:      [...#NoiseStart]
	buildingStarts?:   [...#BuildingStart]
	clearingStarts?:   [...#ClearingStart]
	templateStarts?:   [...#TemplateStart]
	simpleStarts?:     [...#SimpleStart]
	corridorSteps?:    [...#CorridorStep]
	doorSteps?:        [...#DoorStep]
	bigRoomSteps?:     [...#BigRoomStep]
	automataSteps?:    [...#AutomataStep]
	widenSteps?:       [...#WidenStep]
	scatterWallSteps?: [...#ScatterWallStep]
	ruinedWallSteps?:  [...#RuinedWallStep]
	ruinedPathSteps?:  [...#RuinedPathStep]
	treeSteps?:        [...#TreeStep]
	trailSteps?:       [...#TrailStep]
	gladeSteps?:       [...#GladeStep]
	simpleSteps?:      [...#SimpleStep]
	settlements?:      [...#Settlement]
	dialogues?:        [...#Dialogue]
	roadNetwork?:      #RoadNetwork
	overworldGen?:     #OverworldGen
	roads?:            [...#Road]

	// 計画区間の行数は集落の枠の行数で割り切れる。割り切れないと、境目をまたぐ枠に両側の計画区間が集落を1つずつ置く
	roadSpanRows_divisible: {if roadNetwork != _|_ for f in pointFeatures if f.id == "settlement" {(f.id): 0 & mod(roadNetwork.spanRows, f.spacing)}} @rawgen(-)

	// id は表ごとに一意にする。重複すると同じ id に別の行番号が入り、値が食い違う
	bodyAttackIds_unique:     {for i, x in bodyAttacks {(x.id): i}}        @rawgen(-)
	facilityIds_unique:       {for i, x in facilities {(x.id): i}}         @rawgen(-)
	toolCategoryIds_unique:   {for i, x in toolCategories {(x.id): i}}     @rawgen(-)
	partRoleIds_unique:       {for i, x in partRoles {(x.id): i}}          @rawgen(-)
	ammoKindIds_unique:       {for i, x in ammoKinds {(x.id): i}}          @rawgen(-)
	zoneIds_unique:           {for i, x in zones {(x.id): i}}              @rawgen(-)
	materialIds_unique:       {for i, x in materials {(x.id): i}}          @rawgen(-)
	foliageEffectIds_unique:  {for i, x in foliageEffects {(x.id): i}}     @rawgen(-)
	districtIds_unique:       {for i, x in districts {(x.id): i}}          @rawgen(-)
	regionIds_unique:         {for i, x in regions {(x.id): i}}            @rawgen(-)
	remainsIds_unique:        {for i, x in remains {(x.id): i}}            @rawgen(-)
	decorIds_unique:          {for i, x in decors {(x.id): i}}             @rawgen(-)
	scatterZoneIds_unique:    {for i, x in scatterZones {(x.id): i}}       @rawgen(-)
	mapGlyphIds_unique:       {for i, x in mapGlyphs {(x.id): i}}          @rawgen(-)
	settlementIds_unique:     {for i, x in settlements {(x.id): i}}        @rawgen(-)
	roadIds_unique:           {for i, x in roads {(x.id): i}}              @rawgen(-)
	pointFeatureIds_unique:   {for i, x in pointFeatures {(x.id): i}}      @rawgen(-)
	pointFeatureSalts_unique: {for i, x in pointFeatures {"\(x.salt)": i}} @rawgen(-)
	bodyPartIds_unique:       {for i, x in bodyParts {(x.id): i}}          @rawgen(-)
	conditionIds_unique:      {for i, x in conditions {(x.id): i}}         @rawgen(-)
	attackTypeIds_unique:     {for i, x in attackTypes {(x.id): i}}        @rawgen(-)
	skillIds_unique:          {for i, x in skills {(x.id): i}}             @rawgen(-)
	skillCategoryIds_unique:  {for i, x in skillCategories {(x.id): i}}    @rawgen(-)
	dialogueIds_unique:       {for i, x in dialogues {(x.id): i}}          @rawgen(-)
	dungeonIds_unique:        {for i, x in dungeons {(x.id): i}}           @rawgen(-)
	itemIds_unique:           {for i, x in items {(x.id): i}}              @rawgen(-)
	recipeIds_unique:         {for i, x in recipes {(x.id): i}}            @rawgen(-)
	memberIds_unique:         {for i, x in members {(x.id): i}}            @rawgen(-)
	commandTableIds_unique:   {for i, x in commandTables {(x.id): i}}      @rawgen(-)
	dropTableIds_unique:      {for i, x in dropTables {(x.id): i}}         @rawgen(-)
	itemTableIds_unique:      {for i, x in itemTables {(x.id): i}}         @rawgen(-)
	enemyTableIds_unique:     {for i, x in enemyTables {(x.id): i}}        @rawgen(-)
	crashSiteIds_unique:      {for i, x in crashSites {(x.id): i}}         @rawgen(-)
	biomeIds_unique:          {for i, x in biomes {(x.id): i}}             @rawgen(-)
	biomeVariantIds_unique:   {for i, x in biomeVariants {(x.id): i}}      @rawgen(-)
	professionIds_unique:     {for i, x in professions {(x.id): i}}        @rawgen(-)
	tileIds_unique:           {for i, x in tiles {(x.id): i}}              @rawgen(-)
	propIds_unique:           {for i, x in props {(x.id): i}}              @rawgen(-)
	vehicleIds_unique:        {for i, x in vehicles {(x.id): i}}           @rawgen(-)
	energyKindIds_unique:     {for i, x in energyKinds {(x.id): i}}        @rawgen(-)

	layoutIds_unique: {for i, x in layouts {(x.id): i}} @rawgen(-)

	// 最初の段の id は表をまたいで一意にする
	startIds_unique: {
		for i, x in rectRoomStarts {(x.id): "rectRoomStarts.\(i)"}
		for i, x in noiseStarts {(x.id): "noiseStarts.\(i)"}
		for i, x in buildingStarts {(x.id): "buildingStarts.\(i)"}
		for i, x in clearingStarts {(x.id): "clearingStarts.\(i)"}
		for i, x in templateStarts {(x.id): "templateStarts.\(i)"}
		for i, x in simpleStarts {(x.id): "simpleStarts.\(i)"}
	} @rawgen(-)

	// 中の段の id は表をまたいで一意にする
	stepIds_unique: {
		for i, x in corridorSteps {(x.id): "corridorSteps.\(i)"}
		for i, x in doorSteps {(x.id): "doorSteps.\(i)"}
		for i, x in bigRoomSteps {(x.id): "bigRoomSteps.\(i)"}
		for i, x in automataSteps {(x.id): "automataSteps.\(i)"}
		for i, x in widenSteps {(x.id): "widenSteps.\(i)"}
		for i, x in scatterWallSteps {(x.id): "scatterWallSteps.\(i)"}
		for i, x in ruinedWallSteps {(x.id): "ruinedWallSteps.\(i)"}
		for i, x in ruinedPathSteps {(x.id): "ruinedPathSteps.\(i)"}
		for i, x in treeSteps {(x.id): "treeSteps.\(i)"}
		for i, x in trailSteps {(x.id): "trailSteps.\(i)"}
		for i, x in gladeSteps {(x.id): "gladeSteps.\(i)"}
		for i, x in simpleSteps {(x.id): "simpleSteps.\(i)"}
	} @rawgen(-)

	// アイテムグループとアイテムコレクションは同じ id の空間で参照される
	itemGroupIds_unique: {
		for i, x in itemGroups {(x.id): "itemGroups.\(i)"}
		for i, x in itemCollections {(x.id): "itemCollections.\(i)"}
	} @rawgen(-)

	// 種類の違う実体どうしを、生まれた行の id で比べて並べる所がある。id から行が1つに決まるよう、実体を生む表どうしで id を重ねない。
	// 値を表の名前にし、同じ表の中の重複は表ごとの検査に任せる
	entitySourceIds_unique: {
		for x in items {(x.id): "items"}
		for x in props {(x.id): "props"}
		for x in tiles {(x.id): "tiles"}
		for x in members {(x.id): "members"}
		for x in decors {(x.id): "decors"}
		for x in vehicles {(x.id): "vehicles"}
	} @rawgen(-)

	// タイルの生成の仕様は同じ表のタイルを指す。#TileSpawn の中で索引を引くと、索引が tiles 自身の評価を待って
	// 循環し、実在するタイルも見つからない。表の外で引く
	tileSpawns_ref: {
		for x in tiles if x.spawn.tile != _|_ {(x.id): _tileIDs[x.spawn.tile]}
	} @rawgen(-)

	// アイテムの材質は材質の表を指し、材質の分解はアイテムを指す。アイテムの中で材質の索引を引くと、2つの索引が
	// 互いの評価を待って循環し、実在するアイテムも見つからない。表の外で引く
	itemMaterials_ref: {
		for x in items if x.material != _|_ {(x.id): _materialIDs[x.material]}
	} @rawgen(-)

	// 熟練の効果倍率の id はスキルをまたいで一意にする
	proficiencyIds_unique: {
		for i, s in skills if s.proficiencies != _|_ for j, x in s.proficiencies {(x.id): "skills.\(i).proficiencies.\(j)"}
	} @rawgen(-)
}

// 読了に必要な総読書量
#ReadingEffort: int & >=1 & <=9999

// レシピ
#Recipe: {
	id!:       #ItemId
	id_ref:    _itemIDs[id] @rawgen(-)
	name!:     #EntityName
	requires!: #Requirements
	// 材料は1つ以上。道具だけでは作れない
	inputs_nonempty: true & len(requires.inputs) > 0 @rawgen(-)
}

// 作ったり直したりするのに要る物。材料は手持ちから使い、道具と知識は判定だけする
#Requirements: {
	inputs?: [...#RecipeInput]
	// 手の届く範囲で働いている物の道具から満たす
	tools?:  [...#ToolRequirement]
	skills?: [...#SkillRequirement]
}

// 要る知識1つ。スキル id の値が level 以上なら満たす
#SkillRequirement: {
	id!:    #SkillId
	id_ref: _skillIDs[id] @rawgen(-)
	level!: #SkillLevel & >=1
}

// 捨てられた乗り物の残骸。施設を置き終えたあと、置物のマスから車体が空く所に、部品の欠けた vehicle の乗り物として置き換わる
#Wreck: {
	vehicle!:    #VehicleId
	vehicle_ref: _vehicleIDs[vehicle] @rawgen(-)
}

// レシピ素材
#RecipeInput: {
	id!:     #ItemId
	id_ref:  _itemIDs[id] @rawgen(-)
	amount!: #MaterialAmount
}

// 不調が未治療のときの振る舞いと治し方
#RecoveryMode: "recover_after_tend" | "progress_until_tend" | "recover_over_time"

// リロードに必要な行動力
#ReloadEffort: int & >=1 & <=100

// 治療する性質。Treats に一致する不調から1つを治療済みにする。選び方は activity の remedyTarget に従う
#Remedy: {
	treats!:    [...#ConditionTypeName]
	treats_ref: [for x in treats {_conditionIDs[x]}] @rawgen(-)
	potency!:   #Potency
}

// 散布 prop 1種。ref の空文字は置かないことを表す
#ScatterEntry: {
	ref!: string
	if ref != "" {
		ref_ref: _propIDs[ref] @rawgen(-)
	}
	weight!:     int32 & >=1
	big!:        bool
	satellites?: [...#PropSpot]
	if satellites != _|_ {
		satellites_ref: [for x in satellites {_propIDs[x.name]}] @rawgen(-)
	}
}

// 散布ゾーン scatterZones の行の id
#ScatterZoneId: #EntityID @rawgen(defined)

// 開けた地形の散布ゾーン1種。grass は草を置くタイルに、soil は草の生えていない土へ soilDensity の確率で置く地面の飾り。
// entries は木・低木・岩のような置物
#ScatterZone: {
	id!: #ScatterZoneId
	// チャンクの全面を埋める下地のタイル
	ground!:       #TileId
	ground_ref:    _tileIDs[ground] @rawgen(-)
	grassDensity!: number
	soilDensity!:  number
	propDensity!:  number
	// 屋外の戦利品を置くタイルの、チャンクの面積あたりの割合
	lootDensity!:  #Chance
	lootGroup!:    #ItemGroupId
	lootGroup_ref: _itemGroupIDs[lootGroup]            @rawgen(-)
	entries!:      [...#ScatterEntry]
	grass!:        [...#GroundCoverEntry]
	grass_ref:     [for x in grass {_decorIDs[x.ref]}] @rawgen(-)
	soil!:         [...#GroundCoverEntry]
	soil_ref:      [for x in soil {_decorIDs[x.ref]}]  @rawgen(-)
}

// 季節の表示名と世界温度。春と秋は年の前半と後半の中点、夏は頂、冬は底の温度で、間を正弦波でつなぐ
#Season: {
	id!:   #SeasonId
	name!: #EntityName
	temp!: #SeasonTemp
}

// 季節
#SeasonId: "spring" | "summer" | "autumn" | "winter"

// 季節の世界温度。℃
#SeasonTemp: int & >=-100 & <=100

// 感覚。命中率と回避率に影響する
#Sensation: int & >=-100 & <=100

// 集落 settlements の行の id
#SettlementId: #EntityID @rawgen(defined)

// 道の脇に建つ集落1種。道の計画が集落の枠ごとに道に接するチャンクを1つ選び、そこで weight の比で種類を選んで、
// チャンクの中央に施設 facility の絵を扉が道の側を向く向きで置く。id は地図の記号の id を兼ねる。行の順に重みを積む
#Settlement: {
	id!:          #SettlementId
	weight!:      int32 & >=1
	facility!:    #FacilityId
	facility_ref: _facilityIDs[facility] @rawgen(-)
	// 道から玄関へ向かう道の種類。省くと幹線と同じ道にする
	road?: #RoadId
	if road != _|_ {
		road_ref: _roadIDs[road] @rawgen(-)
	}
}

// タイルの囲われの度合い。屋内外の判定と、世界温度の受け方に効く
#Shelter: "outdoor" | "partial" | "indoor"

// 囲われの度合いごとの、世界温度の受け方と表示名。受ける温度は anchorTemp + (世界温度 - anchorTemp) * influencePercent / 100
#ShelterEffect: {
	id!:               #Shelter
	name!:             #EntityName
	anchorTemp!:       #TileTempModifier
	influencePercent!: #ShelterInfluencePercent

	// 屋根に覆われているか。覆われない通れるタイルには雪が積もる
	covered!: bool

	// 地上の日照を受ける割合
	daylightPercent!: #ShelterDaylightPercent

	// 地上の風を受ける割合
	windPercent!: #ShelterWindPercent
}

// 世界温度を引き寄せる割合。百分率。100 なら世界温度をそのまま受ける
#ShelterInfluencePercent: int & >=0 & <=100

// 地上の日照を受ける割合。百分率。100 なら屋外と同じ明るさ、0 ならダンジョンと同じ暗さになる
#ShelterDaylightPercent: int & >=0 & <=100

// 地上の風を受ける割合。百分率。100 なら吹きさらし、0 なら風を受けない
#ShelterWindPercent: int & >=0 & <=100

// スキル。同じカテゴリのスキルは行の順に表示する
#Skill: {
	id!:            #SkillId
	name!:          #EntityName
	summary!:       #EntityDescription
	gainedBy!:      #EntityDescription
	effect!:        #EntityDescription
	ability!:       #AbilityId
	category!:      #SkillCategoryId
	category_ref:   _skillCategoryIDs[category] @rawgen(-)
	proficiencies?: [...#SkillProficiency]
}

// スキル本設定
#SkillBook: {
	targetSkill!:    #SkillId
	targetSkill_ref: _skillIDs[targetSkill] @rawgen(-)
	requiredLevel!:  #SkillLevel
	maxLevel!:       #SkillLevel
}

// スキルのカテゴリ。行の順に表示する
#SkillCategory: {
	id!:   #SkillCategoryId
	name!: #EntityName
}

// スキルのカテゴリの id
#SkillCategoryId: #TableId @rawgen(defined)

// スキルの表の id
#SkillId: #TableId @rawgen(defined)

// スキルレベル
#SkillLevel: int & >=0 & <=100

// スキルが左右する熟練の効果倍率
#SkillProficiency: {
	id!:       #ProficiencyId
	perLevel!: #ProficiencyPerLevel

	// この倍率が受けるダメージを軽減する攻撃属性。無属性を除く属性それぞれをちょうど1つの倍率が持つ
	resists?: #Element & !="NONE"
}

// 天候のスペルの基準長。ゲーム内の分
#SpellMinutes: int & >=1 & <=100000 @rawgen(type=github.com/kijimaD/ruins/internal/consts.Minutes)

// スプライトの描画の段。描く順は depthOrder で決まる
#SpriteDepth: "floor" | "snow" | "remains" | "decal" | "rug" | "taller" | "item" | "player" @rawgen(prefix)

// スプライトキー
#SpriteKey: string & strings.MinRunes(1) & strings.MaxRunes(100) & =~"^[a-z][a-z0-9_]*$"

// スプライトレンダー設定
#SpriteRender: {
	spriteSheetName!: #SpriteSheetName
	spriteKey!:       #SpriteKey
	// snow・remains・item・player はコードだけが組む段なので、raw の行には書けない
	depth!: #SpriteDepth & ("floor" | "decal" | "rug" | "taller")
	shape?: #SpriteShape
	// 床の模様は地面の段に描くので形を持たない
	if depth == "decal" {
		shapeAbsent: true & shape == _|_ @rawgen(-)
	}
}

// 置物の形。省くと見えているマスにだけ絵をそのまま描く。段が decal の物は形を省き、地面の段に描いて記憶のマスにも描く。
// inset は扉や窓のように壁の並びにはめる物で、記憶のマスにも描き、開いた扉はつながる壁の脇へ寄せた細い板にする。
// linked は柵のように東西南北の隣の linked の置物へ中心から板を伸ばしてつなぐ格子
#SpriteShape: "inset" | "linked"

// スプライトシート
#SpriteSheet: {
	name!: #EntityName
	path!: #ImagePath
}

// スプライトシート名
#SpriteSheetName: string & strings.MinRunes(1) & strings.MaxRunes(50) & =~"^[a-z][a-z0-9_]*$"

// ステージの基本気温。℃
#StageBaseTemp: int & >=-100 & <=100

// 1段階の長さ。ゲーム内の分。この経過時間ごとに新鮮→劣化→腐敗と進む。省略すると腐敗しない
#StageLengthMinutes: int & >=1 & <=100000 @rawgen(type=github.com/kijimaD/ruins/internal/consts.Minutes)

// 収納ローデータ
#StorageRaw: {
	// 収納の最大格納重量
	maxWeight!: #Weight

	// 初期アイテムの抽選に使うItemTable名
	lootTableId?: #ItemTableId

	// 初期アイテム数のダイス表記。省略時は1
	lootCount?: #Dice
}

// 筋力。物理ダメージに影響する
#Strength: int & >=-100 & <=100

// ターゲットグループ
#TargetGroup: "ENEMY" | "ALLY" | "WEAPON" | "NONE" @rawgen(prefix)

// ターゲット数
#TargetNum: "SINGLE" | "ALL"

// タイル tiles の行の id
#TileId: #EntityID @rawgen(defined)

// タイル
#Tile: {
	// ground は施設のパレットで下地を残す地形の予約語なので、タイルの id に使わない
	id!:          #TileId & !="ground"
	name!:        #EntityName
	description!: #EntityDescription
	// 省くと通れない
	passable?: #Passable
	// 偽か書き忘れだと見通せない
	seeThrough!:   bool
	spriteRender!: #SpriteRender

	// 水のタイル。上に立つと水中、隣に立つと水辺の気温の補正を受ける
	water?: bool

	// このタイルに立つと、濡れの割合が少なくともこれになる。水の深さ。省くと濡れない
	immersion?: #NeedRatio
	if immersion != _|_ {
		// 水の深さは水のタイルにだけ意味がある
		immersion_water: water & true @rawgen(-)
	}

	// 植生。省くと植生なし
	foliage?: #FoliageId
	if foliage != _|_ {
		foliage_ref: _foliageIDs[foliage] @rawgen(-)
	}

	// マップの計画からこのタイルを生成するときの仕様。省くと計画に置けない
	spawn?: #TileSpawn

	// 囲われの度合い。省くと屋外
	shelter?: #Shelter

	// 草や木を立てられ、道で上書きしてよい土の地面か
	earth?: bool

	// 積もる雪を減らす割合。省くと減らさない
	snowMeltPercent?: #SnowMeltPercent
}

// 地面に積もる雪の量を減らす割合。百分率。100 なら雪が積もらない
#SnowMeltPercent: int & >=0 & <=100

// 計画のタイルを実体化する仕様
#TileSpawn: {
	// 生成するタイルの id。壁の計画を壁の見た目の別タイルで生成するときに使う。省くと自身
	tile?: #TileId

	// 周りのタイルを見てオートタイルの添字を計算するか。単一の絵柄のタイルは false
	autotile!: bool
}

// 水や植生がタイルの気温に足す補正。℃
#TileTempModifier: int & >=-50 & <=50

// 時間帯の表示名、世界温度への加算、地上の日照の明るさと環境光の色。
// 明るさと色は時間帯の中心の値で、間は隣の時間帯の値と線形に補間する
#TimeOfDay: {
	id!:           #TimeOfDayId
	name!:         #EntityName
	tempModifier!: #TimeOfDayTempModifier
	daylight!:     #LightLevel
	// 環境光の色。明るさは daylight が持ち、ここは色味だけを表す
	ambientColor!: #PaletteColor
}

// 時間帯。1日は夜明けで始まり、この順に巡る
#TimeOfDayId: "dawn" | "morning" | "noon" | "evening" | "night" | "midnight"

// 時間帯による世界温度への加算。℃
#TimeOfDayTempModifier: int & >=-50 & <=50

// 表の id の共通の書式。表ごとの id の型は `#SkillId: #TableId @rawgen(defined)` のようにこれを参照し、別の Go の型にする
#TableId: string & strings.MinRunes(1) & strings.MaxRunes(50) & =~"^[a-z0-9][a-z0-9_]*$"

// 道具の性質。道具の分類とグレードを持つ
#Tool: {
	categories!:    [...#ToolCategoryId]
	categories_ref: [for x in categories {_toolCategoryIDs[x]}] @rawgen(-)
	grade!:         #ToolGrade
}

// クラフトに要る道具1つ。手の届く道具のうち category を持つ物の段が grade 以上なら満たす
#ToolRequirement: {
	category!:    #ToolCategoryId
	category_ref: _toolCategoryIDs[category] @rawgen(-)
	grade!:       #ToolGrade
}

// 道具の分類の表。合う道具で壊したときに伸ばすスキルを持ち、省くと伸びない。分類を足すときは raw にこの表の行を1つ足す
#ToolCategory: {
	id!:    #ToolCategoryId
	name!:  #EntityName
	skill?: #SkillId
	if skill != _|_ {
		skill_ref: _skillIDs[skill] @rawgen(-)
	}
}

// 道具の分類の id
#ToolCategoryId: #TableId @rawgen(defined)

// 道具のグレード。高いほど速く壊し多く得て、段を要するクラフトを満たす
#ToolGrade: int & >=1 & <=3

// 体力。HPに影響する
#Vitality: int & >=-100 & <=100

// 次階層ワープトリガー
#WarpNextTriggerRaw: {}

// 前階層ワープトリガー
#WarpPrevTriggerRaw: {}

// 遺跡の入口。触れると、置いたときに決めた遺跡へ入る
#DungeonEntranceRaw: {}

// 水がタイルの気温に足す補正
#WaterEffect: {
	id!:           #WaterExposure
	tempModifier!: #TileTempModifier
}

// タイルが受ける水の影響
#WaterExposure: "nearby" | "submerged"

// 装備可能設定
#Wearable: {
	defense!:           #ArmorDefense
	equipmentCategory!: #EquipmentCategory
	insulationCold!:    #InsulationCold
	insulationHeat!:    #InsulationHeat
	// 降る物で濡れるのを防ぐ割合。全身への寄与で、着ている装備の値を足す。省くと 0
	waterproofPercent?: #ProofPercent
	// 風で冷えるのを防ぐ割合。全身への寄与で、着ている装備の値を足す。省くと 0
	windproofPercent?: #ProofPercent
}

// 装備が降る物や風を防ぐ割合。百分率
#ProofPercent: int & >=0 & <=100

// 車道の中央線を、タイルのどの辺に引いたかで分けた4枚
#StreetCenterLine: {
	north!: #TileId
	east!:  #TileId
	south!: #TileId
	west!:  #TileId
}

// 天候。遷移の粘りの距離は行の順でなく Go の WeatherKind の並びに依る
#Weather: {
	id!:              #WeatherId
	name!:            #EntityName
	tempModifier!:    #WeatherTempModifier
	visionDelta!:     #WeatherVisionDelta
	severity!:        #WeatherSeverity
	spellMinutesMin!: #SpellMinutes
	spellMinutesMax!: #SpellMinutes
	seasons!:         [...#WeatherSeasonWeight]
	fall?:            #WeatherFall
	flash?:           #WeatherFlash
	humidity!:        #Humidity
	precipitation?:   #Precipitation
	// 地上の吹きさらしの風速。m/s
	windSpeed!: #WindSpeed
}

// 風速。m/s。上限は外れ値を弾くための値
#WindSpeed: number & >=0 & <=60

// 屋外の空気の相対湿度。0 から 1
#Humidity: number & >=0 & <=1

// 1時間に降る水の量。mm。雪は解かした水の量。省くと降らない
#Precipitation: number & >0 & <=100

// 天候の種類
#WeatherId: "clear" | "cloudy" | "rain" | "thunderstorm" | "snow" | "blizzard" | "cold_snap"

// 季節ごとの天候の出やすさ
#WeatherSeasonWeight: {
	id!:     #SeasonId
	weight!: #EntryWeight
}

// 天候の厳しさ。奥地ほど出やすくし、冬と奥地でスペルを長引かせる抽選の重み。気温や体の冷え方には使わない
#WeatherSeverity: int & >=0 & <=10

// 天候による世界温度への加算。℃
#WeatherTempModifier: int & >=-50 & <=50

// 天候による視程レンジへの加算。タイル。負で狭くなる
#WeatherVisionDelta: int & >=-100 & <=100

// 天候で画面に降る粒。無い天候は何も降らない
#WeatherFall: {
	shape!: #FallShape
	count!: #FallCount
	speed!: #FallSpeed
	drift!: #FallDrift
	veil!:  #FallVeil
}

// 天候で画面が一瞬白く光る稲光。無い天候は光らない
#WeatherFlash: {
	interval!: #FlashInterval
	strength!: #FlashStrength
}

// 稲光の間隔。Update のこの回数ごとに1度、どこかで光る
#FlashInterval: int & >=60 & <=36000

// 稲光で画面を白くする濃さ
#FlashStrength: number & >0 & <=1

// 粒の形。flake は四角い雪の粒、streak は落ちる向きに伸びた雨の筋
#FallShape: "flake" | "streak"

// 画面に出す粒の数
#FallCount: int & >0 & <=2000

// 粒がUpdate 1回に下へ進む画素
#FallSpeed: number & >0 & <=50

// 粒がUpdate 1回に横へ進む画素。正で右
#FallDrift: number & >=-50 & <=50

// 画面全体を白くかすませる濃さ。0で何もしない
#FallVeil: number & >=0 & <=1

// 重量。単位付き文字列で指定する。例: "500 g" "2 kg" "1 mg"
#Weight: string & =~"^[0-9]+(\\.[0-9]+)? (mg|g|kg)$"

// 区域の地区の表。区域の層が候補として持ち、施設は建つ地区として持つ。地区を足すときは raw にこの表の行を1つ足す
#Zone: {
	id!: #ZoneId
}

// 区域の地区の id
#ZoneId: #TableId @rawgen(defined)
