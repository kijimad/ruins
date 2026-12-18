// Package dungeon はダンジョン定義と、遺跡の階を進める関数を提供する。
//
// # 責務
//
// このパッケージはダンジョンのメタデータを管理し、遺跡の階の生成・入れ替え・出入口の結線を組む。
// 具体的なマップ生成は mapplanner パッケージが担当し、
// このパッケージはどのダンジョンでどの種類のマップを使うかを定義する。
//
// # 主な型
//
//   - StageDefinition: ステージ種別の静的マスタ interface。名前と基本気温を共通面に持つ
//   - DungeonDefinition: フロアを生成して潜る通常ダンジョン。階層数・テーブル・プランナー抽選を持つ
//   - OverworldDefinition: 帯をスライドし続けるオーバーワールド。ダンジョン専用フィールドを持たない
//   - PlannerWeight: マップ種類と出現重みのペア
//   - Start・Enter・Rebuild・Descend・Ascend: 遺跡へ入る・降りる・上がるときに階を生成し、ステージを入れ替える。
//     状態は持たず、今いる階は現ステージのキーから、遺跡の危険度とプランナーは DungeonVisit から引く。画面は呼ぶだけにする
//   - SpawnPlanSnapshot・ClearPlanSnapshot: 地図の計画を段ごとに記録して立て、途中の段の姿を world に置き、消す。地図生成の可視化に使う
//
// # マスタとプレイ固有データの分離
//
// StageDefinition はマスタ、すなわち不変の設定であり、セーブには含めない。プレイ中の現在地は
// StageKey がキーとして持ち、ロード後は名前で GetStageDefinition から引き直す。可変でセーブ対象の
// データ、Level・探索履歴・帯状態などは StageField や SeamlessBand が別に持つ。
//
// # 使い分け
//
// 遺跡の入口が指すダンジョンは raw の dungeons の行が持ち、registry が行から DungeonDefinition を組み立てる。
// 行の id がステージの識別名になる。オーバーワールドとデバッグ用の定義は帯の形状や固定の中身を持つので Go に置く。
// ダンジョン開始時は DungeonDefinition.SelectPlanner でマップ種類を抽選する。
package dungeon
