// Package macroplan は地上の広域の表を、北へ順につなぐ計画の帯ごとに計画する。値は seed と座標と北の深さの起点だけで決まる。
//
// 1マスは1チャンクにあたる。overworld の画面の広域の地図 MacroView はこの表を読む側で、この package は overworld に依らない。
package macroplan
