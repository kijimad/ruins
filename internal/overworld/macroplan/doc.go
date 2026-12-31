// Package macroplan は地上の広域の表を、北へ順につなぐ計画の帯ごとに計画する。値は seed と座標と北の深さの起点だけで決まる。
//
// 1マスは1チャンクにあたる。この package は overworld に依らない。地上の生成が読むのは、北の深さの起点を決める墜落現場の
// CrashSite だけで、広域の表のほかの段は開発用のサブコマンド macropng だけが呼ぶ。
package macroplan
