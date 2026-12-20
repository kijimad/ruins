package genspec

// Def はコンポーネント1種の登録エントリを表す。
type Def struct {
	// Field は EntitySpec / Components 構造体のフィールド名。型名と一致させる。
	Field string
}

// Registry は全コンポーネントの登録表。出力順もこの順序に従う。
var Registry = []Def{
	// general ================
	{Field: "Name"},         // 表示名を保持する
	{Field: "ItemSource"},   // 実体を生んだアイテムの行の id を保持する
	{Field: "PropSource"},   // 実体を生んだ置物の行の id を保持する
	{Field: "TileSource"},   // 実体を生んだタイルの行の id を保持する
	{Field: "MemberSource"}, // 実体を生んだ member の行の id を保持する
	{Field: "DecorSource"},  // 実体を生んだ地面の飾りの行の id を保持する
	{Field: "CubeSource"},   // 実体を生んだキューブの行の id を保持する
	{Field: "Description"},  // 説明文を保持する

	// item ================
	{Field: "HP"},                 // 生命力を表す。尽きると死亡する
	{Field: "Consumable"},         // 一度使うと消費される消耗品を表す
	{Field: "Material"},           // 材質を保持する。可燃性と燃焼熱量の算出根拠。不燃の材質も持つ
	{Field: "FireStarter"},        // 火種の道具のマーカー。持っていると火種の要る物を点けられる
	{Field: "EscapeDevice"},       // 脱出の装置のマーカー。使うとクリアになる
	{Field: "Perishable"},         // 腐敗する食料の累積の劣化と保存期間と劣化の速さを保持する
	{Field: "StorageCapacity"},    // 収納とキューブに入る重さの上限を表す
	{Field: "Melee"},              // 近接攻撃の性能を保持する
	{Field: "Fire"},               // 遠距離攻撃の性能と弾薬を保持する
	{Field: "Value"},              // アイテムの基本価値を表す
	{Field: "Weight"},             // アイテムの重量を表す
	{Field: "Recipe"},             // クラフトに必要な素材を保持する
	{Field: "Wearable"},           // 装備品の性能を保持する
	{Field: "Abilities"},          // エンティティの能力値を保持する
	{Field: "Ammo"},               // 弾薬アイテムの性能を保持する
	{Field: "CubeModule"},         // キューブに装着するモジュールの性能を保持する
	{Field: "Deployable"},         // キューブの車体へ装着できるアイテムであることを表す
	{Field: "LocationInBackpack"}, // バックパック内にあることを表す
	{Field: "LocationEquipped"},   // 装備中であることを表す
	{Field: "LocationOnField"},    // フィールド上にあることを表す
	{Field: "LocationInStorage"},  // 収納内にあることを表す
	{Field: "LocationInstalled"},  // キューブに装着したモジュールのロケーション。装着先キューブを保持する

	// field ================
	{Field: "Tile"},            // タイルエンティティであることを示す
	{Field: "SoloAI"},          // 単独行動AIの設定を保持する
	{Field: "Camera"},          // カメラの位置とズームを保持する
	{Field: "Position"},        // フィールド上のピクセル座標を保持する
	{Field: "GridElement"},     // フィールド上のグリッド座標を保持する
	{Field: "SpriteRender"},    // スプライト描画情報を保持する
	{Field: "SwitchSprite"},    // 働いている間にいつもの絵の代わりに描く絵のキーを保持する
	{Field: "Visibility"},      // 見通せるかを示す
	{Field: "Passage"},         // 通れるかと移動コストを示す
	{Field: "Door"},            // 開閉可能な扉であることを表す
	{Field: "Item"},            // 可搬アイテムであることを示す
	{Field: "Prop"},            // 設置物であることを示す
	{Field: "Remains"},         // 敵や物が消えた跡の装飾であることを示す
	{Field: "Decor"},           // 草や土の模様のような地面の飾りであることを示す
	{Field: "Cube"},            // 移動拠点キューブであることを示す
	{Field: "EnemySpawner"},    // 敵を足し続ける置物の、巣の範囲と次に足す時と次の襲撃の時を保持する
	{Field: "Deployed"},        // キューブが停めてあることを示す。無いキューブは運転している。保存する
	{Field: "CubeControls"},    // 操縦盤の設備に付く
	{Field: "Switch"},          // 点け消しの状態を保持する
	{Field: "CubeFrame"},       // 車体の枠の置物に付く
	{Field: "LightSource"},     // 光源であることを表す
	{Field: "Charge"},          // 武器と道具の耐久を保持する。保存する
	{Field: "Interactable"},    // 相互作用可能であることを示す
	{Field: "Searched"},        // 探し終えた収納であることを表す
	{Field: "VisualEffects"},   // 紐づくビジュアルエフェクトを管理する
	{Field: "TileEnvironment"}, // タイルの環境属性。囲われ・水・植生・雪の解けやすさ
	{Field: "HeatSource"},      // 近接するキャラの低体温を回復する熱源の設定を保持する
	{Field: "EnergyStore"},     // ためた量と種別。使うと減り入れると増える状態で、保存する
	{Field: "EnergyConsumer"},  // 働いている間に引き先から毎分引く量と種別、火種が要るか。raw から決まる使い方で、状態を持たない

	// stage ================
	{Field: "StageBound"},       // 束縛先ステージを保持する。往復するステージの同定に使う
	{Field: "StageField"},       // ステージごとのフィールド状態を保持する。現ステージは CurrentStage で引く
	{Field: "SeamlessBand"},     // オーバーワールドの帯の永続状態を保持する。有無がオーバーワールド判定を兼ねる
	{Field: "PortalConnection"}, // ポータルの行き先ステージと着地座標を保持する
	{Field: "DungeonEntrance"},  // 遺跡入口が進入先の遺跡定義名を保持する
	{Field: "Suspended"},        // 現ステージ以外に属し稼働しないことを示すマーカー

	// member ================
	{Field: "Player"},         // 操作対象の主人公であることを示す
	{Field: "Profession"},     // 選択した職業を保持する
	{Field: "Hunger"},         // プレイヤーの空腹度を保持する
	{Field: "Fatigue"},        // 蓄積した疲労を保持する
	{Field: "Wetness"},        // 体の濡れの量を保持する
	{Field: "Sleeping"},       // 睡眠中を表すマーカー
	{Field: "Bedding"},        // 寝具の睡眠効率を保持する
	{Field: "Wallet"},         // プレイヤーの資金を保持する
	{Field: "FactionAlly"},    // 味方派閥であることを示す
	{Field: "FactionEnemy"},   // 敵性派閥であることを示す
	{Field: "FactionNeutral"}, // 中立派閥であることを示す
	{Field: "Dialog"},         // 会話データを保持する
	{Field: "Dead"},           // 死亡状態であることを示す
	{Field: "TurnBased"},      // アクションポイントを管理する
	{Field: "HealthStatus"},   // 部位ごとの健康状態を保持する
	{Field: "BodyTemp"},       // 体温を保つ体の、平熱からのずれを保持する
	{Field: "Skills"},         // スキルセットを保持する

	// event ================
	{Field: "StateChangeRequest"}, // ステート遷移リクエストを運ぶ
	{Field: "ProvidesHealing"},    // HP回復の性質を保持する
	{Field: "ProvidesNutrition"},  // 空腹度回復の性質を保持する
	{Field: "Remedy"},             // 不調を治療する性質を保持する

	// book ================
	{Field: "Book"}, // 読書可能な本であることを表す

	// battle ================
	{Field: "CommandTable"}, // AI用の戦闘コマンドテーブル名を保持する
	{Field: "DropTable"},    // ドロップテーブル名を保持する

	// activity ================
	{Field: "Activity"},     // 実行中のアクティビティを保持する
	{Field: "LastActivity"}, // 直近のアクティビティ実行結果を保持する

	// singleton ================
	{Field: "GameLog"},         // ゲームログストレージを保持するシングルトン
	{Field: "Dungeon"},         // ダンジョン状態を保持するシングルトン
	{Field: "DungeonVisit"},    // 今入っている遺跡の危険度とプランナーを保持するシングルトン。serde 保存
	{Field: "TurnState"},       // ターン状態を保持するシングルトン
	{Field: "SpatialIndex"},    // 空間インデックスを保持するシングルトン
	{Field: "RaidDistanceMap"}, // 襲撃の的からの距離の地図を保持するシングルトン
	{Field: "HandSelection"},   // 選択中の手持ち欄を保持するシングルトン
	{Field: "GameTime"},        // ゲーム内時間を保持するシングルトン
	{Field: "Weather"},         // 世界全体の天候を保持するシングルトン。serde 保存
	{Field: "PlayTime"},        // 累積プレイ実時間と計測基準を保持するシングルトン
	{Field: "VisionState"},     // 視界計算の一時状態を保持するシングルトン
	{Field: "UserSettings"},    // 設定画面で変更するグローバル設定を保持するシングルトン
	{Field: "RunStats"},        // run を通じて積み上げる統計と死因を保持するシングルトン。serde 保存
}
