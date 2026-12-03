// Package colors はゲームで使う色の値を全て持つ基盤のパッケージ。
//
// 色相ごとに数字で明るさの段を付けたパレットと、不透明さを変える WithAlpha、2色の間を作る LerpColor、
// 頂点や光に掛ける 0..1 へ写す Float3 を持つ。用途の名前は使う側のパッケージがパレットの色を指して作る。
// UI の名前は widgets/theme、ダメージの数字は components、地上の描画は systems が持つ。
// raw の色はパレットの名前の小文字で引く。
//
// 依存を持たないので、どの層からも import できる。
// このパッケージの外で色を値で書くことは、internal/lintrule の TestNoColorLiteral が落とす。見るのは internal の下で、
// 色の型を数の値で作ること、image/color の標準の色、ebiten.Vertex の色の欄に書いた値、色の名前の変数への浮動小数の配列である。
// 数の値は括弧・符号・数の値どうしの演算・型の変換をほどいて見る。定数の名前を経た値は見ない。
// 色の名前は color か colour を含むか、col で終わるか、tint を含む名前とする。
package colors
