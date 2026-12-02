// Package uiresource は UI の描画に使うフォントのフェイスと素材画像の型を提供する。
//
// 責務:
//   - 画面を組む部品が受け取る UIResources・NineSliceTex・TextResources の型を持つ
//
// 仕様:
//   - 型だけを持ち、値を作らない。画像をゲームの埋め込みの素材から読んで値を作るのは resources の役目
//   - ゲームを知らない基盤の層に入る。部品はゲームの resources を import せずにこの型を受け取れる
package uiresource
