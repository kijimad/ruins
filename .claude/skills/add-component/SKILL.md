---
name: add-component
description: ruins の ECS コンポーネントの設計の指針と追加の手順。型定義・登録表・生成・serde除外・テスト・System登録の漏れを防ぐ。コンポーネント・マーカー・System を増やすとき、判定が複雑になってコンポーネントの形を見直すときに使う
---

# コンポーネントの設計と追加

ruins のコンポーネントは登録表からコード生成される。手順を漏らすと保存破損や生成漏れになる。

## 設計の指針

決まりではなく指針として使う。型を分けたり値で持ったりすると、別の所で同じ状態が2つの型に重なり、直交性を失うこともある。選ぶときは、今の形と組み直した形を並べて比べる。

- 判定に特例・「または」・分岐が増えたら、構成の見直しを候補に挙げる。1つの型に2つの目的を持たせている合図のことがある。分けた先で同じ状態が重なることも並べて比べる。#1206 では設備の点け消しを持ち物と同じ型で持ち、効き目の判定に燃料の特例が要った。持ち物と設備で型を分けて特例が消えた。
- コンポーネントの有無に2つの意味を持たせない。「無い」が「常に働く」と「働いてはいけない」を兼ねると、読む側のすべてがどちらの意味かに合意していなければならない。名前や型による結合より強く、1か所の読み違いが黙って効く。
- 否定形の印や種類の階層を作らず、性質は値のコンポーネントで持つ。#1100 で「通れない」の印を `Passage`・`Visibility` の値に組み直し、判定のたびに地形または置物で絞る必要が消えた。値の形は付け忘れが既定の側へ黙って倒れるので、持つべき実体がすべて値を持つことをテストで確かめる。
- 今の世界から純関数で導ける一時的な値は、コンポーネントにしない。保存すると登録・serde の除外・毎ターンの更新が付いてくる。読む側のそばに導く関数を置く。
- 「全◯◯」を archetype クエリする排他カテゴリは、Kind enum のフィールドでなく別のマーカーにする。`FactionAlly` などの Faction、`LocationOnField` などの Location が実例。排他は lifecycle の関数で保証する。個別に読むだけならフィールドで十分。

## 手順

1. **型を定義する**
   - `internal/components/` に `type X struct{...}`（マーカーなら `struct{}`）。
   - doc コメントを付ける（体言止めは使わない）。

2. **登録表に1行追加する**
   - `internal/components/genspec/registry.go` の `Registry` に `{Field: "X"}, // …を保持する` を追加。説明は行末の `//` コメントに日本語で書く。文字列リテラルにすると gosmopolitan が源泉英語化違反として検知するため。
   - フィールド名＝型名にする。

3. **生成する**
   - `make generate` を実行。`internal/components/components_gen.go`（EntitySpec / Components / InitializeComponents / AddEntity）が再生成される。
   - `components_gen.go` は生成物なので手編集しない。

4. **serde（保存）の要否を判断する**
   - 丸ごと保存なので既定で全コンポーネントが保存される。
   - 一時・実行時のみの状態は `internal/save/serde.go` の `skipComponents()` に追加する。対象例: ダーティフラグ、キャッシュ、イベント、`sync.Mutex` を含む型、interface スライス、struct-keyed map、毎フレーム算出値。
   - 保存する場合は serde 安全性を守る: interface を持たない、map のキーは string にする（struct キーの map は `json:"-"` + ロード時再構築）。

5. **テストを追加する**
   - `TestAddEntity_AllFields` が EntitySpec↔AddEntity の網羅を自動検証する。
   - 挙動テストを追加する。

6. **System を新規追加した場合は `InitializeSystems` へ登録する**
   - 呼び出しリストへ足すだけでは毎フレーム黙ってスキップされる。登録漏れは実行時エラーにならず気づきにくい。

## 検証

- `make generate` に差分が出ないこと（CI の generate-check が担保）。
- `make check` が緑。
- 保存するコンポーネントなら save の往復テストが通ること。

## 出典

- Sander Mertens「ECS_guidelines.md」 https://gist.github.com/SanderMertens/bfc957e911daf8aa9774933c15268441 。冒頭で guidelines, not rules と断る。コンポーネントは単一の目的にする、分岐が多ければ分けることを考える、同じフィールドの型が複数あってもよい、クエリで組み合わせるほうが分けるより安い、と書く。
- Connascence https://en.wikipedia.org/wiki/Connascence 。connascence of meaning は複数の場所が値の意味に合意していなければならない結合で、名前による結合より強い。
- Hillel Wayne「Making Illegal States Unrepresentable」2020-04-17 https://buttondown.com/hillelwayne/archive/making-illegal-states-unrepresentable/ 。不正な状態を構成で表せなくした形は要件が変わると保ちにくく、述語で検査する形のほうが組み合わせやすい、と論じる。
