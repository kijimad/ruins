// Package activity はアクションとアクティビティの実装を提供する。
//
// # 概要
//
// このパッケージは、ゲーム内のあらゆるアクション（移動、攻撃、休息など）の
// 具体的な実装を提供する。中断可能なアクティビティシステムを採用し、
// 即座実行と継続実行の両方のアクションを統一的に管理する。
//
// # 責務
//
// - アクションの具体的な実装とロジック
// - アクティビティライフサイクル管理（開始、実行、中断、再開、完了）
// - アクションコストの定義と管理
// - ターン管理システムとの連携
//
// # パッケージレベル関数
//
// このパッケージはパッケージレベル関数を提供し、アクションを統一的に管理する：
// - Execute: アクションの実行エントリーポイント
// - StartActivity: 継続アクティビティの開始
// - InterruptActivity: アクティビティの中断
// - ResumeActivity: アクティビティの再開
// - CancelActivity: アクティビティのキャンセル
// - ProcessContinuousActivities: 継続アクティビティのターン毎処理
// - GetLastResult: 直近のアクティビティ実行結果を取得
//
// 責務：
// - アクティビティの作成（パラメータからActivityを生成）
// - 実行中アクティビティの状態管理
// - ライフサイクル制御（Start, DoTurn, Finish, Canceled）
// - 実行可能性の検証
// - ターン管理システムとの連携（APコスト消費）
// - 継続実行と中断・再開の管理
//
// ## 使用方法
//
// **外部システムからの使用:**
// - systems/tile_input_system.go から使用（プレイヤー入力処理）
// - aiinput/processor.go から使用（AI行動処理）
//
// ```go
// result, err := activity.Execute(behavior, actor, world)
// ```
//
// Execute は任意の gc.Activity を回す唯一のエンジン。ExecuteMoveAction や ExecuteWaitAction の
// ような Execute*Action ラッパは、プレイヤー解決や押し処理など build と Execute 以上のロジックを
// 抱えるときだけ置く。それ以外の状態は Execute(NewXActivity(...)) を直接呼ぶ。
//
// ### 個別Behavior実装
// - **MoveBehavior**: 移動アクション（即座実行）
// - **MeleeBehavior**: 攻撃アクション（即座実行）
// - **RestBehavior**: 休息アクション（継続実行、中断可能）
// - **WaitBehavior**: 待機アクション（継続実行、中断可能）
//
// # 他パッケージとの関係
//
// ```
// systems → activity.Execute() → アクション実行
//
//	↓
//
// activity → turns.ConsumePlayerMoves → コスト消費
// ```
//
// ## 責務の境界
//
// - **activity**: どのような行動をするか（What Action & How）
// - **turns**: いつ実行するかの制御（When）
// - **systems**: 何の入力から実行するか（What Input）
//
// # 移動判定システム
//
// 通行可否は2層で判定する：
//
// ## 1. タイルレベル (マップ生成時)
//
//   - TileFloor: 通行可能 / TileWall: 通行不可
//   - mapplanner.PathFinder.IsWalkable() で判定
//   - 用途: 接続性検証、部屋配置、コリドー生成
//
// ## 2. エンティティレベル (実行時)
//
//   - 静的障害物: Passable コンポーネントを持たない地形と置物、つまり壁や閉じた扉は通行不可
//   - キャラクター: 他キャラのいるタイルへは進入不可
//   - query.CanMoveTo() で判定
//   - 用途: プレイヤー・AI移動時の衝突チェック
//
// マップ生成時にタイルからエンティティへ変換されるため、2層の一貫性は保たれる。
// TileWall → Passable の無いエンティティ、TileFloor → Passable 付きエンティティ。
//
// # アーキテクチャ
//
// ## 2層構造
//
// ### 1. 即座実行アクション（短期間で完了）
// - 移動、攻撃、アイテム拾得など
// - `Required = 0`で初回ステップに完結する
// - シンプルな実行ロジック
//
// ### 2. 継続実行アクション（複数ターンにわたる）
// - 休息、読書、クラフトなど
// - `Required > 0`の総量に対し、毎ターン注ぐ量を累積して段階的に実行
// - 中断・再開機能あり
//
// ## 進捗モデル
//
// 継続アクションは残りターン数を凍結せず、必要総量に対する累積で進捗を表す。
// 毎ターンの注入量はBehaviorごとに再計算するため、APや能力の変動へ追従する。
//
//	type Activity struct {
//		BehaviorName gc.BehaviorName  // アクション種別
//		State        gc.ActivityState // 実行状態
//		Progress     IntPool          // Max=完了に必要な総量、Current=注ぎ込んだ総量。Current>=Maxで完了
//		// ...
//	}
//
// # 設計原則
//
// 1. **統一性**: 全アクションを同じインターフェースで管理
// 2. **拡張性**: 新しいアクションの追加が容易
// 3. **中断可能性**: 必要に応じてアクションを中断・再開
// 4. **責務分離**: アクションロジックとターン管理を分離
// 5. **検証**: 実行前・再開前の条件チェック
//
// # 使用例
//
//	// パッケージレベル関数を通じた統一的なアクション実行
//
//	// 即座実行アクション（移動）
//	result, err := activity.Execute(&activity.MoveBehavior{Destination: dest}, player, world)
//
//	// 継続実行アクション（休息）
//	result, err := activity.Execute(&activity.RestBehavior{}, player, world)
//
//	// アクティビティの管理
//	activity.InterruptActivity(player, "戦闘開始", world)
//	activity.ResumeActivity(player, world)
//
//	// 継続アクティビティのターン毎処理
//	activity.ProcessContinuousActivities(world)
//
//	// 直近の結果を取得
//	lastResult := activity.GetLastResult(player, world)
//
// # 継続アクションのモデル
//
// アクションを1ターンで完結する即座実行と、複数ターンにわたる継続実行の2種類で表す。継続アクションは
// 状態を保持し、ターンごとの処理・完了・中断で進行を制御する：
//
//   - Activity 構造体 … 継続アクションの状態を持つ
//   - DoTurn() … ターン毎に呼ばれ進行を進める
//   - Complete() … 進行が完了したときの後処理
//   - Interrupt() … 割り込みで中断するときの処理
//   - アクションコスト … 各アクションが消費する行動量
//
// # 拡張方法
//
// 新しいアクションを追加する場合：
//
// 1. gc.BehaviorNameに新しい定数を追加
// 2. Behaviorインターフェースを実装した構造体を作成
// 3. GetBehaviorのswitchに対応を追加
package activity
